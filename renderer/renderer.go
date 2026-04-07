// renderer 包负责将转换结果绘制成最终的 PNG 设计稿图片
// 输出效果：带色号标注的网格 + 行列编号 + 底部颜色统计
package renderer

import (
	"beadify/converter" // 导入转换器包，使用它的 Result 类型
	"fmt"               // 格式化字符串（Sprintf）
	"image"             // 图片处理基础包
	"image/color"       // 颜色定义（color.RGBA, color.White 等）
	"image/png"         // PNG 编码器
	"io"                // io.Writer 接口（任何可写入的目标）

	"golang.org/x/image/font"          // 字体渲染接口
	"golang.org/x/image/font/basicfont" // 内置的基础位图字体（7x13 像素）
	"golang.org/x/image/math/fixed"    // 定点数，用于字体渲染的精确定位
)

// 常量定义，const 块中的值在编译时确定，不能修改
const (
	cellSize    = 28 // 每个网格单元的像素大小
	headerSize  = 20 // 行号/列号边距的像素宽度
	fontSize    = 13 // basicfont 的字体高度（像素）
	statBlockW  = 70 // 底部统计区每个色块的宽度
	statBlockH  = 50 // 底部统计区每个色块的高度（含文字）
	statPadding = 8  // 色块之间的间距
	statCols    = 8  // 底部统计区每行显示几个色块
)

// Render 将转换结果绘制成 PNG 图片并写入 w
// io.Writer 是 Go 中非常重要的接口，任何实现了 Write([]byte) 方法的类型都可以传入
// 比如：文件（os.File）、HTTP 响应（http.ResponseWriter）、内存缓冲区（bytes.Buffer）等
// 返回 error 类型——Go 没有异常机制，错误通过返回值显式处理
func Render(result *converter.Result, w io.Writer) error {
	// 计算网格区域的总像素尺寸
	gridW := result.Width * cellSize  // 网格总宽 = 列数 × 每格宽度
	gridH := result.Height * cellSize // 网格总高 = 行数 × 每格高度

	// 计算底部统计区域的高度
	// (总色数 + 每行列数 - 1) / 每行列数 = 向上取整的行数
	statRows := (len(result.Stats) + statCols - 1) / statCols
	statAreaH := statRows*(statBlockH+statPadding) + 40 // +40 是上方的间距

	// 整张图片的尺寸 = 网格 + 两侧边距 + 统计区
	totalW := gridW + headerSize*2
	totalH := gridH + headerSize*2 + statAreaH

	// 创建一张空白的 RGBA 图片
	img := image.NewRGBA(image.Rect(0, 0, totalW, totalH))

	// 用白色填充整个背景
	// color.White 是 Go 标准库预定义的白色常量
	fillRect(img, 0, 0, totalW, totalH, color.White)

	// ===== 绘制网格区域 =====
	for row := 0; row < result.Height; row++ {
		for col := 0; col < result.Width; col++ {
			bead := result.Grid[row][col]
			// 计算当前格子在图片上的像素位置（加上边距偏移）
			x := headerSize + col*cellSize
			y := headerSize + row*cellSize

			// 用拼豆颜色填充格子
			// color.RGBA{R, G, B, A} 创建一个 RGBA 颜色，A=255 表示完全不透明
			beadColor := color.RGBA{bead.R, bead.G, bead.B, 255}
			fillRect(img, x, y, cellSize, cellSize, beadColor)

			// 绘制格子边框（浅灰色）
			drawRectBorder(img, x, y, cellSize, cellSize, color.RGBA{200, 200, 200, 255})

			// 在格子中央绘制色号文字
			// 根据背景色亮度自动选择黑色或白色文字，确保可读性
			textColor := contrastColor(bead.R, bead.G, bead.B)
			drawCenteredText(img, x, y, cellSize, cellSize, bead.Code, textColor)
		}
	}

	// ===== 绘制列号（顶部和底部）=====
	for col := 0; col < result.Width; col++ {
		x := headerSize + col*cellSize
		label := fmt.Sprintf("%d", col+1) // Sprintf 格式化字符串，%d 是整数
		// 顶部列号
		drawCenteredText(img, x, 0, cellSize, headerSize, label, color.Black)
		// 底部列号
		drawCenteredText(img, x, headerSize+gridH, cellSize, headerSize, label, color.Black)
	}

	// ===== 绘制行号（左侧和右侧）=====
	for row := 0; row < result.Height; row++ {
		y := headerSize + row*cellSize
		label := fmt.Sprintf("%d", row+1)
		// 左侧行号
		drawCenteredText(img, 0, y, headerSize, cellSize, label, color.Black)
		// 右侧行号
		drawCenteredText(img, headerSize+gridW, y, headerSize, cellSize, label, color.Black)
	}

	// ===== 绘制底部颜色统计区 =====
	statStartY := headerSize*2 + gridH + 20
	for i, stat := range result.Stats {
		// 计算当前色块在统计区中的行列位置
		col := i % statCols // % 取余，算出在第几列
		row := i / statCols // / 整除，算出在第几行
		x := headerSize + col*(statBlockW+statPadding)
		y := statStartY + row*(statBlockH+statPadding)

		// 绘制颜色色块
		beadColor := color.RGBA{stat.Color.R, stat.Color.G, stat.Color.B, 255}
		fillRect(img, x, y, statBlockW, 30, beadColor)
		drawRectBorder(img, x, y, statBlockW, 30, color.RGBA{180, 180, 180, 255})

		// 色块上写色号
		textColor := contrastColor(stat.Color.R, stat.Color.G, stat.Color.B)
		drawCenteredText(img, x, y, statBlockW, 30, stat.Color.Code, textColor)

		// 色块下方写使用数量
		countLabel := fmt.Sprintf("%d", stat.Count)
		drawCenteredText(img, x, y+30, statBlockW, 20, countLabel, color.Black)
	}

	// 将图片编码为 PNG 格式并写入输出流
	return png.Encode(w, img)
}

