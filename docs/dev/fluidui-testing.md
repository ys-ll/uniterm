# FluidUI 桌面长期测试

迁移来自 `test/fluidui-long-term`，起点为 `7a3afbb6`。整合基线、验证结果和待办见[迁移阶段性总结](fluidui-migration-status.md)。合并前保留 Vue 桌面、Server 和 Android 的默认构建方式。仅测试桌面使用 `fluidui.mod` 和 `fluidui.sum`。更新主线依赖时需要同步检查两组模块文件。不要对 Server 使用实验模块文件，官方 Wails 3.2 不提供项目定制的 MethodFilter。

## Windows 原生窗口

在 PowerShell 中使用已有前端资源构建并启动。保留参数引号，避免 PowerShell 拆分模块文件名和构建标签。

```powershell
go run '-modfile=fluidui.mod' -mod=readonly ./scripts/fluidgo build -tags 'production,fluidui' -ldflags '-H windowsgui' -o bin/uniterm-fluidui.exe .
if ($LASTEXITCODE -eq 0) { Start-Process .\bin\uniterm-fluidui.exe }
```

Windows 的字体回退、分数缩放和渲染内存优化由 `scripts/fluidgo` 应用到临时 Wails 副本。直接运行 `go build` 会跳过这些改动。升级 Wails 后需复查 `scripts/fluidgo/render.go` 中的匹配位置。

验证时将显示缩放设为 125%，让客户区宽高不能被 5 整除。对比最大化前后同一位置的标题栏文字和图标，检查窗口边缘点击和输入法候选框位置。分别记录启动峰值、空闲 10 秒和最大化还原后空闲 10 秒的工作集。首次配置界面使用 WebView，请在完成配置后重启再测。

## macOS 数据隔离

长期测试脚本在 macOS 上启用 `fluidui,fluidpreview`。首次启动从已初始化的默认配置目录复制到同级 `uniTerm-FluidUI-Preview`，复制前后逐文件校验。缺少凭据元数据、连接文件或设置时停止启动。自定义目录、便携模式、符号链接和特殊文件暂不支持。预览窗口侧栏标有 Preview。后续启动复用副本，正式版和预览版的新增、修改、删除互不回写。副本依赖原有系统钥匙串或主密码，不可用作独立的凭据备份。

预览版禁用配置同步、切换数据目录、凭据重置与换密，跳过自动启动隧道和 MCP 服务。手动连接、执行命令、访问外部文件和修改主机信任记录仍可能产生实际影响。只使用测试目标。普通 `fluidui` 构建没有目录隔离，其他平台请使用独立系统账号。切换 Vue 界面不会改变当前构建的数据隔离模式。

### 仅含 Test Files 的演示模式

在 macOS 上使用已构建的前端资源，执行以下命令启动一次性演示。每次都新建临时目录，测试密钥只在本进程有效。退出后不要依赖演示数据恢复，勿输入真实凭据。即使是演示模式，手动打开本地终端或访问文件仍会影响本机。

```sh
go run -modfile=fluidui.mod -mod=readonly ./scripts/fluidgo build \
  -tags fluidui,fluidpreview,fluiddemo -o bin/uniterm-demo .
./bin/uniterm-demo
```

## 使用方法

沿用仓库的 Go、Node 和 Wails 构建环境。在独立检出目录运行，使用单独的测试账号和测试连接。分支隔离不能隔离现有用户配置、系统钥匙串或远程操作。关闭其他 uniTerm 实例后启动，避免单实例机制将请求转发给旧版本。

已有 frontend/bindings 和 frontend/node_modules 时可直接执行最后两行。首次检出时按照项目的构建流程生成绑定。Linux 生成绑定时在 production 后追加 ,gtk3。

```bash
(cd frontend && npm ci)
wails3 generate bindings -f '-tags production' -clean=true
FLUIDUI_REPEAT=10 bash scripts/test-fluidui.sh
./bin/uniterm-fluidui
```

脚本执行前端菜单和面板用例、构建 Vue 资源、重复运行 Go 竞态检测和终端缓冲基准测试，最后生成本机测试程序。竞态检测需要启用 CGO 和受支持的工具链。Windows 可使用 Git Bash，程序带 .exe 后缀。已有前端资源时，macOS 可只构建测试程序。

```bash
go run -mod=readonly -modfile=fluidui.mod ./scripts/fluidgo build -tags production,fluidui,fluidpreview -o bin/uniterm-fluidui .
```

请先在正式版完成首次配置。测试程序可通过环境变量回退到 Vue。

```bash
UNITERM_UI=vue ./bin/uniterm-fluidui
```

需要回到主线定制 Wails 时，使用原项目的默认构建流程。环境变量仅切换界面。

## 功能分工

