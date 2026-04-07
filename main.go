// main.go 是程序的入口文件
// 在 Go 中，package main + func main() 组合表示这是一个可执行程序的起点
package main

import (
	"beadify/handler" // 导入本项目的 handler 包，处理 HTTP 请求
	"embed"           // Go 1.16+ 内置的嵌入文件包
	"fmt"             // 格式化输出（类似其他语言的 printf）
	"log"             // 日志包，log.Fatal 会在出错时打印错误并退出程序
	"net/http"        // Go 标准库的 HTTP 服务器包
)

// //go:embed 是编译器指令（directive），不是普通注释！
// 它会在编译时把 static 目录下的所有文件打包进二进制可执行文件中
// 这样发布时只需要一个文件，不再依赖外部的 static/ 目录
//
// embed.FS 是一个只读的虚拟文件系统，实现了 fs.FS 接口
// 你可以像操作真实文件一样读取里面的内容

//go:embed static/*
var staticFiles embed.FS

func main() {
	// http.NewServeMux() 创建一个"路由器"（多路复用器）
	// 它负责把不同的 URL 路径分发给对应的处理函数
	mux := http.NewServeMux()

	// 注册所有路由，并传入嵌入的静态文件系统
	handler.RegisterRoutes(mux, staticFiles)

	// 监听地址，":8080" 表示监听本机所有网卡的 8080 端口
	addr := ":8080"
	fmt.Printf("Beadify 拼豆设计稿生成器已启动: http://localhost%s\n", addr)

	// http.ListenAndServe 启动 HTTP 服务器，这是一个阻塞调用（程序会一直运行在这里）
	// 如果启动失败（比如端口被占用），log.Fatal 会打印错误并退出
	log.Fatal(http.ListenAndServe(addr, mux))
}