// fillRect 在图片上绘制一个实心矩形
// *image.RGBA 是指针类型，修改会直接影响原图片（不会复制）
func fillRect(img *image.RGBA, x, y, w, h int, c color.Color) {
	for dy := 0; dy < h; dy++ {
		for dx := 0; dx < w; dx++ {
			img.Set(x+dx, y+dy, c) // Set 设置指定坐标的像素颜色
		}
	}
}

// drawRectBorder 绘制矩形边框（只画四条边，不填充内部）
func drawRectBorder(img *image.RGBA, x, y, w, h int, c color.Color) {
	// 画上下两条横线
	for dx := 0; dx < w; dx++ {
		img.Set(x+dx, y, c)     // 上边
		img.Set(x+dx, y+h-1, c) // 下边
	}
	// 画左右两条竖线
	for dy := 0; dy < h; dy++ {
		img.Set(x, y+dy, c)     // 左边
		img.Set(x+w-1, y+dy, c) // 右边
	}
}

// contrastColor 根据背景色亮度决定用黑色还是白色文字
// 这样在深色背景上显示白字，浅色背景上显示黑字，保证可读性
// 使用 ITU-R BT.601 标准的亮度公式
func contrastColor(r, g, b uint8) color.Color {
	// 人眼对绿色最敏感，所以绿色权重最大 (0.587)
	lum := 0.299*float64(r) + 0.587*float64(g) + 0.114*float64(b)
	if lum > 140 {
		return color.Black // 亮背景 → 黑字
	}
	return color.White // 暗背景 → 白字
}

// drawCenteredText 在指定矩形区域内居中绘制文字
func drawCenteredText(img *image.RGBA, x, y, w, h int, text string, c color.Color) {
	// basicfont.Face7x13 是 Go 内置的位图字体，每个字符宽 7px、高 13px
	face := basicfont.Face7x13
	textW := len(text) * 7 // 计算文字总宽度（英文字符每个 7px）
	textH := 13            // 文字高度

	// 计算居中后的起始坐标
	tx := x + (w-textW)/2   // 水平居中
	ty := y + (h+textH)/2 - 2 // 垂直居中（-2 微调，因为字体基线偏移）

	// font.Drawer 是字体渲染器
	d := &font.Drawer{
		Dst:  img,                    // 目标图片
		Src:  image.NewUniform(c),    // 文字颜色（统一颜色的图片源）
		Face: face,                   // 字体
		Dot:  fixed.P(tx, ty),        // 绘制起始点（定点数坐标）
	}
	d.DrawString(text) // 绘制文字
}
