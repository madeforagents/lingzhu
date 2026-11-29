# AGENTS.md

面向 AI 编码助手；改代码前先读，实际代码优先。

## 技术栈与命令

Lingzhu Agent（灵珠）：Go 1.27.3+ + MyGo v0.10.0（native UI）桌面应用，module `lingzhu`，无 cgo。
`go tool mygo dev`｜`go test ./...`｜`go tool mygo vet .`｜`go tool mygo build`；镜像 `$env:GOPROXY="https://goproxy.cn,direct"`
本地 MyGo 源码：`D:\code\github\mygo`；查 API 前 `git checkout v0.10.0` 与 `go.mod` 对齐，勿复制/提交，默认不加 replace

## 结构

`main.go` 只做入口与窗口选项；`internal/app/` 业务与视图（`app.go` 状态与生命周期、`chats.go` 会话动作与持久化、`settings.go` 设置校验与凭据、`view.go` 视图状态与根视图、`chat.go` 消息区、`sidebar.go` 会话列表、`search_view.go` 会话搜索对话框、`settings_view.go` 模型设置对话框、`preferences_view.go` 偏好设置对话框、`appearance_view.go` 外观占位对话框）；`internal/components/` 可复用 UI 组件（主题、标题栏、对比色按钮、导航行、胶囊、消息输入卡片），只接收 props 与回调，不导入 `agent`/`settings`/`llm`；`internal/locales/` 中英文文案与 `mygo generate` 生成的 `catalog_gen.go`；`internal/agent/` 会话/消息模型、流式回复、本地演示与 `conversations.json` 持久化；`internal/llm/` OpenAI 兼容的流式客户端；`internal/settings/` `settings.json` 与系统凭据库中的 API Key；`mygo.json` 打包配置；`resources/` 资源；`.agents/skills/` 为 MyGo 自带说明，勿手改。根目录只放入口、配置和资源，新代码按职责放进 `internal/`。
慢逻辑放 goroutine，经 `win.Update` 回主线程，不改视图中的元素。

## 规则

- 文档优先：动手前先读 `D:\code\github\mygo\docs`（英文原文；`docs-zh` 为中文镜像）里的相关章节，再对照 `D:\code\github\mygo` 源码签名；两者冲突时以源码为准。不要凭记忆猜 API 或控件用法，自绘、窗口、输入等先看 `docs/ui/*.md`，控件优先用文档推荐的 `*Base`。
- MyGo：视图是「状态 → 界面」纯构建；`ui.Element` 不存 app 状态/全局/goroutine，跨帧用 `ui.Handle`/`ui.ListState`；goroutine 改状态用 `win.Update`，慢操作支持 cancel、丢弃过期结果；`ui.List` 每帧设 `Key`/`FollowEnd`，改构建中的集合用 `OnClick`；颜色取 `c.Theme()`，不硬编码。
- 错误处理：可恢复错误显示在界面，不 panic；API Key 只进 `mygo.Secrets`，不写进配置文件、日志或界面。
- 分层：`internal/components` 只做展示与交互（props + 回调），不导入 `agent`/`settings`/`llm`；业务状态和动作放 `internal/app` 的非视图文件，视图文件通过 App 的动作方法改状态，不直接调 `agent` 的方法。
- 多语言：界面文案写进 `internal/locales/zh-Hans.json` 与 `en.json`，视图用 `a.text`（`locales.Messages`）取，组件经 props 接收文案；改完运行 `go tool mygo generate` 更新并提交 `catalog_gen.go`，不留硬编码界面字符串。
- 测试与风格：视图用 `ui.NewTester`；提交前 `gofmt`、`go test ./...`、`go vet ./...`、`go tool mygo vet .`；注释英文、界面文案走 `internal/locales`；优先标准库，不引入 WebView/前端链。
