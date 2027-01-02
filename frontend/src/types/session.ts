import type { IconColorKey } from '../utils/iconPalette'

export type SessionStatus = 'connecting' | 'connected' | 'disconnected' | 'error'

export interface ConnectionGroup {
  id: string
  name: string
  parentId?: string
  // Optional preset color key overriding the default group tint.
  color?: IconColorKey
  // Optional custom icon catalog key overriding the default folder icon.
  icon?: string
}

export interface PostLoginExpectStep {
  expect: string
  send: string
  enter: boolean
  timeoutSecond?: number
}

// Per-connection SSH algorithm preferences. mode omitted/'compatible' uses the
// built-in compatible set; 'custom' relies on the four preference lists (order
// = negotiation priority, each list non-empty).
export interface SSHAlgoConfig {
  mode?: 'compatible' | 'secure' | 'custom'
  keyExchanges?: string[]
  ciphers?: string[]
  macs?: string[]
  hostKeys?: string[]
}

export interface JumpChain {
  id: string
  name: string
  hops: ConnectionConfig[]
}

export interface ConnectionConfig {
  id: string
  name: string
  remark?: string
  aiPrompt?: string
  /** Optional preset tab colour key (red/orange/yellow/green/cyan/blue/purple/pink/brown/gray). Empty = no tint. */
  color?: string
  // Optional custom icon catalog key (see utils/iconCatalog) overriding the
  // automatic icon; empty = automatic.
  customIcon?: string
  // Optional preset color key overriding the icon tint; empty = automatic.
  customIconColor?: IconColorKey
  type: 'ssh' | 'telnet' | 'winrm' | 'mosh' | 'rdp' | 'vnc' | 'spice' | 'database' | 'redis' | 'mongodb' | 'elasticsearch' | 'opensearch' | 'valkey' | 'local' | 'wsl' | 'wsl-file' | 'local-file' | 'sftp' | 'scp' | 'monitor' | 'ftp' | 'serial' | 'smb' | 'webdav' | 's3' | 'tcp' | 'k8s' | 'container' | 'container-file' | 'x11-desktop' | 'web' | 'workspace'
  host: string
  port: number
  user: string
  authType: 'password' | 'key' | 'keyText' | 'agent' | 'identity' | 'kerberos' | 'apikey'
  kerberosRealm?: string // realm used for IP targets, e.g. EXAMPLE.COM
  sshAlgorithms?: SSHAlgoConfig // undefined = compatible default
  totpEnabled?: boolean
  totpSecret?: string
  /** 'append' = send password+code as one password; empty = separate prompt. */
  totpMode?: '' | 'append'
  /** Minutes the server accepts the same password+code again (0 = never). */
  totpReuseMinutes?: number
  password?: string
  keyPath?: string
  keyContent?: string // inline private-key text (authType === 'keyText')
  identityId?: string // reference to a vault identity (authType === 'identity')
  proxyId?: string // reference to a saved outbound proxy (SOCKS5/HTTP)
  // File-transfer protocol for the SSH companion file panel / "connect SFTP/SCP"
  // actions. Undefined/'sftp' = SFTP (default); 'scp' for hosts without an
  // SFTP subsystem; 'none' disables the companion file panel entirely (no
  // session, no directory probing) for hosts without any file transfer.
  fileTransferProto?: 'sftp' | 'scp' | 'none'
  groupId?: string
  // RDP-specific
  // Desktop size, or a sentinel: -1 = follow the primary monitor
  // ("full screen" option), -2 = adaptive (desktop follows the window size;
  // the backend reconnects with the new size after it stays stable).
  rdpFixedWidth?: number
  rdpFixedHeight?: number
  rdpEnableNLA?: boolean
  // RDP security-protocol preference. 'nla-prefer' offers TLS + CredSSP and
  // falls back to TLS when the server's CredSSP handshake breaks (legacy
  // default); 'nla' and 'tls' pin one protocol with no fallback; and
  // 'unencrypted' (displayed as "Standard RDP Security (legacy)") speaks the
  // legacy standard RDP security protocol — the encryption level (RC4
  // 40/56/128-bit or none) is dictated by the server, so it is plaintext
  // against servers that choose none. Older connections carry only
  // rdpEnableNLA and resolve to nla-prefer/tls from it.
  rdpSecurityMode?: 'nla-prefer' | 'nla' | 'tls' | 'unencrypted'
  // Windows domain (or computer name for local accounts). When empty, a
  // "DOMAIN\user" prefix in user is used as a fallback.
  rdpDomain?: string
  rdpAdminSession?: boolean
  // Graphics/network profile tier: 'high' (LAN experience), 'balanced'
  // (default, broadband: wallpaper/theming off), 'low' (modem profile for
  // low-bandwidth links). Maps to the RDP connection_type + performance flags.
  rdpQuality?: 'high' | 'balanced' | 'low'
  // Capture special keys/shortcuts for the RDP session. Undefined or true
  // keeps capture on; false lets local shortcuts take priority while
  // ordinary typing still reaches the remote desktop.
  rdpKeyboardCapture?: boolean
  // Local terminal shell path (for WSL, `wsl://<distro>` carries the distro)
  shellPath?: string
  // Extra command-line arguments appended to the local shell's launch
  // command line (WindTerm-style). For cmd.exe they are consumed by /k as
  // the command to run; also passed through to wsl:// distros and Unix shells.
  shellArgs?: string
  // Working directory for local terminal (defaults to user home)
  cwd?: string
  // File-panel local pane start directory (defaults to the local home)
  localDir?: string
  // Serial port
  serialPort?: string
  serialBaudRate?: number
  serialDataBits?: number
  serialStopBits?: number
  serialParity?: string
  serialFlowControl?: 'none' | 'rtscts' | 'xonxoff'
  serialDTR?: 'default' | 'on' | 'off'
  serialRTS?: 'default' | 'on' | 'off'
  serialReceiveMode?: 'auto' | 'raw' | 'cr' | 'lf' | 'crlf'
  serialSendMode?: 'character' | 'line'
  serialCharDelay?: number
  serialLineDelay?: number
  dbType?: string   // database type key — SQL family only (mysql/postgres/oracle/sqlserver/rqlite/sqlite, sqlite keeps the file path in host); Redis/MongoDB/Elasticsearch are standalone types
  dbName?: string   // default database name
  dbParams?: string // extra DSN query parameters, e.g. "sslmode=require&connect_timeout=30"
  // Elasticsearch / OpenSearch. The auth type reuses the shared `authType`
  // field: 'basic'(default) | 'apikey'. In 'apikey' mode the API key is stored
  // in `password` (reusing the credential field, same convention as S3).
  esUseSsl?: boolean
  esPathPrefix?: string
  esSkipVerify?: boolean
  // Redis Sentinel fields (only used when redisMode === 'sentinel')
  redisMode?: string        // ''/'standalone'(default) | 'sentinel'
  redisMasterName?: string  // Sentinel primary group name, e.g. "mymaster"
  redisSentinels?: string   // comma-separated sentinel host:port list
  sentinelUser?: string     // Sentinel ACL user (optional)
  sentinelPassword?: string // Sentinel requirepass (optional)
  // Separator splitting keys into a folder tree in the Redis browser.
  // Defaults to ':' when empty; set to a character that never appears in
  // keys to disable grouping (flat list).
  redisKeySeparator?: string
  postLoginScript?: string
  postLoginExpectSteps?: PostLoginExpectStep[]
  // SSH tunnel: reference to an existing SSH connection used as a jump host
  tunnelSSHConnId?: string
  // Web (embedded browser tab). The target URL lives in the shared host
  // field (optional: empty opens a blank tab with a manual address bar);
  // webInsecureTls skips verification of self-signed appliance certificates.
  // Proxy egress reuses tunnelSSHConnId (the shared SSH tunnel field).
  webInsecureTls?: boolean
  // Initial terminal size reported by the frontend BEFORE the SSH/local PTY
  // is created. Without this the backend starts the remote shell with the
  // default 80x24 and Claude Code (or any TUI app) draws tables at that
  // width; by the time the frontend's fitAddon measures the actual xterm
  // cols and sends SessionResize, several lines of output are already
  // wrapped at 80 cols and the rest at the real cols — the table borders
  // drift apart. Frontend fills these after acquireTerminal + fitAddon.fit()
  // and passes them in CreateSession.
  initialCols?: number
  initialRows?: number
  tunnelSSHUser?: string
  tunnelSSHPassword?: string
  // SFTP max concurrent transfers (0 = unlimited)
  sftpMaxConcurrency?: number
  // FTP-specific
  ftpEncryption?: string  // "none" | "auto" | "required"
  // Opt in to FTPS InsecureSkipVerify. Defaults to false (verify enabled).
  // Off by default preserves backwards compatibility for users today who
  // rely on it for self-signed certs — but the toggle now exists so the
  // choice is explicit, and a one-shot session-log warning fires on connect.
  ftpSkipVerify?: boolean
  // vncShared is forwarded to noVNC's RFB constructor as `shared`.
  // true (default) — the new client may connect alongside other clients.
  // false — the server will typically disconnect other clients on connect.
  vncShared?: boolean
  // Status bar preferences, remembered per remote desktop connection.
  desktopPreferences?: {
    scaleViewport?: boolean
    viewOnly?: boolean
    showDotCursor?: boolean
    // RDP/SPICE display zoom: 'adaptive' (fit pane), 'stretch' (fill pane,
    // ignore aspect ratio) or a factor ("0.75"); absent falls back to the
    // legacy scaleViewport boolean (true → 'adaptive').
    rdpZoom?: string
  }
  desktopView?: import('../utils/vncDisplays').DesktopView
  // vncRepeaterID is forwarded to noVNC's RFB constructor as `repeaterID`.
  // Empty (default) — direct connection to the VNC server.
  // Non-empty — connect via an UltraVNC-compatible repeater using the given ID.
  vncRepeaterID?: string
  vncClipboardEncoding?: 'auto' | 'latin1' | 'utf-8' | 'gbk' | 'gb2312' | 'gb18030' | 'big5' | 'shift-jis' | 'euc-jp' | 'euc-kr'
  // VNC security, auth, quality & encoding options (issue #2083)
  vncSecurity?: 'auto' | 'tls' | 'none'
  vncSkipVerify?: boolean
  vncAuthType?: 'auto' | 'none' | 'vnc' | 'plain'
  vncQuality?: number
  vncCompression?: number
  vncEncoding?: 'auto' | 'tight' | 'zrle' | 'hextile' | 'raw'
  vncResizeSession?: boolean
  // SMB-specific
  smbDomain?: string
  smbShare?: string
  // S3-specific
  s3Region?: string
  s3Bucket?: string
  // S3 URL addressing style. "virtual" (default) uses virtual-hosted style
  // URLs (https://bucket.endpoint/key) — required by Alibaba Cloud OSS /
  // Tencent COS / Huawei OBS. "path" uses path-style
  // (https://endpoint/bucket/key) for AWS S3 and MinIO.
  s3UrlStyle?: 'virtual' | 'path'
  // Terminal encoding (SSH/Telnet)
  sendEncoding?: string
  encoding?: string // "utf-8" | "gbk" | "gb2312" | "gb18030" | "big5" | "shift-jis" | "euc-jp" | "euc-kr"
  // Terminal type reported to the remote host (SSH pty-req / telnet TTYPE /
  // local TERM env). Values outside the backend session.EffectiveTermType
  // whitelist fall back to xterm-256color.
  termType?: string
  // Per-connection terminal font family override. Empty/undefined follows the
  // global settings.terminal.fontFamily.
  fontFamily?: string
  // Fixed terminal grid (e.g. 80x24 for traditional BBS servers). Both must be
  // set: the terminal keeps the grid and scales the font to fit the pane.
  // Omitted/0 fits the pane like any ordinary terminal.
  gridCols?: number
  gridRows?: number
  // Symbol width provider: omitted/'' or 'unicode11' uses the Unicode 11
  // width table; 'legacy-double' treats traditional GBK/Big5 two-byte symbols
  // below U+3000 as two cells, matching legacy BBS clients.
  symbolWidth?: '' | 'unicode11' | 'legacy-double'
  // 'raw' forwards terminal input untouched: no local line editing, command
  // history, suggestions, inline hints or zmodem detection. Omitted or
  // 'shell' keeps the shell-oriented input assistance.
  inputAssist?: '' | 'shell' | 'raw'
  // 'terminal-only' keeps terminal copy/paste shortcuts but lets every other
  // key reach the remote, bypassing global macro and platform shortcuts.
  shortcutMode?: '' | 'normal' | 'terminal-only'
  bbsMode?: 'on' | 'off'
  bbsKeepAlive?: boolean
  // Per-connection override for settings.terminal.clearToScrollback.
  // Undefined follows the global setting.
  clearToScrollback?: boolean
  // Backspace key byte sequence for terminal-stream types (ssh/telnet/serial).
  // 'del'  = ASCII DEL (0x7F) — xterm.js default
  // 'bs'   = ASCII BS  (0x08) — Huawei/H3C/Cisco network gear, Windows convention
  // 'vt220'= VT220 Delete (ESC[3~) — H3C / late Cisco IOS
  backspaceKey?: 'del' | 'bs' | 'vt220'
  // Mosh-specific options
  // UDP port range, e.g. "65530:65535" — passed to mosh-server's -p option
  // for hosts whose firewall only forwards a fixed UDP range.
  moshPort?: string
  // Locale passed to mosh-server's -l option (LANG=<value>, e.g.
  // "en_US.UTF-8") — mosh-server refuses to start when the server's default
  // form is not UTF-8 (POSIX/C).
  moshLang?: string
  // Telnet-specific options
  telnetNegotiationMode?: 'active' | 'passive'
  telnetSendMode?: 'character' | 'line'
  // WinRM-specific options. The credential source reuses authType
  // (password/identity/kerberos) and kerberosRealm; winrmAuthType selects the
  // HTTP mechanism for password-based sources, and rdpDomain is the Windows
  // domain for NTLM/Basic.
  winrmUseHttps?: boolean
  winrmSkipVerify?: boolean
  winrmAuthType?: 'ntlm' | 'basic'
  // Shared terminal options
  localEcho?: boolean
  newlineMode?: 'cr' | 'crlf' | 'lf'
  // Enable SSH X11 forwarding (ssh -X semantics). Bridges remote X11
  // clients to the local X server at $DISPLAY. Requires a local X server
  // (XQuartz on macOS, VcXsrv on Windows). Silent degradation on
  // missing $DISPLAY / xauth — see backend x11_forward.go.
  x11Forwarding?: boolean
  agentForwarding?: boolean
  // Defaults to enabled. Automatic tmux queries also require a confirmed shell.
  sshDiscoveryEnabled?: boolean
  // Application-level SSH keepalive (a send-only global request per
  // interval). Some servers (MikroTik RouterOS, issue #1696) drop the whole
  // transport on any global request — disable it for those connections and
  // the OS-level TCP keepalive remains. null/undefined = enabled (default).
  sshKeepAliveEnabled?: boolean | null
  // Keepalive cadence in seconds; 0/undefined = backend default (90).
  sshKeepAliveInterval?: number
  // Enable session output log automatically on first connect. Applies
  // to terminal-stream types (ssh/telnet/serial/mosh/local).
  logOnConnect?: boolean
  // Distro/vendor classification written back by the frontend after the
  // first successful connect ("windows", "ubuntu", "cisco", ...). Drives the
  // per-OS brand icon; display-only, self-corrects on the next connect.
  detectedOS?: string
  // Kubernetes-specific
  k8sConfigPath?: string
  k8sConfigInline?: string
  k8sContext?: string
  k8sNamespace?: string
  k8sInsecureTls?: boolean
  // Exec terminal (container-exec panel) — params needed to reconnect the exec
  // stream. containerExecNamespace/containerExecContainerName are k8s-only
  // (pod namespace / target container in the pod); empty for docker runtimes.
  containerExecNamespace?: string
  containerExecContainerName?: string
  // Container connection (type: 'container')
  containerTransport?: 'ssh' | 'local'
  containerSSHConnId?: string
  containerRuntime?: 'docker' | 'podman' | 'nerdctl' | 'wslc'
  containerRunMode?: 'user' | 'sudo'
  // Container exec terminal (container-exec panel) — 重连参数
  containerExecConnId?: string
  containerExecContainerId?: string
  containerExecShell?: string
  // Container file browser (type: 'container-file') — config.ID 即容器/k8s 连接 ID，
  // containerId 为目标容器（k8s 为 Pod 名），containerNamespace 仅 k8s 使用
  containerId?: string
  containerNamespace?: string
  // X11 Desktop (type: 'x11-desktop') — carries its own SSH credentials
  // (host, port, user, authType, password, keyPath) for direct connection.
  // X11 forwarding is forced on automatically. The actual desktop is
  // rendered by the local X server (VcXsrv/XQuartz/Xorg), not inside uniTerm.
  x11DesktopDesktopType?: 'gnome' | 'kde' | 'xfce' | 'mate' | 'cinnamon' | 'openbox' | 'custom'
  // Custom desktop command (only used when desktopType === 'custom').
  // Passed to sshd verbatim, so it goes through /bin/sh -c on the remote.
  x11DesktopCustomCmd?: string
  // Saved-workspace fields (type === 'workspace'): a named workspace snapshot
  // living in the connection tree. Members hold only connectionId references —
  // host credentials re-resolve at connect time, never stored here.
  workspaceMembers?: SavedWorkspaceMember[]
  workspaceLayout?: SavedWorkspaceLayoutNode | null
}

