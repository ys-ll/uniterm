# 原生桌面与 WebView 对齐清单

以 `feat/nativeui` 的 `e4821c44` 为起点，对照同一版本的 [App.vue](../../frontend/src/App.vue)、[面板注册表](../../frontend/src/stores/uiLayoutStore.ts)、[连接类型表](../../frontend/src/utils/connectionTypes.ts)、[终端菜单](../../frontend/src/composables/useTerminalMenu.ts) 和 [快捷键](../../frontend/src/composables/useKeyboardShortcuts.ts)。下表覆盖 189 个 Vue 组件，另将 132 个品牌图标归入 M01。组件被列出只表示纳入比对。

按 A 到 M 推进，同一功能的弹窗与右键菜单随所属模块一起做，再按 K、L 复查。每块单独提交并记录实测范围。原生落点指当前目录或计划承接目录。子菜单、空白区、表头和选区都要单独触发。

- **部分** 表示有原生实现，仍有差异或只测过部分路径。**缺口** 表示整页或关键路径缺失。
- **待核** 表示还需逐项核对。**混合** 表示部分内容由 WebView 承载。**平台** 表示仅在相应环境适用。
- **已验** 仅用于同一组数据下通过对照的整行。检查浅色和深色、中文和英文、100% / 125% / 150% 缩放、窗口与最大化、长文本和窄屏。核对字号、间距、图标、焦点、快捷键、空态、错误、取消、断线、资源释放及重启后状态。
- 菜单还需检查不同协议、只读、单选、多选、后台标签、权限和运行状态。复制或执行要验证目标和结果，删除、覆盖、批量操作使用隔离测试数据。

