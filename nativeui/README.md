# 原生桌面

从 [app/app.go](app/app.go) 查看应用初始化，从 [app/tabs.go](app/tabs.go) 跟踪标签和会话的创建、切换与释放。根目录的 `window*.go` 负责选择窗口实现，项目入口 `app_native.go` 提供宿主适配。

[功能及右键菜单对齐清单](../docs/dev/nativeui-parity.md) 按 WebView 的入口列出对照组件、原生目录、差异与验收条件。

## 组件目录

| WebView | 原生目录 | 职责 |
| --- | --- | --- |
| `App.vue` | `app/` | 窗口、事件、布局、快捷键调度和跨页操作 |
| `AppHeader.vue`、`TabBar.vue` | `components/header/` | 标题栏、标签与主菜单 |
| `Sidebar.vue`、`SidebarPanels.vue`、`DockHost.vue` | `components/sidebar/` | 停靠区和侧栏面板 |
| `StartTabContent.vue` | `components/start/` | 开始页和快速连接 |
| `ConnectionForm.vue`、`GroupDialog.vue` | `components/connection/` | 连接与分组表单 |
| `TerminalTabContent.vue`、`BaseTerminal.vue`、`TerminalGutter.vue` | `components/terminal/` | 会话视图、输入、输出与行号 |
| `FileTabContent.vue`、`FileSidebar.vue` | `components/files/` | 本地与远程文件、传输 |
| `DBTabContent.vue` 等 | `components/database/` | 数据库与查询 |
| `ContainerTabContent.vue`、`K8sTabContent.vue` | `components/containers/` | 容器与 Kubernetes |
| `MonitorTabContent.vue`、`MonitorOverviewSidebar.vue` | `components/monitor/` | 监控概览和明细 |
| `AISidebar.vue`、`AIMessage.vue` | `components/ai/` | 对话、模型与工具 |
| 远程桌面、网页标签 | `components/desktop/`、`components/browser/` | 画面、输入与导航 |
| `SettingsTab.vue` 等 | `components/settings/` | 设置分区与编辑框 |
| `ToolsTabContent.vue` 等 | `components/tools/` | 工具页和子工具 |
| `components/icons/` | `components/icons/` | 通用及品牌图标 |

## 共用能力

- 组件从 `workspace.Context` 访问共享状态，通过 `workspace.Actions` 调用跨页操作。页面共享信息见 `workspace.Page`。
- 宿主服务接口在 `services/`，复用逻辑在 `composables/`，翻译在 `i18n/`，主题在 `theme/`，预览数据在 `preview/`。
- 共用按钮与字体在 `components/`。布局尺寸通过 `Metrics.Px` 换算，注意区分系统 DPI 和应用缩放。
- 组件测试随包存放。跨组件回归测试在 `app/`，运行方式见 [FluidUI 测试说明](../docs/dev/fluidui-testing.md)。

```sh
go run -modfile=fluidui.mod -mod=readonly ./scripts/fluidgo test -tags fluidui,fluidpreview -run '^TestFluidUI' . ./nativeui/...
```
