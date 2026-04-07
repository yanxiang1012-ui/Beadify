# Beadify - 拼豆设计稿生成器

上传一张图片，自动生成 MARD 拼豆设计稿 PNG，包含色号网格、行列编号和用色统计。

## 快速开始

```bash
cd beadify
go run main.go
```

浏览器打开 `http://localhost:8080`

## 项目结构

```
beadify/
├── main.go                  # 入口，启动 HTTP 服务，embed 嵌入静态文件
├── go.mod
├── handler/
│   └── handler.go           # HTTP 路由和请求处理（上传图片、参数解析）
├── palette/
│   ├── palette.go           # 色卡数据结构、CIE Lab 色差匹配算法
│   └── mard.go              # MARD 221色 RGB 数据（从 pixel-beads.com 提取）
├── converter/
│   └── converter.go         # 图片缩放 → 颜色量化 → 合并相似色 → 去杂色
├── renderer/
│   └── renderer.go          # 生成最终 PNG（网格 + 色号 + 行列号 + 色卡统计）
├── static/
│   └── index.html           # 前端页面（单文件，无框架依赖）
└── demo/                    # 参考资料（MARD 色卡网页）
```

## 核心流程

```
用户上传图片 → 缩放到拼豆板尺寸 → 逐像素匹配最近的 MARD 色号
    → 合并相似色（消除肉眼无法区分的近似色）
    → 限制颜色种类数（减少杂色）
    → 去除小色块（消除孤立杂点）
    → 生成设计稿 PNG
```

## 功能参数

| 参数 | 说明 | 默认值 |
|------|------|--------|
| 预设尺寸 | 单板 29x29 / 双板 / 四板 / 六板 / 自定义 | 单板 29x29 |
| 最大颜色数 | 限制使用的颜色种类，减少杂色 | 16 色 |
| 最小色块面积 | 小于该面积的连通区域会被周围主色替换 | 2 格 |
| 合并相似色 | CIE Lab 色差阈值，合并肉眼难以区分的颜色 | 15（推荐） |
| 导出文件名 | 下载 PNG 时的文件名 | 拼豆设计稿 |

## 色卡数据

使用 MARD 品牌 221 全实色色卡，RGB 数据从 [pixel-beads.com](https://www.pixel-beads.com/zh/mard-bead-color-chart) 提取。

色系分布：
- **A 列 (26色)**: 黄色/橙色系
- **B 列 (32色)**: 绿色系
- **C 列 (29色)**: 蓝色/青色系
- **D 列 (26色)**: 紫色系
- **E 列 (24色)**: 粉色/玫红系
- **F 列 (25色)**: 红色系
- **G 列 (21色)**: 棕色/肤色系
- **H 列 (23色)**: 灰白/中性色系
- **M 列 (15色)**: 灰绿/灰棕系

## 颜色匹配算法

使用 CIE Lab 色彩空间 + CIE76 色差公式，比 RGB 欧氏距离更接近人眼感知。

转换链路：`sRGB → 线性 RGB → XYZ (D65) → CIE Lab`

## 编译打包

编译后的可执行文件已包含前端页面（通过 `go:embed`），分发时只需一个文件。

```bash
# Mac Apple Silicon (M1/M2/M3/M4)
GOOS=darwin GOARCH=arm64 go build -o beadify-mac-arm64 main.go

# Mac Intel
GOOS=darwin GOARCH=amd64 go build -o beadify-mac-amd64 main.go

# Windows 64位
GOOS=windows GOARCH=amd64 go build -o beadify.exe main.go

# Linux 64位
GOOS=linux GOARCH=amd64 go build -o beadify-linux main.go
```

对方拿到文件后：
1. 运行可执行文件（Mac/Linux 终端执行 `./beadify-xxx`，Windows 双击 `.exe`）
2. 浏览器打开 `http://localhost:8080`
3. 关闭时终端按 `Ctrl+C` 停止

## 停止端口占用

如果提示 `address already in use`，说明上次的进程还在运行：

```bash
# Mac / Linux
lsof -ti:8080 | xargs kill -9

# Windows (PowerShell)
Get-Process -Id (Get-NetTCPConnection -LocalPort 8080).OwningProcess | Stop-Process -Force
```

## 技术栈

- **后端**: Go (标准库 `net/http` + `golang.org/x/image`)
- **前端**: 原生 HTML/CSS/JS（无框架）
- **嵌入**: `go:embed` 将前端打包进二进制
- **无外部依赖**: 不需要数据库、Node.js 或任何运行时