// One terminal slot inside a saved workspace. Layout leaves reference `id`
// (stable across re-saves of the same live workspace — the panel id is reused).
export interface SavedWorkspaceMember {
  id: string
  connectionId?: string // "" for self-contained members (local/wsl)
  type: string
  title: string
  shellPath?: string
}

// Mirrors the runtime LayoutNode with leaf panelId replaced by member id.
export interface SavedWorkspaceLayoutNode {
  type: 'leaf' | 'split'
  memberId?: string
  direction?: 'horizontal' | 'vertical'
  children?: SavedWorkspaceLayoutNode[]
  sizes?: number[]
}

// Result of the generic terminal connect path, consumed by workspace
// orchestration (create-from-selection / open-saved) to remap layouts and
// distinguish credential-cancel from connect failure.
export type MemberConnectStatus = 'ok' | 'cancelled' | 'failed'
export interface MemberConnectResult {
  status: MemberConnectStatus
  panelId?: string
}

export interface SessionInfo {
  id: string
  type: string
  title: string
  status: SessionStatus
  // Local WebSocket URL for VNC/SPICE sessions bridged through the
  // WebSocket↔TCP proxy; returned by CreateSession.
  proxyAddr?: string
}

export interface Tab {
  id: string
  sessionId: string
  title: string
  type: 'ssh' | 'settings'
  groupId?: string
  config?: ConnectionConfig
  aiLocked?: boolean
}

export interface SplitNode {
  id: string
  direction: 'horizontal' | 'vertical' | null
  children: SplitNode[]
  tabGroupId?: string
  ratio: number
}
