// converter 包负责将用户上传的图片转换为拼豆色号的二维网格
// 核心流程：缩放图片 → 逐像素匹配 → 合并相似色 → 限制颜色数 → 去小色块 → 统计
package converter

import (
	"beadify/palette" // 导入本项目的 palette 包
	"image"           // Go 标准库的图片处理包
	"image/color"     // 颜色类型

	"golang.org/x/image/draw" // 扩展库，提供高质量的图片缩放算法
)

// Options 控制转换行为的选项
type Options struct {
	MaxColors      int     // 最多使用几种颜色，0 表示不限制
	MinCluster     int     // 最小连通色块面积，小于此值的色块会被周围主色替换，0 表示不处理
	MergeSimilar   float64 // 合并相似色的阈值（Lab 色差），0 表示不合并；推荐 10-30
}

// Result 保存转换结果
type Result struct {
	Grid   [][]palette.BeadColor // 二维切片，Grid[行][列] 存储每个位置的拼豆颜色
	Width  int                   // 网格宽度（列数）
	Height int                   // 网格高度（行数）
	Stats  []ColorStat           // 颜色使用统计，按数量从多到少排序
}

// ColorStat 记录某一种颜色被使用了多少次
type ColorStat struct {
	Color palette.BeadColor // 颜色信息
	Count int               // 使用次数
}

// Convert 是核心转换函数
func Convert(img image.Image, width, height int, pal *palette.Palette, opts Options) *Result {
	// 第一步：把原始图片缩放到目标尺寸
	resized := resize(img, width, height)

	// 第二步：创建二维网格，逐像素匹配最近的拼豆颜色
	grid := make([][]palette.BeadColor, height)
	for y := 0; y < height; y++ {
		grid[y] = make([]palette.BeadColor, width)
		for x := 0; x < width; x++ {
			c := resized.At(x, y)
			grid[y][x] = pal.FindClosest(c)
		}
	}

	// 第三步：合并相似颜色（最关键的去杂色步骤）
	// 原理：如果两种颜色的 Lab 色差很小（肉眼难以区分），
	//       把使用次数少的合并到使用次数多的那个
	// 例如：H15(35,35,40) 和 H16(28,28,32) 色差极小，
	//       合并后大面积暗色区域就只会出现一种色号
	if opts.MergeSimilar > 0 {
		grid = mergeSimilarColors(grid, width, height, opts.MergeSimilar)
	}

	// 第四步（可选）：限制颜色种类数
	if opts.MaxColors > 0 {
		grid = limitColors(grid, width, height, pal, opts.MaxColors)
	}

	// 第五步（可选）：去除小色块（杂色）
	if opts.MinCluster > 1 {
		grid = removeSmallClusters(grid, width, height, opts.MinCluster)
	}

	// 第六步：统计最终的颜色使用情况
	stats := buildStats(grid, width, height)

	return &Result{
		Grid:   grid,
		Width:  width,
		Height: height,
		Stats:  stats,
	}
}

// mergeSimilarColors 合并色差小于 threshold 的颜色
// 算法：
//  1. 统计所有颜色的使用次数，按次数从多到少排序
//  2. 从使用最多的颜色开始，把与它色差 < threshold 的颜色全部吸收合并
//  3. 被合并的颜色在后续不再作为"吸收者"
//  4. 遍历网格，把被合并的颜色替换为吸收者
//
// 效果：像 H15/H16/H17/H18/H20 这些肉眼几乎相同的深灰色，
//       会被统一合并为使用次数最多的那一个
func mergeSimilarColors(grid [][]palette.BeadColor, w, h int, threshold float64) [][]palette.BeadColor {
	// 统计每种颜色的出现次数
	counts := make(map[string]int)
	colorMap := make(map[string]palette.BeadColor)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			code := grid[y][x].Code
			counts[code]++
			colorMap[code] = grid[y][x]
		}
	}

	// 按使用次数排序
	stats := make([]ColorStat, 0, len(counts))
	for code, count := range counts {
		stats = append(stats, ColorStat{Color: colorMap[code], Count: count})
	}
	sortStats(stats)

	// threshold 是用户输入的"感知色差"，但我们内部比较用的是色差的平方
	// （deltaE 函数省略了 sqrt），所以要平方一下
	thresholdSq := threshold * threshold

	// mergeMap 记录 "被合并的色号 → 应该替换为哪个色号"
	mergeMap := make(map[string]string)
	// merged 记录哪些色号已经被吸收了（不再作为吸收者）
	merged := make(map[string]bool)

	// 从使用次数最多的颜色开始，逐个尝试吸收相似色
	for i := 0; i < len(stats); i++ {
		if merged[stats[i].Color.Code] {
			continue // 这个颜色已经被别人吸收了，跳过
		}
		master := stats[i].Color
		masterLab := palette.RGBToLab(master.R, master.G, master.B)

		// 和后面所有颜色比较色差
		for j := i + 1; j < len(stats); j++ {
			if merged[stats[j].Color.Code] {
				continue
			}
			other := stats[j].Color
			otherLab := palette.RGBToLab(other.R, other.G, other.B)

			// 计算色差（平方）
			dl := masterLab.L - otherLab.L
			da := masterLab.A - otherLab.A
			db := masterLab.B - otherLab.B
			distSq := dl*dl + da*da + db*db

			if distSq < thresholdSq {
				// 色差小于阈值，吸收合并
				mergeMap[other.Code] = master.Code
				merged[other.Code] = true
			}
		}
	}

	// 如果没有任何合并发生，直接返回
	if len(mergeMap) == 0 {
		return grid
	}

	// 遍历网格，执行替换
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if newCode, ok := mergeMap[grid[y][x].Code]; ok {
				grid[y][x] = colorMap[newCode]
			}
		}
	}

	return grid
}

