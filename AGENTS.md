# AGENTS.md

面向 AI 编码助手；改代码前先读，实际代码优先。

## 技术栈与命令

Lingzhu Agent（灵珠）：Go 1.27.3+ + MyGo v0.10.0（native UI）桌面应用，module `lingzhu`，无 cgo。
`go tool mygo dev`｜`go test ./...`｜`go tool mygo vet .`｜`go tool mygo build`；镜像 `$env:GOPROXY="https://goproxy.cn,direct"`
本地 MyGo 源码：`D:\code\github\mygo`；查 API 前 `git checkout v0.10.0` 与 `go.mod` 对齐，勿复制/提交，默认不加 replace

## 结构

`main.go` 入口与视图；`main_test.go` 视图测试；`mygo.json` 打包配置；`resources/` 资源；`.agents/skills/` 为 MyGo 自带说明，勿手改。
`main.go` 只做窗口/状态/view 组装；慢逻辑放 goroutine，不进视图。

## 规则

- MyGo：视图是「状态 → 界面」纯构建；`ui.Element` 不存 app 状态/全局/goroutine，跨帧用 `ui.Handle`/`ui.ListState`；goroutine 改状态用 `win.Update`，慢操作支持 cancel、丢弃过期结果；`ui.List` 每帧设 `Key`/`FollowEnd`，改构建中的集合用 `OnClick`；颜色取 `c.Theme()`，不硬编码。
- 错误处理：可恢复错误显示在界面，不 panic。
- 测试与风格：视图用 `ui.NewTester`；提交前 `gofmt`、`go test ./...`、`go vet ./...`、`go tool mygo vet .`；注释英文、界面中文；优先标准库，不引入 WebView/前端链。
