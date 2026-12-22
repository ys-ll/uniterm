# 远程桌面

uniTerm 集成了四种远程桌面协议，提供流畅的图形化远程控制体验。

## RDP

RDP（Remote Desktop Protocol）是 Windows 系统内置的远程桌面协议。

![RDP](/imgs/rdp_light.webp)

### 连接参数

| 参数 | 说明 |
|------|------|
| 主机 | Windows 主机 IP 或域名 |
| 端口 | 默认 3389 |
| 用户名 | Windows 登录用户名 |
| 密码 | Windows 登录密码，可保存凭据 |
| 域 | 可选，Windows 域名或计算机名（如 `WORKGROUP`） |
| 分辨率 | 默认**自适应**（跟随窗口大小，调整尺寸时会短暂重连）；也可选预设固定分辨率或自定义分辨率 |
| 会话模式 | 普通会话 / 管理会话（连接到控制台会话，类似 `mstsc /admin`） |
| 优先使用 NLA | 默认开启；服务器拒绝 NLA（CredSSP）握手时自动改用 TLS 登录重试 |
| SSH 隧道 | 选择已有的 SSH 连接作为跳板机 |

### 键盘快捷键

在 macOS 上，Command 键默认作为 Windows 键使用，但 Command+C/X/V/A/Z/F/W 例外，它们会作为 Windows 的 Ctrl 键，让复制、剪切、粘贴、全选、撤销、查找和关闭等快捷键正常工作。物理 Ctrl 键仍然作为 Windows 的 Ctrl 键使用。Win 和 Win+L 保留给终端工具栏的按键菜单。

连接表单 RDP 区域中的 `Capture special keys & shortcuts`（捕获特殊按键和快捷键）选项控制远程会话是否拦截特殊按键和快捷键，默认开启。关闭后本地应用和系统快捷键优先生效，普通输入（包括输入法输入）仍会发送到远程桌面。修改会立即应用到当前会话。

## VNC

VNC（Virtual Network Computing）广泛用于 Linux 系统远程控制，通过 RFB 协议传输。

### 连接参数

| 参数 | 说明 |
|------|------|
| 主机 | VNC 服务器 IP 或域名 |
| 端口 | 默认 5900。小于 100 则视为 libvirt 显示器编号（自动加 5900） |
| 密码 | VNC 认证密码 |
| 共享会话 | 开启后允许与其他客户端同时连接同一 VNC 服务器，关闭则独占连接 |
| VNC Repeater ID | 通过 UltraVNC 兼容的中继器连接时填写，留空则直连 VNC 服务器 |
| SSH 隧道 | 选择已有的 SSH 连接作为跳板机 |

## SPICE

SPICE（Simple Protocol for Independent Computing Environments）专为 KVM/QEMU 虚拟机优化，提供高性能的虚拟桌面体验。

### 连接参数

| 参数 | 说明 |
|------|------|
| 主机 | SPICE 服务器 IP 或域名 |
| 端口 | 默认 5900 |
| 密码 | SPICE 认证密码 |
| SSH 隧道 | 选择已有的 SSH 连接作为跳板机 |

## X11 Desktop

X11 Desktop 通过 SSH 连接启动完整的 Linux 桌面环境（GNOME、KDE、XFCE、MATE、Cinnamon、Openbox），无需在远程主机上安装 VNC 或 RDP 服务。

![X11 Desktop](/imgs/x11_desktop_light.webp)

> Windows 版本内置 VcXsrv X Server，开箱即用。macOS 用户需安装 XQuartz（`brew install --cask xquartz`）。

### 连接参数

| 参数 | 说明 |
|------|------|
| 主机 | SSH 服务器 IP 或域名 |
| 端口 | 默认 22 |
| 用户名 | SSH 登录用户名 |
| 认证方式 | 密钥库 / 密码 / 密钥路径 / 密钥文本 / Kerberos / SSH Agent |
| 桌面环境 | 可选 GNOME、KDE、XFCE、MATE、Cinnamon、Openbox 或自定义命令 |

::: tip 相关内容
- [终端](/zh/connections/terminal) —— SSH 隧道可用于保护 RDP/VNC 连接
:::
