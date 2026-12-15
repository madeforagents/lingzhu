# AGENTS.md

面向 AI 编码助手；改代码前先读，实际代码优先。

## 技术栈与命令

- 技术栈：Lingzhu Agent（灵珠），Go 1.27.3+ + MyGo v1.0.0-beta.11（native UI）桌面应用；module `lingzhu`，无 cgo。
- 常用命令：
  - `go tool mygo dev`
  - `go test ./...`
  - `go tool mygo vet .`
  - `go tool mygo build`
- 镜像：`$env:GOPROXY="https://goproxy.cn,direct"`
- MyGo 源码与文档：随 `go.mod` 版本在模块缓存中，不加 replace

## 结构

- 根目录：只放入口（`main.go`，窗口选项）、配置（`mygo.json`）和资源（`resources/`）；新代码按职责放进 `internal/`。
- `internal/app/`：业务状态与组合根；`*_view.go` 只做 props 适配与窗口组合，业务文件不导入 UI、不读写 `a.view`，由 `architecture_test.go` 检查。
- `internal/assistant/`：助手运行核心；`agent` 会话/消息/流式回复/工具循环，`permission` 工具权限，`llm` OpenAI 兼容客户端，`provider` 模型目录，`convqueue` 会话排队，`pending` 权限与提问等待队列；不导入 UI 与 app。
- `internal/workspace/`：工作区能力；`tool` 文件读写/搜索/shell，`instructions` AGENTS.md 发现与监听，`job` 后台命令；不导入 UI 与 app。
- `internal/storage/`：持久化；`store` SQLite，`credentials` 系统凭据库中的 API Key；不导入 UI 与 app。
- `internal/ui/components/`：可复用 UI 组件（主题、标题栏、对比色按钮、导航行、胶囊、消息输入卡片）；只接收 props 与回调，不导入 `assistant`/`storage`。
- `internal/ui/views/`：窗口、聊天时间线、侧边栏与对话框；只接收 props/回调/Host 与 `viewmodel` 展示结构，不导入 `app`/`assistant`/`storage`/`workspace`。
- `internal/ui/viewmodel/`：聊天投影、搜索/时间、工具与后台文案等纯展示模型；接收领域数据生成展示结构，不导入 UI 与 `app`。
- `internal/locales/`：中英文文案与 `mygo generate` 生成的 `catalog_gen.go`。
- `.agents/skills/`：MyGo 用法说明，写 MyGo 代码前先读，勿手改。

## 规则

- 文档优先：先读 MyGo 源码旁的 `docs`（`docs-zh` 为中文镜像），再对照源码签名，不要凭记忆猜 API。
- UI 交互：
  - 输入控件聚焦时不要出现边框变色或焦点环等颜色效果；保留光标即可，普通输入框用 `components.QuietTextInput`。
  - 界面不要过度提示：说明和状态保持必要且简短，避免重复解释、教学式文案和层层叠叠的提示。
- 错误处理：
  - 可恢复错误显示在界面，不 panic。
  - API Key 只进 `mygo.Secrets`，不写进配置文件、日志或界面。
- 分层：
  - `internal/assistant`、`internal/workspace`、`internal/storage` 不导入 `internal/ui` 与 `internal/app`。
  - `internal/ui/components` 只做展示与交互（props + 回调），不导入 `assistant`/`storage`。
  - `internal/ui/views` 不导入 `internal/app`、`internal/assistant`、`internal/storage` 与 `internal/workspace`。
  - 业务状态和动作放 `internal/app` 的非视图文件；视图状态放 `*_view.go` 的 view model。
  - 视图文件通过 App 的动作方法改状态，不直接改领域对象字段，也不直接调 `agent` 的方法。
  - `internal/ui/views` 只使用 `viewmodel` 的展示结构、props 与 Host 回调；领域到展示结构的投影放在 `internal/app/*_view.go` 或 `internal/ui/viewmodel`。
  - 业务文件经 App 的通知方法更新对话框，不直接写 `a.view`。
- 多语言：
  - 界面文案写进 `internal/locales/zh-Hans.json` 与 `en.json`，视图用 `a.text`（`locales.Messages`）取，组件经 props 接收文案。
  - 改完运行 `go tool mygo generate` 更新并提交 `catalog_gen.go`。
  - 不留硬编码界面字符串。
- 测试与风格：
  - 小改动（如间距、颜色、文案微调）不专门新增测试，运行现有相关测试即可。
  - 提交前运行：`gofmt`、`go test ./...`、`go vet ./...`、`go tool mygo vet .`。
  - gopls：提交前对全部 `.go` 文件运行 `gopls check -severity=hint`，保持 0 条提示。
  - 现代写法：`range n` 代替下标循环；`min`/`max` 代替边界 `if`；`slices.Backward`、`slices.Contains`；`maps.Copy`；`strings.Cut`/`CutPrefix`/`CutLast`/`SplitSeq`；`fmt.Fprintf` 代替 `WriteString(fmt.Sprintf(...))`；`errors.AsType`；嵌入字段字面量省略内层类型；删掉未使用参数。
  - 注释英文，每条最多一行；函数内部不写注释，必要说明放进函数上方的单行文档注释。
  - 生成文件（如 `internal/locales/catalog_gen.go`）保留生成器格式，不手改。
  - 界面文案走 `internal/locales`。
  - 优先标准库，不引入 WebView/前端链。
