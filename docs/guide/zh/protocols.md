# 支持协议

uniTerm 支持 40+ 种连接协议，覆盖终端、远程桌面、文件传输、数据库和容器。

## 终端

| 协议 / 类型 | 默认端口 | 说明 |
|------|----------|------|
| SSH | 22 | 加密远程 Shell，支持密码/密钥认证、隧道转发 |
| Telnet | 23 | 明文远程终端，适用于嵌入式设备和遗留系统 |
| Mosh | 22 (SSH) | 基于 UDP 的移动 Shell，适合高延迟网络 |
| WinRM | 5985 / 5986 (HTTPS) | Windows 远程管理，通过 WS-Management 运行 PowerShell |
| Raw TCP | 自定义 | 原始 TCP 控制台，直连主机端口收发原始字节流 |
| Local Shell | 本地 | PowerShell、CMD、Clink、Cygwin、MSYS2、Nushell、管理员终端（Windows）、bash、zsh 等 |
| WSL | 本地 | Windows Subsystem for Linux，打开已安装的 Linux 发行版 |
| Serial | 本地 | 串口连接，可配置波特率、数据位、停止位、校验位 |

## 远程桌面

| 协议 | 默认端口 | 说明 |
|------|----------|------|
| RDP | 3389 | Windows 远程桌面 |
| VNC | 5900 | Linux 远程控制 |
| SPICE | 5900 | KVM/QEMU 虚拟机桌面 |
| X11 | 22 (SSH) | 远程 Linux GUI 应用与桌面环境 |

## 文件传输

| 协议 | 默认端口 | 说明 |
|------|----------|------|
| SFTP | 22 (SSH) | 基于 SSH 的安全文件传输 |
| SCP | 22 (SSH) | 基于 SSH 的文件传输，兼容无 SFTP 子系统的服务器（SSH 连接可在 SFTP / SCP 间选择） |
| FTP / FTPS | 21 | 传统文件传输及加密版本 |
| SMB | 445 | Windows 文件共享 |
| WebDAV | 80 / 443 | 基于 HTTP 的文件管理 |
| S3 | 自定义 | 兼容 S3 API 的对象存储 |
| 本地文件 | 本地 | 本地文件系统双栏浏览器 |
| WSL 文件 | 本地 | WSL 发行版文件浏览器（仅 Windows） |
| Zmodem | -（SSH 终端内） | SSH 终端内 `rz`/`sz` 传输，支持默认下载目录 |

## 数据库

| 数据库 | 默认端口 | 说明 |
|--------|----------|------|
| MySQL | 3306 | 兼容 MySQL 协议：MySQL、MariaDB、TiDB 等 |
| PostgreSQL | 5432 | 兼容 PostgreSQL 协议：PostgreSQL、CockroachDB 等 |
| Oracle | 1521 | 通过纯 Go 驱动连接 Oracle Database |
| SQL Server | 1433 | 通过纯 Go 驱动连接 SQL Server |
| SQLite | -（本地文件） | 本地嵌入式数据库，直接打开数据库文件 |
| ClickHouse | 9000 | 列式 OLAP 数据库，原生协议直连 |
| rqlite | 4001 | 基于 SQLite、Raft 共识的轻量分布式数据库 |
| 达梦 DM | 5236 | 通过纯 Go 驱动连接 DM8 |
| 南大通用 GBase 8s | 9088 | 通过纯 Go 驱动连接 GBase 8s |
| Redis | 6379 | 内存键值数据库，可视化键值浏览与编辑 |
| MongoDB | 27017 | 文档数据库，树形浏览、查询与行内编辑 |
| Elasticsearch | 9200 | 分布式搜索与分析引擎，支持索引与文档管理 |

## 容器

| 类型 | 连接方式 | 说明 |
|------|----------|------|
| Kubernetes | kubeconfig（可选 SSH 隧道） | 集群资源浏览与管理、YAML 编辑、Pod 日志与 exec 终端、CPU/内存指标 |
| Docker | 本机 / SSH 远程 | 容器与镜像管理，支持生命周期操作、日志、exec、镜像拉取 |
| Podman | 本机 / SSH 远程 | 兼容 Docker 的容器引擎，容器与镜像管理 |
| nerdctl (containerd) | 本机 / SSH 远程 | containerd 容器管理，支持切换 namespace |
| WSLC | Windows WSL2 | Windows WSL2 Container 运行时 |