- [A 窗口、标题栏、标签栏](#group-a)
- [B 停靠区与每个侧栏](#group-b)
- [C 开始页、终端与工作区](#group-c)
- [D 文件与文件传输](#group-d)
- [E 数据库与搜索服务](#group-e)
- [F 容器、Kubernetes、监控](#group-f)
- [G 远程桌面与网页](#group-g)
- [H 工具箱与网络工具](#group-h)
- [I 连接表单和分组](#group-i)
- [J 设置页的 15 个分区](#group-j)
- [K 对话框、抽屉及临时提示](#group-k)
- [L 右键菜单，按触发位置验收](#group-l)
- [M 共用能力与平台差异](#group-m)

## 分块进度

- **A03–A05、L02–L03** 已接入标题栏快速设置、两种面板按钮布局、关闭键方向、数字快捷键、新建动作、标签色和锁定保护。[交互测试](../../nativeui/app/header_test.go) 覆盖右击空白区、持久化、悬停、关闭非活动页、锁定、新建、按键切换。完整视觉对照、MCP、录制和占用态仍待核。
- **A05–A07** 增加标签溢出列表、活动项定位、横向滚动、拖动排序和取消。通过 `scripts/fluidgo` 构建时还支持纵向滚轮横移和中键关闭。Windows 125% 下以 11 个标签检查了单行省略、锁图标、更多与加号位置。连接拖入工作区和跨窗口拖放仍需核对。
- **A05、L03–L05** 增加双击和右键原位改名、按连接类型和状态筛选菜单、文件与数据库等页面重连、显示快捷键。已用隔离测试验证菜单组合和后台数据库重连时的会话替换，真实服务断线恢复、工作区保存与解散、传输操作待核。
- **L04、C04、J03** 接通终端时间戳，支持时间、毫秒、日期时间三种格式。行号与时间可独立开关。已验收隔离测试中的早期输出、滚动裁剪、清屏、备用屏切换与原会话保留。

<a id="group-a"></a>

## A 窗口、标题栏、标签栏

| 编号 | 功能与入口 | WebView 依据 | 原生落点 | 状态 | 对齐内容与验收 |
| --- | --- | --- | --- | --- | --- |
| A01 | 窗口与标题栏 | [AppHeader](../../frontend/src/components/AppHeader.vue)、[WindowControls](../../frontend/src/components/WindowControls.vue) | [header](../../nativeui/components/header/) | 部分 | 系统标题栏、自绘窗口按钮、双击最大化、拖动空白区、关闭确认、窄窗口；核对原生控件留白和命中范围 |
| A02 | 主菜单 | [AppHeader](../../frontend/src/components/AppHeader.vue)、[Menu](../../frontend/src/components/Menu.vue)、[MenuItem](../../frontend/src/components/MenuItem.vue)、[MenuDivider](../../frontend/src/components/MenuDivider.vue)、[MenuSubmenu](../../frontend/src/components/MenuSubmenu.vue) | [header](../../nativeui/components/header/) | 部分 | 主题与配色、终端主题、语言、连接与网络工具、AI、导入导出、设置、更新；逐项打开并核对勾选和禁用 |
| A03 | 标题栏状态 | [AppHeader](../../frontend/src/components/AppHeader.vue) | [header](../../nativeui/components/header/) | 部分 | 面板按钮左右分布、当前激活态、MCP 会话列表、刷新和断开；服务未启动时检查反馈 |
| A04 | 标签外观 | [TabsList](../../frontend/src/components/TabsList.vue)、[TabBar](../../frontend/src/components/TabBar.vue)、[TabItem](../../frontend/src/components/TabItem.vue) | [header](../../nativeui/components/header/) | 部分 | 活动与悬停底色、字号、图标、状态点、色签、录制和占用态、数字提示、关闭键方向 |
| A05 | 标签操作 | [TabsList](../../frontend/src/components/TabsList.vue)、[TabBar](../../frontend/src/components/TabBar.vue)、[TabItem](../../frontend/src/components/TabItem.vue) | [header](../../nativeui/components/header/) | 部分 | 加号和快捷键的新建行为、单击切换、中键关闭、双击改名、锁定、关闭后聚焦及最后一页 |
| A06 | 标签溢出 | [TabsList](../../frontend/src/components/TabsList.vue)、[TabBar](../../frontend/src/components/TabBar.vue) | [header](../../nativeui/components/header/) | 部分 | 超长标题、省略、滚轮横移、溢出列表、激活后滚入视野、关闭后定位 |
| A07 | 标签拖放 | [TabsList](../../frontend/src/components/TabsList.vue)、[TabItem](../../frontend/src/components/TabItem.vue) | [header](../../nativeui/components/header/) | 部分 | 拖动排序、前后插入指示、取消、跨标签投递连接、悬停工作区切换、空白区接收 |
| A08 | 标签生命周期 | [TabBar](../../frontend/src/components/TabBar.vue)、[WorkspaceContent](../../frontend/src/components/WorkspaceContent.vue) | [app](../../nativeui/app/) | 部分 | 关闭传输及连接确认、关闭其他或右侧、会话释放、重启恢复、深链和多窗口行为 |

<a id="group-b"></a>

## B 停靠区与每个侧栏

| 编号 | 功能与入口 | WebView 依据 | 原生落点 | 状态 | 对齐内容与验收 |
| --- | --- | --- | --- | --- | --- |
| B01 | 三处停靠区 | [Sidebar](../../frontend/src/components/Sidebar.vue)、[DockHost](../../frontend/src/components/DockHost.vue)、[PanelStripMenu](../../frontend/src/components/PanelStripMenu.vue)、[SplitterCrossings](../../frontend/src/components/SplitterCrossings.vue) | [sidebar](../../nativeui/components/sidebar/) | 部分 | 左、右、底移动及显隐、拖动排序、隐藏后找回、宽高记忆、窄屏折叠、交叉拖动 |
| B02 | 面板标签与工具条 | [Sidebar](../../frontend/src/components/Sidebar.vue)、[PanelStripMenu](../../frontend/src/components/PanelStripMenu.vue) | [sidebar](../../nativeui/components/sidebar/) | 部分 | 展开或紧凑、列表或按钮、悬浮操作开关、溢出更多、当前视图的高亮和收起 |
| B03 | 连接 connections | [SidebarPanels](../../frontend/src/components/SidebarPanels.vue)、[GroupTreeItem](../../frontend/src/components/GroupTreeItem.vue)、[TypeFilterMenu](../../frontend/src/components/TypeFilterMenu.vue)、[ConnHoverTip](../../frontend/src/components/ConnHoverTip.vue)、[RenameInput](../../frontend/src/components/RenameInput.vue) | [sidebar](../../nativeui/components/sidebar/) | 部分 | 搜索、协议过滤、树形嵌套、收藏和未分组、展开、排序、悬浮详情、拖移、范围多选和批量操作 |
| B04 | 文件 files | [FileSidebar](../../frontend/src/components/FileSidebar.vue)、[FileList](../../frontend/src/components/FileList.vue)、[PathBreadcrumb](../../frontend/src/components/PathBreadcrumb.vue) | [files](../../nativeui/components/files/) | 部分 | SSH 关联、SFTP 或 SCP、目录跟随、重连、书签、拖入上传、在独立标签打开、关闭后释放 |
| B05 | 快捷命令 quickCommands | [QuickCommandsPanel](../../frontend/src/components/QuickCommandsPanel.vue) | [sidebar](../../nativeui/components/sidebar/) | 部分 | 过滤、分组、搜索、展开、添加、编辑、运行、粘贴、复制、移动、删除时处理组内命令 |
| B06 | 宏 macros | [MacrosPanel](../../frontend/src/components/MacrosPanel.vue)、[MacroEditDialog](../../frontend/src/components/MacroEditDialog.vue) | [sidebar](../../nativeui/components/sidebar/) | 部分 | 录制、终止、步数、搜索、运行与停止、复制、编辑和删除，切换活动会话验证目标 |
| B07 | 历史 history | [HistoryPanel](../../frontend/src/components/HistoryPanel.vue) | [sidebar](../../nativeui/components/sidebar/) | 部分 | 搜索与空状态、运行、粘贴、复制、保存为快捷命令、单条删除、清空确认 |
| B08 | 隧道 tunnels | [TunnelsPanel](../../frontend/src/components/TunnelsPanel.vue)、[TunnelEditDialog](../../frontend/src/components/TunnelEditDialog.vue) | [sidebar](../../nativeui/components/sidebar/) | 部分 | 搜索、添加、启停、错误提示、运行中编辑限制、删除及服务状态回写 |
| B09 | 监控 monitor | [MonitorOverviewSidebar](../../frontend/src/components/MonitorOverviewSidebar.vue) | [monitor](../../nativeui/components/monitor/) | 部分 | SSH 可用性、焦点跟随、断线重试、CPU、内存、网络和磁盘展开、配置分区、打开完整页 |
| B10 | 命令发送 commandSend | [CommandSendPanel](../../frontend/src/components/CommandSendPanel.vue) | [sidebar](../../nativeui/components/sidebar/) | 部分 | 当前终端、当前工作区、全部会话、追加回车、草稿、无目标反馈、去重和发送数量 |
| B11 | 笔记 notes | [NotesPanel](../../frontend/src/components/NotesPanel.vue) | [sidebar](../../nativeui/components/sidebar/) | 部分 | 分类、过滤、新建、重命名、自动保存、编辑与预览、分栏、删除确认、独立标签 |
| B12 | AI ai | [AISidebar](../../frontend/src/components/AISidebar.vue)、[AIMessage](../../frontend/src/components/AIMessage.vue) | [ai](../../nativeui/components/ai/) | 部分 | 模型、会话新建与历史、流式回答、停止和重试、搜索、推理折叠、引用终端、附件、技能、审批 |
| B13 | tmux tmux | [TmuxSessionSidebar](../../frontend/src/components/TmuxSessionSidebar.vue) | [sidebar](../../nativeui/components/sidebar/) | 缺口 | 仅对可用终端显示，刷新、会话列表、创建、附加、改名、结束、快捷操作和异常重试 |

<a id="group-c"></a>

## C 开始页、终端与工作区

| 编号 | 功能与入口 | WebView 依据 | 原生落点 | 状态 | 对齐内容与验收 |
| --- | --- | --- | --- | --- | --- |
| C01 | 开始页 | [StartTabContent](../../frontend/src/components/StartTabContent.vue) | [start](../../nativeui/components/start/) | 部分 | Logo、搜索、快捷连接、类型过滤、新建连接与工作区、默认本地 Shell、卡片列数、空状态 |
| C02 | 开始页分区 | [StartTabContent](../../frontend/src/components/StartTabContent.vue)、[GroupTreeItem](../../frontend/src/components/GroupTreeItem.vue) | [start](../../nativeui/components/start/) | 部分 | 收藏、最近、分组、全部、折叠、排序和显隐、进组与返回、键盘导航、保存布局 |
| C03 | 终端会话 | [TerminalTabContent](../../frontend/src/components/TerminalTabContent.vue)、[BaseTerminal](../../frontend/src/components/BaseTerminal.vue) | [terminal](../../nativeui/components/terminal/) | 部分 | 本地、WSL、SSH、Telnet、TCP、串口、WinRM、Mosh 的启动、输入、输出、状态、重连与关闭 |
| C04 | 终端文本 | [BaseTerminal](../../frontend/src/components/BaseTerminal.vue)、[TerminalGutter](../../frontend/src/components/TerminalGutter.vue) | [terminal](../../nativeui/components/terminal/) | 部分 | 中英文和宽字符、IME、选区、复制粘贴、行号、时间戳、换行、历史、全屏程序和 DPI |
| C05 | 终端搜索与建议 | [BaseTerminal](../../frontend/src/components/BaseTerminal.vue)、[TerminalSuggestion](../../frontend/src/components/TerminalSuggestion.vue) | [terminal](../../nativeui/components/terminal/) | 部分 | 大小写、正则、全词、上下条、键盘关闭、建议显示和接受，清除后不残留 |
| C06 | 终端传输 | [BaseTerminal](../../frontend/src/components/BaseTerminal.vue)、[ZmodemTransfer](../../frontend/src/components/ZmodemTransfer.vue)、[TransferPanel](../../frontend/src/components/TransferPanel.vue) | [terminal](../../nativeui/components/terminal/) | 缺口 | 文件拖放、上传图片并粘贴路径、rz/sz、进度、取消和失败提示 |
| C07 | 日志、录制与回放 | [RecordList](../../frontend/src/components/RecordList.vue)、[TerminalPlayer](../../frontend/src/components/TerminalPlayer.vue)、[TerminalScreenPreview](../../frontend/src/components/TerminalScreenPreview.vue) | [terminal](../../nativeui/components/terminal/) | 部分 | 启动、停止、路径、记录列表、预览、播放、暂停和进度定位，回放与实时缓冲分开验收 |
| C08 | 工作区内容 | [WorkspaceContent](../../frontend/src/components/WorkspaceContent.vue)、[Panel](../../frontend/src/components/Panel.vue)、[PanelGrid](../../frontend/src/components/PanelGrid.vue)、[RenderNode](../../frontend/src/components/RenderNode.vue) | [app](../../nativeui/app/) | 部分 | 横向和纵向分屏、嵌套、输入焦点、广播、拖入连接、拆出与关闭、空工作区 |
| C09 | 工作区布局 | [PanelSplitter](../../frontend/src/components/PanelSplitter.vue)、[SplitterCrossings](../../frontend/src/components/SplitterCrossings.vue)、[WorkspaceSaveDialog](../../frontend/src/components/WorkspaceSaveDialog.vue) | [app](../../nativeui/app/) | 部分 | 分隔条与交叉点、最小尺寸、保存和重新打开、解散后保留会话 |
| C10 | 独立笔记 | [NoteTabContent](../../frontend/src/components/NoteTabContent.vue)、[NotesPanel](../../frontend/src/components/NotesPanel.vue) | [sidebar](../../nativeui/components/sidebar/) | 缺口 | 从侧栏打开、编辑预览、滚动同步、重命名、标签关闭后重开和数据持久化 |

<a id="group-d"></a>

## D 文件与文件传输

| 编号 | 功能与入口 | WebView 依据 | 原生落点 | 状态 | 对齐内容与验收 |
| --- | --- | --- | --- | --- | --- |
| D01 | 双栏文件页 | [FileTabContent](../../frontend/src/components/FileTabContent.vue)、[FileList](../../frontend/src/components/FileList.vue) | [files](../../nativeui/components/files/) | 部分 | SFTP、SCP、FTP、SMB、S3、WebDAV、本地文件的双栏切换、本地与远端初始路径及独立历史 |
| D02 | 文件导航 | [PathBreadcrumb](../../frontend/src/components/PathBreadcrumb.vue)、[FileList](../../frontend/src/components/FileList.vue) | [files](../../nativeui/components/files/) | 部分 | 前进、后退、上级、面包屑、路径编辑、刷新、隐藏文件、排序、列显隐、过滤、统计、多选 |
| D03 | 文件操作 | [FileList](../../frontend/src/components/FileList.vue)、[FileGenericDialog](../../frontend/src/components/FileGenericDialog.vue) | [files](../../nativeui/components/files/) | 部分 | 新建文件、目录、链接、复制、剪切、粘贴、删除、改名、权限、系统打开、定位、外部编辑 |
| D04 | 传输队列 | [TransferPanel](../../frontend/src/components/TransferPanel.vue)、[FileConflictDialog](../../frontend/src/components/FileConflictDialog.vue)、[FileShareLinkDialog](../../frontend/src/components/FileShareLinkDialog.vue) | [files](../../nativeui/components/files/) | 部分 | 双向拖放、上传、下载到指定位置、冲突处理、队列进度、取消重试、分享和关闭确认 |
| D05 | 文件编辑 | [FileEditorDialog](../../frontend/src/components/FileEditorDialog.vue)、[SyntaxEditor](../../frontend/src/components/SyntaxEditor.vue)、[SyntaxEditorCore](../../frontend/src/components/SyntaxEditorCore.vue) | [files](../../nativeui/components/files/) | 部分 | 加载、编码、语法、查找、保存和另存、脏状态与关闭确认 |

<a id="group-e"></a>

## E 数据库与搜索服务

| 编号 | 功能与入口 | WebView 依据 | 原生落点 | 状态 | 对齐内容与验收 |
| --- | --- | --- | --- | --- | --- |
| E01 | SQL 数据源 | [DBTabContent](../../frontend/src/components/DBTabContent.vue)、[DBTreePanel](../../frontend/src/components/DBTreePanel.vue) | [database](../../nativeui/components/database/) | 部分 | 库、模式、表与视图的分层树、查询过滤、刷新、多个文档和错误恢复，分驱动核对 |
| E02 | SQL 对象 | [DBObjectList](../../frontend/src/components/DBObjectList.vue)、[DBTableStructure](../../frontend/src/components/DBTableStructure.vue) | [database](../../nativeui/components/database/) | 部分 | 表清单、字段、索引、结构、复制、建库建表、导入脚本、导出和危险操作确认 |
| E03 | SQL 编辑器 | [DBQueryEditor](../../frontend/src/components/DBQueryEditor.vue)、[SyntaxEditor](../../frontend/src/components/SyntaxEditor.vue) | [database](../../nativeui/components/database/) | 部分 | 新查询、选中执行、多语句、停止、历史、快捷键、错误定位、内容保存 |
| E04 | SQL 结果 | [DBResultGrid](../../frontend/src/components/DBResultGrid.vue)、[DBCellEditorDialog](../../frontend/src/components/DBCellEditorDialog.vue)、[SimplePagination](../../frontend/src/components/SimplePagination.vue) | [database](../../nativeui/components/database/) | 部分 | 分页、选择和复制、排序、单元格编辑、NULL、插入复制删除行、提交及丢弃 |
| E05 | Redis 和 Valkey | [RedisTabContent](../../frontend/src/components/RedisTabContent.vue) | [database](../../nativeui/components/database/) | 部分 | 库切换、键树、扫描查询、类型编辑、过期时间、命令执行和删除，核对单机与哨兵 |
| E06 | MongoDB | [MongoDBTabContent](../../frontend/src/components/MongoDBTabContent.vue)、[MongoDBCollectionView](../../frontend/src/components/MongoDBCollectionView.vue) | [database](../../nativeui/components/database/) | 部分 | 库、集合、索引、文档筛选、分页、JSON 编辑、增删、多个标签 |
| E07 | Elasticsearch 和 OpenSearch | [ElasticsearchTabContent](../../frontend/src/components/ElasticsearchTabContent.vue)、[ElasticsearchIndexView](../../frontend/src/components/ElasticsearchIndexView.vue) | [database](../../nativeui/components/database/) | 部分 | 集群、索引、映射、文档、查询、分页、标签、修改与删除确认 |

<a id="group-f"></a>

## F 容器、Kubernetes、监控

| 编号 | 功能与入口 | WebView 依据 | 原生落点 | 状态 | 对齐内容与验收 |
| --- | --- | --- | --- | --- | --- |
| F01 | 容器导航和概览 | [ContainerTabContent](../../frontend/src/components/ContainerTabContent.vue)、[ContainerTree](../../frontend/src/components/ContainerTree.vue)、[OverviewView](../../frontend/src/components/OverviewView.vue) | [containers](../../nativeui/components/containers/) | 部分 | 引擎和连接、导航树收起、概览资源、状态刷新、失败重试 |
| F02 | 容器管理 | [ContainersView](../../frontend/src/components/ContainersView.vue)、[ContainerDetailDrawer](../../frontend/src/components/ContainerDetailDrawer.vue) | [containers](../../nativeui/components/containers/) | 部分 | 列表、过滤、启停重启、日志、检查、终端、文件管理、提交、删除确认 |
| F03 | 镜像管理 | [ImagesView](../../frontend/src/components/ImagesView.vue)、[ImageDetailDrawer](../../frontend/src/components/ImageDetailDrawer.vue)、[MirrorsView](../../frontend/src/components/MirrorsView.vue) | [containers](../../nativeui/components/containers/) | 部分 | 镜像详情、拉取推送、标签、归档、传输、仓库登录和镜像源 |
| F04 | K8s 资源导航 | [K8sTabContent](../../frontend/src/components/K8sTabContent.vue)、[K8sTree](../../frontend/src/components/K8sTree.vue)、[K8sBreadcrumb](../../frontend/src/components/K8sBreadcrumb.vue)、[K8sOverview](../../frontend/src/components/K8sOverview.vue) | [containers](../../nativeui/components/containers/) | 部分 | 集群、命名空间、资源分类、概览、面包屑、加载和刷新 |
| F05 | K8s 列表与详情 | [K8sResourceList](../../frontend/src/components/K8sResourceList.vue)、[K8sDetailDrawer](../../frontend/src/components/K8sDetailDrawer.vue)、[K8sCreateDialog](../../frontend/src/components/K8sCreateDialog.vue) | [containers](../../nativeui/components/containers/) | 部分 | 资源表、搜索、详情、YAML、日志、事件、执行、创建和删除 |
| F06 | 完整监控 | [MonitorTabContent](../../frontend/src/components/MonitorTabContent.vue) | [monitor](../../nativeui/components/monitor/) | 部分 | 性能、进程、端口、磁盘、网卡、服务、系统、设备、健康；暂停、刷新、搜索、图表和明细 |

<a id="group-g"></a>

## G 远程桌面与网页

| 编号 | 功能与入口 | WebView 依据 | 原生落点 | 状态 | 对齐内容与验收 |
| --- | --- | --- | --- | --- | --- |
| G01 | RDP | [RDPTabContent](../../frontend/src/components/RDPTabContent.vue)、[RemoteDesktopToolbar](../../frontend/src/components/RemoteDesktopToolbar.vue) | [desktop](../../nativeui/components/desktop/) | 混合 | 连接和重试、分辨率、画质、键盘、重定向、全屏、多显示器和剪贴板 |
| G02 | VNC | [VNCTabContent](../../frontend/src/components/VNCTabContent.vue)、[RemoteDesktopToolbar](../../frontend/src/components/RemoteDesktopToolbar.vue) | [desktop](../../nativeui/components/desktop/) | 混合 | 认证、断线重连、画面缩放、键鼠、剪贴板和全屏 |
| G03 | SPICE | [SPICETabContent](../../frontend/src/components/SPICETabContent.vue)、[RemoteDesktopToolbar](../../frontend/src/components/RemoteDesktopToolbar.vue) | [desktop](../../nativeui/components/desktop/) | 混合 | 会话、键鼠、分辨率、剪贴板、全屏和异常恢复 |
| G04 | X11 Desktop | [X11DesktopTabContent](../../frontend/src/components/X11DesktopTabContent.vue) | [desktop](../../nativeui/components/desktop/) | 部分 | 本地 X 支持、会话状态、自定义启动、断开、重试和错误信息 |
| G05 | 远程控制条 | [RemoteDesktopKeysMenu](../../frontend/src/components/RemoteDesktopKeysMenu.vue)、[RemoteDesktopZoomSelect](../../frontend/src/components/RemoteDesktopZoomSelect.vue)、[RemoteDisplaySelect](../../frontend/src/components/RemoteDisplaySelect.vue)、[DesktopRegionEditor](../../frontend/src/components/DesktopRegionEditor.vue) | [desktop](../../nativeui/components/desktop/) | 待核 | 组合键、缩放比例、显示器切换、区域配置、离开全屏后焦点恢复 |
| G06 | 网页标签 | [BrowserTabContent](../../frontend/src/components/BrowserTabContent.vue) | [browser](../../nativeui/components/browser/) | 混合 | 地址栏、后退与前进、历史选择、刷新、外部打开、代理隧道、关闭后释放 |

<a id="group-h"></a>

## H 工具箱与网络工具

| 编号 | 功能与入口 | WebView 依据 | 原生落点 | 状态 | 对齐内容与验收 |
| --- | --- | --- | --- | --- | --- |
| H01 | 工具容器 | [ToolsTabContent](../../frontend/src/components/ToolsTabContent.vue) | [tools](../../nativeui/components/tools/) | 部分 | 导航折叠、切换后保留输入、输出、错误、复制与清空 |
| H02 | JSON | [JsonTool](../../frontend/src/components/tools/JsonTool.vue)、[JsonTreeNode](../../frontend/src/components/tools/JsonTreeNode.vue) | [tools](../../nativeui/components/tools/) | 部分 | 格式化、压缩、树与文本联动、展开收起、路径和选区菜单 |
| H03 | 编码与哈希 | [EncodeTool](../../frontend/src/components/tools/EncodeTool.vue)、[FileEncodePanel](../../frontend/src/components/tools/FileEncodePanel.vue)、[HashTool](../../frontend/src/components/tools/HashTool.vue)、[FileHashPanel](../../frontend/src/components/tools/FileHashPanel.vue) | [tools](../../nativeui/components/tools/) | 部分 | 文本和文件模式、编码解码、摘要算法、进度和大文件取消 |
| H04 | URL 与 JWT | [UrlTool](../../frontend/src/components/tools/UrlTool.vue)、[JwtTool](../../frontend/src/components/tools/JwtTool.vue) | [tools](../../nativeui/components/tools/) | 部分 | 编码与解析、字段和失效状态、错误反馈、复制 |
| H05 | 时间与计划 | [TimestampTool](../../frontend/src/components/tools/TimestampTool.vue)、[CronTool](../../frontend/src/components/tools/CronTool.vue)、[DateTimePicker](../../frontend/src/components/DateTimePicker.vue) | [tools](../../nativeui/components/tools/) | 部分 | 时区、单位转换、日期选择、表达式校验和后续执行时间 |
| H06 | 正则、IP、UUID | [RegexTool](../../frontend/src/components/tools/RegexTool.vue)、[IPCalcTool](../../frontend/src/components/tools/IPCalcTool.vue)、[UuidTool](../../frontend/src/components/tools/UuidTool.vue) | [tools](../../nativeui/components/tools/) | 部分 | 正则匹配、标志位、CIDR、地址范围、批量生成和复制 |
| H07 | 网络扫描 | [NetworkScanTabContent](../../frontend/src/components/netscan/NetworkScanTabContent.vue) | [tools](../../nativeui/components/tools/) | 缺口 | 完整标签、目标、端口配置、开始、停止、进度、结果和右键操作；当前简化弹窗 |
| H08 | 本地服务 | [LocalServices](../../frontend/src/components/localsrv/LocalServices.vue) | [tools](../../nativeui/components/tools/) | 缺口 | 完整列表、过滤、状态、刷新、受支持平台上的控制操作 |
| H09 | 抓包 | [PacketCaptureTabContent](../../frontend/src/components/packetcap/PacketCaptureTabContent.vue)、[FieldTree](../../frontend/src/components/packetcap/FieldTree.vue) | [tools](../../nativeui/components/tools/) | 缺口 | 接口选择、过滤、采集状态、包列表、字段树、文件导入导出和权限提示 |
| H10 | 防火墙 | [FirewallTabContent](../../frontend/src/components/firewall/FirewallTabContent.vue) | [tools](../../nativeui/components/tools/) | 缺口 | 平台检测、权限、规则列表、搜索、增改、启停和删除确认 |

<a id="group-i"></a>

## I 连接表单和分组

| 编号 | 功能与入口 | WebView 依据 | 原生落点 | 状态 | 对齐内容与验收 |
| --- | --- | --- | --- | --- | --- |
| I01 | 新建与编辑 | [ConnectionForm](../../frontend/src/components/ConnectionForm.vue)、[IconPickerDialog](../../frontend/src/components/IconPickerDialog.vue) | [connection](../../nativeui/components/connection/) | 部分 | 最近使用、分组与类型卡片、协议切换默认值、名称和图标颜色、收藏、复制、检测与保存，取消后不修改源数据 |
| I02 | SSH 与 Mosh | [ConnectionForm](../../frontend/src/components/ConnectionForm.vue)、[SSHAlgorithmsDialog](../../frontend/src/components/SSHAlgorithmsDialog.vue) | [connection](../../nativeui/components/connection/) | 部分 | 地址端口、身份与认证、密钥、代理跳板、算法偏好、保活、终端启动项，切换认证保留相关字段 |
| I03 | Telnet、TCP、WinRM | [ConnectionForm](../../frontend/src/components/ConnectionForm.vue) | [connection](../../nativeui/components/connection/) | 部分 | 按协议核对认证、端口、编码、代理、加密选项及测试连接结果 |
| I04 | 本地、WSL、串口 | [ConnectionForm](../../frontend/src/components/ConnectionForm.vue) | [connection](../../nativeui/components/connection/) | 部分 | Shell 和启动目录、环境变量、发行版、设备枚举、波特率与校验，按操作系统显示 |
| I05 | SFTP、SCP、FTP | [ConnectionForm](../../frontend/src/components/ConnectionForm.vue) | [connection](../../nativeui/components/connection/) | 部分 | 复用 SSH、初始目录、认证方式、FTP 安全和传输选项 |
| I06 | SMB、WebDAV、S3、本地文件 | [ConnectionForm](../../frontend/src/components/ConnectionForm.vue) | [connection](../../nativeui/components/connection/) | 部分 | 网络共享、地址、存储桶和区域、密钥、根路径与目录选择 |
| I07 | 远程桌面 | [ConnectionForm](../../frontend/src/components/ConnectionForm.vue)、[DesktopRegionEditor](../../frontend/src/components/DesktopRegionEditor.vue) | [connection](../../nativeui/components/connection/) | 部分 | RDP、VNC、SPICE、X11 的显示、区域、认证、转发和性能相关字段逐个往返 |
| I08 | SQL 家族 | [ConnectionForm](../../frontend/src/components/ConnectionForm.vue) | [connection](../../nativeui/components/connection/) | 部分 | 按 connectionTypes 注册表逐个核对驱动、默认端口、实例或库、SQLite 文件、连接串、TLS、SSH 和 JDBC |
| I09 | 键值、文档、搜索 | [ConnectionForm](../../frontend/src/components/ConnectionForm.vue) | [connection](../../nativeui/components/connection/) | 部分 | Redis、Valkey、MongoDB、Elasticsearch、OpenSearch 的节点、认证、连接串、TLS 和连接检查 |
| I10 | 容器与集群 | [ConnectionForm](../../frontend/src/components/ConnectionForm.vue) | [connection](../../nativeui/components/connection/) | 部分 | 各运行时、端点与远程连接、kubeconfig、上下文和命名空间 |
| I11 | 网页、监控、工作区 | [ConnectionForm](../../frontend/src/components/ConnectionForm.vue) | [connection](../../nativeui/components/connection/) | 部分 | 地址、隧道、关联主机、布局和会话引用，验证可用动作随类型更新 |
| I12 | 分组维护 | [GroupDialog](../../frontend/src/components/GroupDialog.vue)、[DeleteGroupDialog](../../frontend/src/components/DeleteGroupDialog.vue) | [connection](../../nativeui/components/connection/) | 部分 | 父级、排序、重命名、移动、删除策略和引用更新，阻止移入自身后代 |

<a id="group-j"></a>

## J 设置页的 15 个分区

| 编号 | 功能与入口 | WebView 依据 | 原生落点 | 状态 | 对齐内容与验收 |
| --- | --- | --- | --- | --- | --- |
| J01 | 设置导航 | [SettingsTabContent](../../frontend/src/components/SettingsTabContent.vue)、[SettingsTab](../../frontend/src/components/SettingsTab.vue)、[SettingsSection](../../frontend/src/components/SettingsSection.vue)、[SettingGroup](../../frontend/src/components/SettingGroup.vue)、[SettingCard](../../frontend/src/components/SettingCard.vue) | [settings](../../nativeui/components/settings/) | 部分 | 分区标题、卡片、搜索定位、滚动与焦点、修改后生效及持久化、平台条件 |
| J02 | 基础 basic | [SettingsTab](../../frontend/src/components/SettingsTab.vue)、[CustomThemeEditor](../../frontend/src/components/CustomThemeEditor.vue) | [settings](../../nativeui/components/settings/) | 部分 | 主题、语言、启动、标题栏与标签、侧栏、连接、文件与传输偏好、自定义配色 |
| J03 | 终端 terminal | [SettingsTab](../../frontend/src/components/SettingsTab.vue)、[HighlightColorsDialog](../../frontend/src/components/HighlightColorsDialog.vue) | [settings](../../nativeui/components/settings/) | 部分 | 字体与回退、光标、复制粘贴、滚动缓冲、配色高亮、日志、录制和行为设置 |
| J04 | 快捷键 keyboard | [SettingsTab](../../frontend/src/components/SettingsTab.vue) | [settings](../../nativeui/components/settings/) | 部分 | 按类别筛选、按键录入、冲突检测、取消、单项和全部恢复、运行时生效 |
| J05 | AI ai | [SettingsTab](../../frontend/src/components/SettingsTab.vue) | [settings](../../nativeui/components/settings/) | 部分 | 服务商、模型、地址、凭据、测试、默认模型、上下文和工具授权 |
| J06 | 技能 skills | [SkillsManager](../../frontend/src/components/SkillsManager.vue)、[SkillCreateDialog](../../frontend/src/components/SkillCreateDialog.vue) | [settings](../../nativeui/components/settings/) | 部分 | 来源、仓库、列表、创建和管理，校验失败留在原页 |
| J07 | 命令 commands | [CommandsManager](../../frontend/src/components/CommandsManager.vue)、[CommandCreateDialog](../../frontend/src/components/CommandCreateDialog.vue) | [settings](../../nativeui/components/settings/) | 部分 | 斜线命令、来源、名称与正文、增删改、刷新后更新 AI 候选 |
| J08 | MCP 客户端 mcp-client | [SettingsTab](../../frontend/src/components/SettingsTab.vue) | [settings](../../nativeui/components/settings/) | 部分 | 服务配置、启动参数和环境、状态、启停、工具列表和错误 |
| J09 | MCP 服务端 mcp | [SettingsTab](../../frontend/src/components/SettingsTab.vue)、[MCPSetupDialog](../../frontend/src/components/MCPSetupDialog.vue) | [settings](../../nativeui/components/settings/) | 部分 | 开关、权限、配置指引、会话与客户端接入，按功能开关隐藏 |
| J10 | 身份 identities | [SettingsTab](../../frontend/src/components/SettingsTab.vue)、[IdentityEditDialog](../../frontend/src/components/IdentityEditDialog.vue) | [settings](../../nativeui/components/settings/) | 部分 | 身份列表、搜索、增删改、认证材料、连接引用和删除确认 |
| J11 | 代理 proxies | [SettingsTab](../../frontend/src/components/SettingsTab.vue)、[ProxyEditDialog](../../frontend/src/components/ProxyEditDialog.vue) | [settings](../../nativeui/components/settings/) | 部分 | 协议、地址、凭据、编辑和可用性反馈，核对关联项 |
| J12 | 隧道 tunnels | [SettingsTab](../../frontend/src/components/SettingsTab.vue) | [settings](../../nativeui/components/settings/) | 部分 | 端口转发方向、绑定、目标主机、依赖连接、启停与状态 |
| J13 | JDBC 插件 jdbc-plugins | [SettingsTab](../../frontend/src/components/SettingsTab.vue)、[JdbcPluginEditDialog](../../frontend/src/components/JdbcPluginEditDialog.vue) | [settings](../../nativeui/components/settings/) | 部分 | 驱动、文件、类名、配置验证、引用与维护 |
| J14 | 本地数据 local-data | [SettingsTab](../../frontend/src/components/SettingsTab.vue) | [settings](../../nativeui/components/settings/) | 部分 | 数据目录、加密方式、主密码、迁移进度和重启提醒 |
| J15 | 同步 sync | [SettingsTab](../../frontend/src/components/SettingsTab.vue)、[SyncConflictDialog](../../frontend/src/components/SyncConflictDialog.vue) | [settings](../../nativeui/components/settings/) | 部分 | 服务端、测试、同步范围、冲突选择、进度、失败重试 |
| J16 | 关于 about | [SettingsTab](../../frontend/src/components/SettingsTab.vue) | [settings](../../nativeui/components/settings/) | 部分 | 版本、链接、更新渠道、检查更新、下载和安装提示 |

<a id="group-k"></a>

## K 对话框、抽屉及临时提示

| 编号 | 功能与入口 | WebView 依据 | 原生落点 | 状态 | 对齐内容与验收 |
| --- | --- | --- | --- | --- | --- |
| K01 | 提示和进度 | [SimpleAlert](../../frontend/src/components/SimpleAlert.vue)、[SimpleProgress](../../frontend/src/components/SimpleProgress.vue) | [app](../../nativeui/app/) | 部分 | 信息、错误、确认、输入、取消、进度和不可中断状态，核对遮罩、回车、Esc、焦点恢复 |
| K02 | 解锁和认证 | [CredentialUnlockDialog](../../frontend/src/components/CredentialUnlockDialog.vue)、[CredentialPrompt](../../frontend/src/components/CredentialPrompt.vue)、[PasswordPromptOffer](../../frontend/src/components/PasswordPromptOffer.vue) | [app](../../nativeui/app/) | 部分 | 启动解锁、临时凭据、保存提示、密码可见性、失败重试、取消连接 |
| K03 | 主机密钥变动 | [HostKeyChangedDialog](../../frontend/src/components/HostKeyChangedDialog.vue)、[HostKeyChangedDialogContent](../../frontend/src/components/HostKeyChangedDialogContent.vue) | [app](../../nativeui/app/) | 待核 | 显示主机和新旧指纹，明确拒绝、确认与关闭路径，拒绝后保持原记录 |
| K04 | 动态口令 | [TotpCodeDialog](../../frontend/src/components/TotpCodeDialog.vue)、[TotpCodePanel](../../frontend/src/components/TotpCodePanel.vue) | [connection](../../nativeui/components/connection/) | 待核 | 显示、倒计时、刷新、复制与到期处理 |
| K05 | 图标和算法 | [IconPickerDialog](../../frontend/src/components/IconPickerDialog.vue)、[SSHAlgorithmsDialog](../../frontend/src/components/SSHAlgorithmsDialog.vue) | [connection](../../nativeui/components/connection/) | 待核 | 品牌和颜色选择，算法分区、启禁用、排序、重置及取消 |
| K06 | 批量执行 | [BatchExecuteDialog](../../frontend/src/components/BatchExecuteDialog.vue) | [sidebar](../../nativeui/components/sidebar/) | 待核 | 目标选择、命令、按主机查看输出、停止、错误、复制和退出 |
| K07 | 终端粘贴 | [MultilinePasteDialog](../../frontend/src/components/MultilinePasteDialog.vue) | [terminal](../../nativeui/components/terminal/) | 待核 | 多行粘贴预览、编辑、确认和取消，按用户偏好触发 |
| K08 | 文件权限 | [FileChmodDialog](../../frontend/src/components/FileChmodDialog.vue) | [files](../../nativeui/components/files/) | 待核 | 权限位与数字联动、多选、目录递归、确认和失败反馈 |
| K09 | 容器创建与提交 | [ContainerCreateDialog](../../frontend/src/components/ContainerCreateDialog.vue)、[ContainerCommitDialog](../../frontend/src/components/ContainerCommitDialog.vue) | [containers](../../nativeui/components/containers/) | 待核 | 镜像、参数、映射和提交信息，验证、执行状态及取消 |
| K10 | 镜像操作 | [ImageArchiveDialog](../../frontend/src/components/ImageArchiveDialog.vue)、[ImageTransferDialog](../../frontend/src/components/ImageTransferDialog.vue)、[RegistryLoginDialog](../../frontend/src/components/RegistryLoginDialog.vue) | [containers](../../nativeui/components/containers/) | 待核 | 归档、传输和仓库登录，进度、失败重试和凭据处理 |
| K11 | 快捷命令与分组 | [QuickCommandEditDialog](../../frontend/src/components/QuickCommandEditDialog.vue)、[GroupDialog](../../frontend/src/components/GroupDialog.vue)、[DeleteGroupDialog](../../frontend/src/components/DeleteGroupDialog.vue) | [sidebar](../../nativeui/components/sidebar/) | 部分 | 新建、编辑、分组选择、删除影响范围、校验和焦点 |
| K12 | 身份、代理、插件 | [IdentityEditDialog](../../frontend/src/components/IdentityEditDialog.vue)、[ProxyEditDialog](../../frontend/src/components/ProxyEditDialog.vue)、[JdbcPluginEditDialog](../../frontend/src/components/JdbcPluginEditDialog.vue) | [settings](../../nativeui/components/settings/) | 部分 | 编辑回显、选择文件、隐藏敏感字段、测试、取消及删除确认 |
| K13 | 主题与高亮 | [CustomThemeEditor](../../frontend/src/components/CustomThemeEditor.vue)、[HighlightColorsDialog](../../frontend/src/components/HighlightColorsDialog.vue) | [settings](../../nativeui/components/settings/) | 待核 | 预览、颜色选择、恢复默认、应用与取消回滚 |
| K14 | 本地存储 | [DataDirDialog](../../frontend/src/components/DataDirDialog.vue)、[EncryptionModeDialog](../../frontend/src/components/EncryptionModeDialog.vue)、[ChangePasswordDialog](../../frontend/src/components/ChangePasswordDialog.vue) | [settings](../../nativeui/components/settings/) | 部分 | 目录选择、迁移、加密方式、旧密码和两次新密码校验，检查取消与重启 |
| K15 | 配置迁移 | [ImportDialog](../../frontend/src/components/ImportDialog.vue)、[ExportDialog](../../frontend/src/components/ExportDialog.vue)、[SyncConflictDialog](../../frontend/src/components/SyncConflictDialog.vue) | [settings](../../nativeui/components/settings/) | 部分 | 导入源、导出范围和加密、冲突解决、失败恢复、统计和文件路径 |
| K16 | 技能和命令仓库 | [AddRepoDialog](../../frontend/src/components/AddRepoDialog.vue)、[EditRepoDialog](../../frontend/src/components/EditRepoDialog.vue)、[DeleteRepoDialog](../../frontend/src/components/DeleteRepoDialog.vue)、[SkillCreateDialog](../../frontend/src/components/SkillCreateDialog.vue)、[CommandCreateDialog](../../frontend/src/components/CommandCreateDialog.vue) | [settings](../../nativeui/components/settings/) | 待核 | 添加、编辑、删除仓库与本地创建，校验来源、名称冲突、影响范围 |
| K17 | MCP 授权与接入 | [MCPApprovalDialog](../../frontend/src/components/MCPApprovalDialog.vue)、[MCPSetupDialog](../../frontend/src/components/MCPSetupDialog.vue) | [settings](../../nativeui/components/settings/) | 待核 | 请求详情、允许和拒绝、关闭语义、接入说明与复制 |
| K18 | 版本升级 | [UpdateDialog](../../frontend/src/components/UpdateDialog.vue)、[UpdateNotice](../../frontend/src/components/UpdateNotice.vue) | [settings](../../nativeui/components/settings/) | 部分 | 通知、版本说明、忽略、下载进度、错误与安装 |
| K19 | Web 账户 | [WebAccountMenu](../../frontend/src/components/WebAccountMenu.vue)、[WebPasswordDialog](../../frontend/src/components/WebPasswordDialog.vue)、[WebUserAdminDialog](../../frontend/src/components/WebUserAdminDialog.vue) | [app](../../nativeui/app/) | 平台 | 只在 Web 服务模式核对登录账户、修改密码、用户管理和权限 |

<a id="group-l"></a>

## L 右键菜单，按触发位置验收

| 编号 | 功能与入口 | WebView 依据 | 原生落点 | 状态 | 对齐内容与验收 |
| --- | --- | --- | --- | --- | --- |
| L01 | 公共菜单行为 | [Menu](../../frontend/src/components/Menu.vue)、[MenuItem](../../frontend/src/components/MenuItem.vue)、[MenuSubmenu](../../frontend/src/components/MenuSubmenu.vue)、[MenuDivider](../../frontend/src/components/MenuDivider.vue) | [components](../../nativeui/components/) | 部分 | 分隔、图标、勾选、禁用、快捷键、子菜单延迟与避让、边缘定位、点击外部或 Esc 关闭、恢复焦点 |
| L02 | 标题栏空白 | [AppHeader](../../frontend/src/components/AppHeader.vue) | [header](../../nativeui/components/header/) | 部分 | 面板按钮位置、关闭键方向、加号动作、数字提示；勾选、立即生效、重启保持 |
| L03 | 普通标签 | [TabItem](../../frontend/src/components/TabItem.vue) | [header](../../nativeui/components/header/) | 部分 | 复制地址、重命名、定位、锁定、颜色、关闭当前、其他和右侧，区分首尾、最后一个和特殊页 |
| L04 | 终端和协议标签 | [TabItem](../../frontend/src/components/TabItem.vue) | [header](../../nativeui/components/header/) | 部分 | 复制会话、新通道、分屏、重连、广播、搜索、行号和时间、清屏和回滚、导出、日志和录制 |
| L05 | 跨页与工作区标签 | [TabItem](../../frontend/src/components/TabItem.vue) | [header](../../nativeui/components/header/) | 部分 | 按连接类型显示终端、文件、传输、监控或全屏，工作区保存和解散；检查当前页和后台页 |
| L06 | 停靠区空白与面板名 | [Sidebar](../../frontend/src/components/Sidebar.vue)、[PanelStripMenu](../../frontend/src/components/PanelStripMenu.vue) | [sidebar](../../nativeui/components/sidebar/) | 待核 | 区域开关、模式、移动、显隐、恢复隐藏项，区分整个标签条和单个面板 |
| L07 | 连接空白与虚拟分组 | [SidebarPanels](../../frontend/src/components/SidebarPanels.vue) | [sidebar](../../nativeui/components/sidebar/) | 待核 | 空白新建、排序；虚拟分组不应出现真实分组的破坏性操作 |
| L08 | 连接单选 | [ConnectionContextMenu](../../frontend/src/components/ConnectionContextMenu.vue)、[SidebarPanels](../../frontend/src/components/SidebarPanels.vue)、[GroupTreeItem](../../frontend/src/components/GroupTreeItem.vue) | [sidebar](../../nativeui/components/sidebar/) | 部分 | 按协议连接、SFTP 或 SCP、WSL 文件、监控、隧道和浏览器、系统远程桌面、定位、工作区、口令、编辑、复制、移动、收藏和删除 |
| L09 | 连接多选 | [ConnectionContextMenu](../../frontend/src/components/ConnectionContextMenu.vue)、[SidebarPanels](../../frontend/src/components/SidebarPanels.vue) | [sidebar](../../nativeui/components/sidebar/) | 待核 | 保留选中集、兼容类型筛选、批量执行、批量移动与删除、取消后选择保持 |
| L10 | 真实分组 | [GroupContextMenu](../../frontend/src/components/GroupContextMenu.vue)、[GroupTreeItem](../../frontend/src/components/GroupTreeItem.vue) | [sidebar](../../nativeui/components/sidebar/) | 部分 | 新建分组、连接和工作区，排序本组或全部、编辑、改名、移动和删除 |
| L11 | 开始页分区 | [StartTabContent](../../frontend/src/components/StartTabContent.vue)、[GroupContextMenu](../../frontend/src/components/GroupContextMenu.vue)、[ConnectionContextMenu](../../frontend/src/components/ConnectionContextMenu.vue) | [start](../../nativeui/components/start/) | 待核 | 收藏、最近、所有连接和分组树分别触发，检查选中目标及来源相关动作 |
| L12 | 快捷命令 | [QuickCommandsPanel](../../frontend/src/components/QuickCommandsPanel.vue) | [sidebar](../../nativeui/components/sidebar/) | 待核 | 分组和条目分开，执行、粘贴、复制、编辑、删除，验证无终端时的状态 |
| L13 | 宏、历史与隧道 | [MacrosPanel](../../frontend/src/components/MacrosPanel.vue)、[HistoryPanel](../../frontend/src/components/HistoryPanel.vue)、[TunnelsPanel](../../frontend/src/components/TunnelsPanel.vue) | [sidebar](../../nativeui/components/sidebar/) | 待核 | 逐个对照宏、历史记录、隧道行菜单，按运行态切换可用操作 |
| L14 | 笔记分类与笔记 | [NotesPanel](../../frontend/src/components/NotesPanel.vue) | [sidebar](../../nativeui/components/sidebar/) | 待核 | 分类、未分类、单条笔记的管理操作，移动和删除后同步列表 |
| L15 | AI 空白与消息 | [AISidebar](../../frontend/src/components/AISidebar.vue) | [ai](../../nativeui/components/ai/) | 待核 | 复制、导出、存为笔记、重试、删除、截断，按角色和生成状态核对 |
| L16 | 终端选区与空白 | [BaseTerminal](../../frontend/src/components/BaseTerminal.vue) | [terminal](../../nativeui/components/terminal/) | 部分 | 无选区、有选区、多行、替代屏、鼠标捕获；复制、单行、粘贴、图片、全选、查找、AI 和笔记 |
| L17 | 工作区面板头 | [Panel](../../frontend/src/components/Panel.vue) | [app](../../nativeui/app/) | 待核 | 核对面板级动作、分屏和关闭，操作目标为右击面板 |
| L18 | 文件表头与空白 | [FileList](../../frontend/src/components/FileList.vue)、[FileSidebar](../../frontend/src/components/FileSidebar.vue) | [files](../../nativeui/components/files/) | 待核 | 列显示、空白操作、粘贴、刷新等，核对本地和远端差异 |
| L19 | 文件与目录行 | [FileList](../../frontend/src/components/FileList.vue)、[FileSidebar](../../frontend/src/components/FileSidebar.vue) | [files](../../nativeui/components/files/) | 部分 | 单文件、文件夹、多选、上级目录、剪贴板和只读状态；传输、打开、编辑、重命名、权限、删除和复制路径 |
| L20 | 路径与书签 | [PathBreadcrumb](../../frontend/src/components/PathBreadcrumb.vue) | [files](../../nativeui/components/files/) | 待核 | 核对导航弹层、书签条目和菜单关闭时机，防止误触导航 |
| L21 | SQL 对象树 | [DBTreePanel](../../frontend/src/components/DBTreePanel.vue) | [database](../../nativeui/components/database/) | 待核 | 空白、库、模式、表、视图按驱动核对可用项和目标对象，写操作确认 |
| L22 | SQL 文档与错误 | [DBTabContent](../../frontend/src/components/DBTabContent.vue)、[DBQueryEditor](../../frontend/src/components/DBQueryEditor.vue) | [database](../../nativeui/components/database/) | 待核 | 文档标签的关闭范围和未保存保护、错误文本复制 |
| L23 | SQL 结果单元格 | [DBResultGrid](../../frontend/src/components/DBResultGrid.vue) | [database](../../nativeui/components/database/) | 待核 | 选中值、行、多行、复制格式、可编辑性、NULL、删除和提交 |
| L24 | MongoDB | [MongoDBTabContent](../../frontend/src/components/MongoDBTabContent.vue) | [database](../../nativeui/components/database/) | 待核 | 树空白、库、集合、文档标签分别核对，锁定右击对象 |
| L25 | Elasticsearch 与 OpenSearch | [ElasticsearchTabContent](../../frontend/src/components/ElasticsearchTabContent.vue) | [database](../../nativeui/components/database/) | 待核 | 树空白、集群、索引、文档标签分别核对，确认作用域 |
| L26 | 网页前进与后退 | [BrowserTabContent](../../frontend/src/components/BrowserTabContent.vue) | [browser](../../nativeui/components/browser/) | 待核 | 分别打开双向历史、选择、越界和无历史状态 |
| L27 | 监控图表与明细 | [MonitorTabContent](../../frontend/src/components/MonitorTabContent.vue) | [monitor](../../nativeui/components/monitor/) | 待核 | 图表、指标、值和详情区的不同菜单，检查复制内容 |
| L28 | 扫描结果 | [NetworkScanTabContent](../../frontend/src/components/netscan/NetworkScanTabContent.vue) | [tools](../../nativeui/components/tools/) | 待核 | IP 与端口行分别核对可用项和复制目标 |
| L29 | 任务与资源输出 | [BatchExecuteDialog](../../frontend/src/components/BatchExecuteDialog.vue)、[ContainerDetailDrawer](../../frontend/src/components/ContainerDetailDrawer.vue)、[ImagesView](../../frontend/src/components/ImagesView.vue)、[K8sDetailDrawer](../../frontend/src/components/K8sDetailDrawer.vue) | [containers](../../nativeui/components/containers/) | 待核 | 批量输出、容器日志与详情、镜像任务、集群资源详情的选区与全文复制 |
| L30 | JSON 与代码编辑器 | [JsonTool](../../frontend/src/components/tools/JsonTool.vue)、[SyntaxEditor](../../frontend/src/components/SyntaxEditor.vue)、[SyntaxEditorCore](../../frontend/src/components/SyntaxEditorCore.vue) | [tools](../../nativeui/components/tools/) | 待核 | JSON 树节点、编辑区域、只读、选区和剪贴板状态；区分编辑器自身菜单 |
| L31 | 远程输入与屏蔽 | [RDPTabContent](../../frontend/src/components/RDPTabContent.vue)、[RemoteDesktopToolbar](../../frontend/src/components/RemoteDesktopToolbar.vue)、[DesktopRegionEditor](../../frontend/src/components/DesktopRegionEditor.vue) | [desktop](../../nativeui/components/desktop/) | 待核 | 远程画布转发右键，工具条与区域编辑器按 WebView 行为屏蔽本地菜单 |

<a id="group-m"></a>

## M 共用能力与平台差异

| 编号 | 功能与入口 | WebView 依据 | 原生落点 | 状态 | 对齐内容与验收 |
| --- | --- | --- | --- | --- | --- |
| M01 | 图标与窗口符号 | [GitHubLogo](../../frontend/src/components/icons/GitHubLogo.vue)、[GiteeLogo](../../frontend/src/components/icons/GiteeLogo.vue)、[LanguageGlyph](../../frontend/src/components/icons/LanguageGlyph.vue)、[MacClose](../../frontend/src/components/icons/MacClose.vue)、[MacMaximise](../../frontend/src/components/icons/MacMaximise.vue)、[MacMinimise](../../frontend/src/components/icons/MacMinimise.vue)、[MacRestore](../../frontend/src/components/icons/MacRestore.vue)、[PanelToggleIcon](../../frontend/src/components/icons/PanelToggleIcon.vue)、[WinClose](../../frontend/src/components/icons/WinClose.vue)、[WinMaximise](../../frontend/src/components/icons/WinMaximise.vue)、[WinMinimise](../../frontend/src/components/icons/WinMinimise.vue)、[WinRestore](../../frontend/src/components/icons/WinRestore.vue) | [icons](../../nativeui/components/icons/) | 部分 | 系统按钮、语言、仓库、面板和品牌图标，按明暗主题、悬停、DPI 检查尺寸和对齐 |
| M02 | 工具共用控件 | [ToolCodeBlock](../../frontend/src/components/tools/common/ToolCodeBlock.vue)、[ToolFileQueue](../../frontend/src/components/tools/common/ToolFileQueue.vue)、[ToolResultRow](../../frontend/src/components/tools/common/ToolResultRow.vue)、[ToolTabs](../../frontend/src/components/tools/common/ToolTabs.vue) | [tools](../../nativeui/components/tools/) | 部分 | 代码块、文件队列、结果复制、内页签，核对禁用和失败 |
| M03 | 主题与字体 | [AppHeader](../../frontend/src/components/AppHeader.vue)、[SettingsTab](../../frontend/src/components/SettingsTab.vue) | [theme](../../nativeui/theme/) | 部分 | 字号、字重、行高、间距、边框与圆角，Segoe UI 和微软雅黑回退；终端固定宽度字体独立 |
| M04 | 语言与快捷键 | [SettingsTab](../../frontend/src/components/SettingsTab.vue) | [composables](../../nativeui/composables/) | 部分 | 中英文及其他支持语言、焦点范围、组合键冲突、输入法、菜单与提示文本 |
| M05 | 主窗口和事件 | [WindowControls](../../frontend/src/components/WindowControls.vue)、[WorkspaceContent](../../frontend/src/components/WorkspaceContent.vue) | [app](../../nativeui/app/) | 部分 | 启动、托盘、深链、全屏、关闭、传输中断保护、应用事件和多窗口隔离 |
| M06 | 移动端 | [MobileKeyBar](../../frontend/src/components/MobileKeyBar.vue)、[RemoteMobileControls](../../frontend/src/components/RemoteMobileControls.vue) | [components](../../nativeui/components/) | 平台 | 移动专属软键栏与远程触控，桌面按平台隐藏 |