- 原生界面覆盖终端、简易工作区、连接管理、文件浏览、数据库查询、监控和容器等常用操作。侧栏、收藏和开始页连接卡片均有右键菜单，行尾的更多按钮共用菜单逻辑。
- 从主菜单进入 Vue，或在连接菜单中选择 Vue 打开指定连接。完整表单可从原生表单的 Vue 按钮进入。原生 AI 历史只在当前进程保留最近 20 次已切换的对话。完整 AI 工具能力使用 Vue。
- 主密码解锁、MCP 审批、SSH 指纹核验、深链接、已保存工作区、远程桌面、SCP 和未迁移的类型使用同进程 Wails 兼容窗口。关闭兼容窗口会隐藏它，关闭其中的会话标签才能结束对应连接。
- Kubernetes 原生视图支持命名空间、资源列表、JSON 详情和按容器查看最近 200 行日志。实时日志、Exec、资源编辑等操作进入 Vue。资源查询不启用后台轮询。

## 交互回归

- 开始页的最近和全部分别折叠。分组旁的加号可创建首个分组。首页和侧栏使用同一套类型菜单，分别筛选，数据库和容器支持子类型。
- 右键点击顶部会话标签。用测试 SSH 验证复制通道、拆分、断线重连、文件传输和监控。拆分保留原会话，继续拆分会按最后选择的方向排列同一标签下的面板。广播目标用红色图标标记，开启后会收到其他原生终端的键盘输入，包括密码。仅对测试环境启用。
- AI 输入框上方的加号可关联已连接终端。发送时只附加终端类型，不自动附加终端输出。完整的单行 sh、bash、shell、zsh 代码块可按目标手动执行，默认每条确认。更改右下角审核模式只影响本次原生窗口，危险指令始终需要确认。重连后需重新关联，旧回复不能发送到新会话。
- 右上菜单的导入、导出、检查更新和 AI 配置复用 Vue 窗口。预览版的配置同步和凭据保护限制仍然适用。

## 测试记录与合并条件

按平台记录提交、系统版本、运行时长、连接类型、并发会话数、错误、内存及退出后残留。只使用脱敏日志。每次候选提交重复下表，将结果与相同机器、相同负载、相同配置的主线比较。

| 场景 | 观察点 |
| --- | --- |
| 连接管理 | 侧栏、收藏、分组、搜索结果和卡片右键显示操作，不触发连接。检查编辑、改名、复制、禁用文件传输、移组及删除取消 |
| 安全与认证 | 首次启动、解锁失败与重试，主机指纹变化显示新旧指纹，审批并发、拒绝及超时，取消后不放行 |
| 终端 | 中文输入、连续粘贴、tmux、Vim、切换标签、流量高峰及断网重连，观察乱序、回显和历史 |
| 生命周期 | 多轮快速建连和关闭、工作区关闭、应用退出，核对进程、FD、会话及代理数量是否恢复 |
| 业务操作 | 文件传输和失败重试、只读数据库查询、Kubernetes 资源与日志、RDP/VNC/SPICE 连接及重定向 |
| AI | 流式生成时取消或新建会话，旧回复不会覆盖新会话，切换后草稿仍可编辑 |
| 性能 | 冷启动、空闲及多会话持续输出下的 CPU、RSS、延迟、GC 与基线对比。缓冲区微基准不能替代整机测量 |
| 回退 | 使用 UNITERM_UI=vue 复测，单独构建默认桌面、Server 和 Android，检查服务端权限策略保持生效 |

任何崩溃、凭据异常、未授权操作、数据损坏、关键连接不可用、资源持续增长均阻止默认切换。跨平台实机验证和长时间运行记录完成后再评审迁移。本分支不自动合并，不替换正式版本。

## Preview terminal geometry and retention

The FluidUI dev config uses `go run -modfile=fluidui.mod -mod=readonly ./scripts/fluidgo build`.
Wails v3.2.0 fixes terminal row height at ceil(1.55 × font size). The helper
copies the locally resolved module to a temporary directory, adds a metrics
method to this disposable copy, and runs Go with a temporary module replacement.
Stock builds retain the upstream row height. The preview instead uses
round(1.15 × font size), an approximation of the reference screenshots.
The preview shares the same metrics across paint, hit testing, PTY size and
line numbers. At 14 px, expect a 16 px row. No module cache sources are edited.
The temporary module adds build time and disk usage. Recheck this adapter
before changing Wails versions.

After building the frontend, run these commands from the repository root
on macOS with the existing Go modules cached. Use a fresh output folder for
each run. Set UNITERM_SPLIT_DOWN to 1 for the other split direction.

```sh
capture=$(mktemp -d)
GOPROXY=off UNITERM_CAPTURE="$capture" UNITERM_SPLIT_DOWN=0 UNITERM_PARITY_STRICT=1 \
  go run -modfile=fluidui.mod -mod=readonly ./scripts/fluidgo test \
  -tags fluidui,fluidpreview,fluiduitest -race -count=1 -v -run '^(TestCapture$|TestFluidUI)' . ./nativeui/...
```

TestCapture runs the offscreen renderer and a local SSH/SFTP test peer.
Inspect ssh-default.png and monitor-combined.png. This does not exercise
Metal presentation or a production remote host. TestFluidUIRetainedScrollback
also runs on stock builds. It checks background output, search and gutter
toggles, alternate screens and disposal. The helper additionally enables
the zoom and compact row-height assertions. Changes to split topology,
language, history limits or theme can still rebuild a terminal from its
bounded replay buffer.
