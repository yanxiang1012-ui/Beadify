// handler 包负责处理 HTTP 请求
// 在 Go 的 Web 开发中，handler（处理器）是响应客户端请求的函数
package handler

import (
	"beadify/converter" // 图片转换
	"beadify/palette"   // 色卡
	"beadify/renderer"  // 设计稿渲染
	"fmt"               // 格式化
	"image"             // 图片解码
	"io/fs"             // 文件系统接口（Go 1.16+）
	"net/http"          // HTTP 服务
	"strconv"           // 字符串↔数字转换

	// 下划线 _ 开头的导入叫做"副作用导入"（side-effect import）
	// 虽然代码中没有直接使用这些包，但导入它们会自动注册对应格式的图片解码器
	// 这样 image.Decode() 就能识别 JPEG、PNG、GIF 格式了
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
)

// 包级变量：在程序启动时初始化一次，整个程序生命周期内共享
// 色卡只需要创建一次，所有请求都可以复用
var pal = palette.MARDPalette()

// RegisterRoutes 注册所有 HTTP 路由
// *http.ServeMux 是 Go 的 HTTP 路由器
// fs.FS 是文件系统接口——这里传入的是 embed.FS（嵌入的文件系统）
// 大写字母开头的函数是"导出的"（public），可以被其他包调用
func RegisterRoutes(mux *http.ServeMux, staticFS fs.FS) {
	// fs.Sub 从嵌入的文件系统中取出 "static" 子目录
	// 因为 embed 嵌入时保留了目录结构（static/index.html），
	// 我们需要去掉 "static/" 前缀，这样访问 "/" 就能对应到 index.html
	//
	// 举个例子：
	//   嵌入的路径是 "static/index.html"
	//   fs.Sub 去掉 "static" 前缀后变成 "index.html"
	//   这样 http.FileServer 访问 "/" 时就能找到 index.html
	subFS, _ := fs.Sub(staticFS, "static")

	// http.FileServer 创建一个文件服务器，用于返回静态文件
	// http.FS() 把 fs.FS 接口转换为 http.FileSystem 接口
	mux.Handle("/", http.FileServer(http.FS(subFS)))

	// 生成接口
	mux.HandleFunc("/api/generate", handleGenerate)
}

// handleGenerate 处理图片上传和设计稿生成
// 这是整个应用的核心 API
func handleGenerate(w http.ResponseWriter, r *http.Request) {
	// 只接受 POST 请求（因为要上传文件）
	if r.Method != http.MethodPost {
		// http.Error 返回错误响应，包含错误信息和 HTTP 状态码
		http.Error(w, "仅支持 POST 请求", http.StatusMethodNotAllowed)
		return // 提前返回，不继续执行后面的代码
	}

	// 解析 multipart 表单数据（用于文件上传）
	// 10 << 20 = 10 * 1048576 = 10MB，限制上传文件最大 10MB
	// << 是左移运算符，相当于乘以 2 的 N 次方
	if err := r.ParseMultipartForm(10 << 20); err != nil {
		// Go 的错误处理模式：if err := xxx(); err != nil { 处理错误 }
		// 这是 Go 中最常见的模式之一，你会在各种代码中看到它
		http.Error(w, "表单解析失败: "+err.Error(), http.StatusBadRequest)
		return
	}

	// 获取用户设置的宽度
	// r.FormValue("width") 返回表单中 name="width" 的值（字符串类型）
	// strconv.Atoi 将字符串转为整数（Atoi = ASCII to Integer）
	width, err := strconv.Atoi(r.FormValue("width"))
	if err != nil || width < 1 || width > 200 {
		http.Error(w, "宽度无效（范围 1-200）", http.StatusBadRequest)
		return
	}
	// 获取用户设置的高度
	height, err := strconv.Atoi(r.FormValue("height"))
	if err != nil || height < 1 || height > 200 {
		http.Error(w, "高度无效（范围 1-200）", http.StatusBadRequest)
		return
	}

	// 获取上传的图片文件
	// r.FormFile 返回三个值：文件句柄、文件信息、错误
	// Go 函数可以返回多个值，这也是 Go 的特色之一
	file, _, err := r.FormFile("image")
	if err != nil {
		http.Error(w, "未上传图片", http.StatusBadRequest)
		return
	}
	// defer 关键字：延迟执行，会在当前函数返回前执行
	// 常用于关闭文件、释放资源，确保不会忘记释放
	// 无论函数是正常返回还是提前 return，defer 都会执行
	defer file.Close()

	// 解码图片（自动识别 JPEG/PNG/GIF 格式）
	// 这里能识别多种格式，就是因为上面 import _ "image/jpeg" 等注册了解码器
	img, _, err := image.Decode(file)
	if err != nil {
		http.Error(w, "图片解码失败: "+err.Error(), http.StatusBadRequest)
		return
	}

	// 获取优化参数（可选，不传则为 0，表示不启用）
	maxColors, _ := strconv.Atoi(r.FormValue("maxColors"))
	minCluster, _ := strconv.Atoi(r.FormValue("minCluster"))
	mergeSimilar, _ := strconv.ParseFloat(r.FormValue("mergeSimilar"), 64)

	// 核心处理：把图片转换为拼豆网格
	opts := converter.Options{
		MaxColors:    maxColors,    // 限制颜色种类数，0=不限制
		MinCluster:   minCluster,   // 最小色块面积，0=不处理
		MergeSimilar: mergeSimilar, // 合并相似色阈值，0=不合并
	}
	result := converter.Convert(img, width, height, pal, opts)

	// 设置 HTTP 响应头
	// Content-Type 告诉浏览器返回的是 PNG 图片
	w.Header().Set("Content-Type", "image/png")
	// Content-Disposition 建议浏览器的文件名（inline 表示在浏览器中显示，而不是下载）
	w.Header().Set("Content-Disposition",
		fmt.Sprintf("inline; filename=\"bead_pattern_%dx%d.png\"", width, height))

	// 渲染设计稿 PNG 并直接写入 HTTP 响应流
	// 这里 w（http.ResponseWriter）实现了 io.Writer 接口
	if err := renderer.Render(result, w); err != nil {
		http.Error(w, "渲染失败: "+err.Error(), http.StatusInternalServerError)
	}
}