// limitColors 限制颜色种类数，只保留使用最多的 maxColors 种
func limitColors(grid [][]palette.BeadColor, w, h int, pal *palette.Palette, maxColors int) [][]palette.BeadColor {
	counts := make(map[string]int)
	colorMap := make(map[string]palette.BeadColor)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			code := grid[y][x].Code
			counts[code]++
			colorMap[code] = grid[y][x]
		}
	}

	stats := make([]ColorStat, 0, len(counts))
	for code, count := range counts {
		stats = append(stats, ColorStat{Color: colorMap[code], Count: count})
	}
	sortStats(stats)

	if len(stats) <= maxColors {
		return grid
	}

	allowed := make([]palette.BeadColor, maxColors)
	allowedSet := make(map[string]bool)
	for i := 0; i < maxColors; i++ {
		allowed[i] = stats[i].Color
		allowedSet[stats[i].Color.Code] = true
	}
	subPal := palette.NewPalette(allowed)

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if !allowedSet[grid[y][x].Code] {
				c := color.RGBA{grid[y][x].R, grid[y][x].G, grid[y][x].B, 255}
				grid[y][x] = subPal.FindClosest(c)
			}
		}
	}

	return grid
}

// removeSmallClusters 去除面积小于 minSize 的连通色块
func removeSmallClusters(grid [][]palette.BeadColor, w, h, minSize int) [][]palette.BeadColor {
	visited := make([][]bool, h)
	for y := 0; y < h; y++ {
		visited[y] = make([]bool, w)
	}

	type point struct{ x, y int }
	dirs := [4][2]int{{0, -1}, {0, 1}, {-1, 0}, {1, 0}}

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if visited[y][x] {
				continue
			}

			code := grid[y][x].Code
			queue := []point{{x, y}}
			cluster := []point{{x, y}}
			visited[y][x] = true

			for len(queue) > 0 {
				p := queue[0]
				queue = queue[1:]

				for _, d := range dirs {
					nx, ny := p.x+d[0], p.y+d[1]
					if nx >= 0 && nx < w && ny >= 0 && ny < h && !visited[ny][nx] && grid[ny][nx].Code == code {
						visited[ny][nx] = true
						queue = append(queue, point{nx, ny})
						cluster = append(cluster, point{nx, ny})
					}
				}
			}

			if len(cluster) >= minSize {
				continue
			}

			neighborCounts := make(map[string]int)
			neighborColors := make(map[string]palette.BeadColor)
			for _, p := range cluster {
				for _, d := range dirs {
					nx, ny := p.x+d[0], p.y+d[1]
					if nx >= 0 && nx < w && ny >= 0 && ny < h && grid[ny][nx].Code != code {
						nCode := grid[ny][nx].Code
						neighborCounts[nCode]++
						neighborColors[nCode] = grid[ny][nx]
					}
				}
			}

			bestCode := ""
			bestCount := 0
			for c, cnt := range neighborCounts {
				if cnt > bestCount {
					bestCount = cnt
					bestCode = c
				}
			}

			if bestCode != "" {
				replacement := neighborColors[bestCode]
				for _, p := range cluster {
					grid[p.y][p.x] = replacement
				}
			}
		}
	}

	return grid
}

// buildStats 统计网格中每种颜色的使用次数，按数量降序排列
func buildStats(grid [][]palette.BeadColor, w, h int) []ColorStat {
	counts := make(map[string]int)
	colorMap := make(map[string]palette.BeadColor)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			code := grid[y][x].Code
			counts[code]++
			colorMap[code] = grid[y][x]
		}
	}

	stats := make([]ColorStat, 0, len(counts))
	for code, count := range counts {
		stats = append(stats, ColorStat{Color: colorMap[code], Count: count})
	}
	sortStats(stats)
	return stats
}

// resize 将图片缩放到指定的宽高
func resize(img image.Image, w, h int) image.Image {
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.CatmullRom.Scale(dst, dst.Bounds(), img, img.Bounds(), draw.Over, nil)
	return dst
}

// sortStats 对颜色统计按使用次数从多到少排序（插入排序）
func sortStats(stats []ColorStat) {
	for i := 1; i < len(stats); i++ {
		key := stats[i]
		j := i - 1
		for j >= 0 && stats[j].Count < key.Count {
			stats[j+1] = stats[j]
			j--
		}
		stats[j+1] = key
	}
}
