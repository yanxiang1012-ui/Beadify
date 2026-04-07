// palette 包负责拼豆色卡的数据结构和颜色匹配算法
// 核心功能：给定任意一个颜色，找到最接近的拼豆色号
package palette

import (
	"image/color" // Go 标准库的颜色接口
	"math"        // 数学函数（Pow, Cbrt 等）
)

// BeadColor 表示一颗拼豆的颜色信息
// 在 Go 中，struct 类似其他语言的 class，用来组合多个字段
type BeadColor struct {
	Code    string // 色号，如 "A4"、"G13"
	R, G, B uint8  // RGB 三个通道，uint8 范围是 0-255
}

// Palette 是色卡集合，包含所有可用的拼豆颜色
// 大写字母开头的字段（Colors）是"导出的"（public），外部包可以访问
// 小写字母开头的字段（labCache）是"未导出的"（private），只有本包能访问
type Palette struct {
	Colors   []BeadColor // []BeadColor 是切片（slice），类似动态数组
	labCache []LabColor  // 预计算的 Lab 颜色缓存，避免重复计算
}

// labColor 表示 CIE Lab 色彩空间中的颜色
// Lab 色彩空间的优点：两个颜色的数值差异 ≈ 人眼感知的差异
// 而 RGB 空间中数值接近的两个颜色，人眼看起来可能差别很大
// LabColor 表示 CIE Lab 色彩空间中的颜色（导出类型，供其他包使用）
// Lab 色彩空间的优点：两个颜色的数值差异 ≈ 人眼感知的差异
type LabColor struct {
	L, A, B float64 // L=亮度(0-100), A=红绿轴, B=黄蓝轴
}

// NewPalette 创建一个色卡实例
// 参数 colors 是所有拼豆颜色的切片
// 返回 *Palette（指针类型），避免复制整个结构体
func NewPalette(colors []BeadColor) *Palette {
	// &Palette{...} 创建一个 Palette 实例并返回它的指针
	p := &Palette{
		Colors:   colors,
		labCache: make([]LabColor, len(colors)), // make 用来创建切片/map/channel
	}
	// 预先把所有颜色从 RGB 转换为 Lab，后续匹配时就不用重复转换了
	// range 遍历切片，i 是索引，c 是当前元素的副本
	for i, c := range colors {
		p.labCache[i] = RGBToLab(c.R, c.G, c.B)
	}
	return p
}

// FindClosest 找到色卡中与给定颜色最接近的拼豆颜色
// 这是 Palette 的"方法"（method），(p *Palette) 是接收者（receiver）
// 类似其他语言中的 this/self
// 参数 c 是 color.Color 接口类型——Go 中任何实现了 RGBA() 方法的类型都满足这个接口
func (p *Palette) FindClosest(c color.Color) BeadColor {
	// color.Color 接口的 RGBA() 返回的是 0-65535 范围的 uint32
	// 我们需要转换为 0-255 范围的 uint8
	r32, g32, b32, _ := c.RGBA()  // _ 表示忽略第四个返回值（alpha 透明度）
	r8 := uint8(r32 >> 8)         // >> 8 等价于 / 256，将 0-65535 映射到 0-255
	g8 := uint8(g32 >> 8)
	b8 := uint8(b32 >> 8)

	// 将目标颜色也转换为 Lab 空间
	target := RGBToLab(r8, g8, b8)

	// 遍历所有色卡颜色，找色差最小的那个
	bestIdx := 0
	bestDist := math.MaxFloat64 // 初始化为最大浮点数
	for i, lab := range p.labCache {
		d := deltaE(target, lab)
		if d < bestDist {
			bestDist = d
			bestIdx = i
		}
	}
	return p.Colors[bestIdx]
}

// deltaE 计算两个 Lab 颜色之间的色差（CIE76 标准）
// 色差越小，两个颜色越接近
// 小写字母开头的函数是包内私有的，外部无法调用
func deltaE(a, b LabColor) float64 {
	dl := a.L - b.L
	da := a.A - b.A
	db := a.B - b.B
	// 返回欧氏距离的平方（省略 sqrt，因为只需要比较大小，不影响排序）
	return dl*dl + da*da + db*db
}

// rgbToLab 将 RGB 颜色转换为 CIE Lab 颜色
// 转换链路: sRGB → 线性 RGB → XYZ → Lab
// RGBToLab 将 RGB 颜色转换为 CIE Lab 颜色（导出函数，供其他包使用）
// 转换链路: sRGB → 线性 RGB → XYZ → Lab
func RGBToLab(r, g, b uint8) LabColor {
	// 第一步：sRGB 转线性 RGB（去除 gamma 校正）
	// float64(r) 是类型转换，把 uint8 转为 float64
	rr := srgbToLinear(float64(r) / 255.0)
	gg := srgbToLinear(float64(g) / 255.0)
	bb := srgbToLinear(float64(b) / 255.0)

	// 第二步：线性 RGB 转 XYZ 色彩空间（通过一个 3x3 矩阵变换）
	// 这些系数是 sRGB 标准定义的，D65 光源（模拟日光）
	x := 0.4124564*rr + 0.3575761*gg + 0.1804375*bb
	y := 0.2126729*rr + 0.7151522*gg + 0.0721750*bb
	z := 0.0193339*rr + 0.1191920*gg + 0.9503041*bb

	// 第三步：XYZ 转 Lab（除以 D65 白点的 XYZ 值进行归一化）
	x /= 0.95047
	y /= 1.00000
	z /= 1.08883

	// 应用 Lab 的非线性变换函数
	x = labF(x)
	y = labF(y)
	z = labF(z)

	return LabColor{
		L: 116.0*y - 16.0,   // 亮度分量
		A: 500.0 * (x - y),  // 红绿分量
		B: 200.0 * (y - z),  // 黄蓝分量
	}
}

// srgbToLinear 将 sRGB 的 gamma 校正值转换为线性值
// sRGB 标准使用分段函数：低值部分是线性的，高值部分是幂函数
func srgbToLinear(v float64) float64 {
	if v <= 0.04045 {
		return v / 12.92
	}
	return math.Pow((v+0.055)/1.055, 2.4) // math.Pow(底数, 指数)
}

// labF 是 XYZ→Lab 转换中的非线性函数
// math.Cbrt 是立方根函数
func labF(t float64) float64 {
	if t > 0.008856 {
		return math.Cbrt(t) // 立方根
	}
	return 7.787*t + 16.0/116.0
}
