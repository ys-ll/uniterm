package session

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ys-ll/uniterm/backend/log"
)

type SessionStatus string

const (
	StatusConnecting   SessionStatus = "connecting"
	StatusConnected    SessionStatus = "connected"
	StatusDisconnected SessionStatus = "disconnected"
	StatusError        SessionStatus = "error"
)

// disconnectNotice formats a red disconnect prompt with the local time it
// happened, so users can tell when a remote host dropped them. See issue #367.
func disconnectNotice(msg string) []byte {
	ts := time.Now().Format("2006-01-02 15:04:05")
	return []byte(fmt.Sprintf("\r\n\x1b[31m%s (%s) Press Enter to reconnect.\x1b[0m\r\n", msg, ts))
}

type ConnectionGroup struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	ParentId *string `json:"parentId,omitempty"`
	Color    string  `json:"color,omitempty"`
	Icon     string  `json:"icon,omitempty"`
}

// SSHAlgoConfig holds per-connection SSH algorithm preferences. See
// ssh_config.go for the mode semantics. nil (or an empty Mode) on
// ConnectionConfig.SSHAlgorithms selects the compatible mode.
type SSHAlgoConfig struct {
	Mode string `json:"mode,omitempty"`
	// Only consulted in custom mode; each list is the negotiation preference
	// order and must be non-empty with supported algorithm names only.
	KeyExchanges []string `json:"keyExchanges,omitempty"`
	Ciphers      []string `json:"ciphers,omitempty"`
	MACs         []string `json:"macs,omitempty"`
	HostKeys     []string `json:"hostKeys,omitempty"`
}

type DesktopRect struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

type DesktopView struct {
	Selected string          `json:"selected"`
	Region   *DesktopRect    `json:"region,omitempty"`
	Regions  []DesktopRegion `json:"regions,omitempty"`
}

type DesktopRegion struct {
	DesktopRect
	ID   string `json:"id"`
	Name string `json:"name"`
}

// DesktopPreferences holds status bar options for VNC, RDP and SPICE.
type DesktopPreferences struct {
	ScaleViewport bool `json:"scaleViewport"`
	ViewOnly      bool `json:"viewOnly"`
	ShowDotCursor bool `json:"showDotCursor"`
	// RdpZoom is the RDP display zoom: "adaptive" (fit pane) or a numeric
	// factor like "0.75"; empty falls back to ScaleViewport for legacy data.
	RdpZoom string `json:"rdpZoom,omitempty"`
}

type ConnectionConfig struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Remark   string `json:"remark,omitempty"`
	AIPrompt string `json:"aiPrompt,omitempty"`
	// Color is an optional preset key used to tint the tab background so
	// connections to different environments can be told apart at a glance.
	// Empty means no tint.
	Color string `json:"color,omitempty"`
	// CustomIcon is an optional icon catalog key overriding the automatic
	// connection icon; empty means automatic.
	CustomIcon string `json:"customIcon,omitempty"`
	// CustomIconColor is an optional preset color key overriding the icon
	// tint; empty means automatic.
	CustomIconColor string `json:"customIconColor,omitempty"`
	Type            string `json:"type"`
	Host            string `json:"host"`
	Port            int    `json:"port"`
	User            string `json:"user"`
	// SSHAlgorithms customizes the negotiated algorithms for SSH-based
	// sessions. nil keeps the compatible default.
	SSHAlgorithms *SSHAlgoConfig `json:"sshAlgorithms,omitempty"`
	AuthType      string         `json:"authType"`
	// AuthType "agent" uses SSH_AUTH_SOCK on Unix. On Windows it uses Pageant,
	// falling back to the Windows OpenSSH agent named pipe.
	// AuthType "kerberos" uses the local Kerberos credential cache and
	// SSH gssapi-with-mic; no password or private key is persisted.
	// KerberosRealm is appended to the host service principal when Host is an
	// IP address, producing host/<ip>@<REALM>. Domain-name targets keep their
	// existing canonicalization behavior.
	KerberosRealm string `json:"kerberosRealm,omitempty"`
	// IdentityId references a saved Identity (see identity.go). When set with
	// AuthType "identity", MaterializeIdentity resolves and injects the
	// credentials at connect time.
	IdentityId string `json:"identityId,omitempty"`
	// Password and TOTPSecret are encrypted at rest by the connection store.
	Password    string `json:"password,omitempty"`
	TOTPEnabled bool   `json:"totpEnabled,omitempty"`
	TOTPSecret  string `json:"totpSecret,omitempty"`
	// TOTPMode "append" sends password and code as one password (see
	// otp_append.go). With TOTPEnabled off the code is asked in the terminal.
	TOTPMode string `json:"totpMode,omitempty"`
	// TOTPReuseMinutes: how long the server accepts the same password+code
	// again after its first use. 0 = every login needs a new code.
	TOTPReuseMinutes int `json:"totpReuseMinutes,omitempty"`
	// otpBasePassword is the password without code on a resolved config
	// whose Password holds the combination. Runtime-only.
	otpBasePassword string
	// otpSent is set once the "password" method has sent the combination, so
	// keyboard-interactive does not send the same refused one again (servers
	// count both towards an account lockout). Runtime-only.
	otpSent *atomic.Bool
	KeyPath string `json:"keyPath,omitempty"`
	// KeyContent holds the inline private-key text (PEM) for authType "keyText".
	// When set, the connection authenticates from the text directly instead of
	// reading KeyPath from disk. Encrypted at rest and normalized across cloud
	// sync exactly like passwords so it stays portable across devices (#720).
	KeyContent string  `json:"keyContent,omitempty"`
	GroupId    *string `json:"groupId,omitempty"`
	// RDP-specific fields
	// RdpFixedWidth/Height carry the requested desktop size, or a sentinel:
	// -1 = follow the primary monitor on connect (the "full screen" option),
	// -2 = adaptive: the desktop size follows the .rdp-area window size — when
	// the window size stays stable for a short delay, the session reconnects
	// with the new size so the server renders at the window's resolution.
	RdpFixedWidth  int  `json:"rdpFixedWidth,omitempty"`
	RdpFixedHeight int  `json:"rdpFixedHeight,omitempty"`
	RdpEnableNLA   bool `json:"rdpEnableNLA"`
	// RdpSecurityMode selects the security-protocol preference:
	// "nla-prefer" offers TLS + CredSSP and falls back to TLS when the
	// server's CredSSP handshake breaks, "nla" offers both without any
	// fallback, "tls" offers TLS only, and "unencrypted" (displayed as
	// "Standard RDP Security (legacy)") speaks the legacy standard RDP
	// security protocol — the encryption level (RC4 40/56/128-bit or none)
	// is dictated by the server, so it is plaintext against servers that
	// choose none. Connections saved before the field existed resolve from
	// RdpEnableNLA instead.
	RdpSecurityMode string `json:"rdpSecurityMode,omitempty"`
	// RdpDomain is the Windows domain (or computer name for local accounts)
	// sent to the RDP ActiveX control's Domain property. When empty, a
	// "DOMAIN\user" prefix in User is used as a fallback, mirroring the
	// username syntax mstsc accepts. WinRM NTLM/Basic logins reuse this field
	// as their optional domain prefix.
	RdpDomain string `json:"rdpDomain,omitempty"`
	// RdpAdminSession connects to the remote console (admin) session, the
	// equivalent of "mstsc /admin". Mapped to the ActiveX
	// IMsRdpClientAdvancedSettings8::ConnectToAdministerServer property.
	RdpAdminSession bool `json:"rdpAdminSession"`
	// RdpQuality selects the graphics/network profile tier the WASM client
	// negotiates: "high" (default, LAN experience), "balanced" (broadband:
	// wallpaper/theming off), "low" (modem profile for low-bandwidth links).
	// Empty keeps the "high" default. The tier only changes the RDP
	// connection_type + performance flags sent by the webview client; the
	// backend itself does not act on it.
	RdpQuality string `json:"rdpQuality,omitempty"`
	// RdpKeyboardCapture controls whether the RDP session captures special
	// keys and shortcuts (Ctrl/Cmd/Alt and system-key shortcuts) and sends
	// them to the remote desktop. Nil or true keeps capture on; false lets
	// local shortcuts take priority while ordinary typing still reaches the
	// remote desktop.
	RdpKeyboardCapture *bool `json:"rdpKeyboardCapture,omitempty"`
	// Local terminal shell path
	ShellPath string `json:"shellPath,omitempty"`
	// Extra command-line arguments appended to the local shell's launch
	// command line (WindTerm-style). For cmd.exe the arguments are consumed
	// by /k as the command to run, which enables launching another terminal
	// program with parameters. Also passed through to wsl:// distros and,
	// split into separate argv entries, to Unix shells. Ignored for the
	// clink:// wrapper, which builds its own command line.
	ShellArgs string `json:"shellArgs,omitempty"`
	// Working directory for local terminal (defaults to user home directory if empty)
	Cwd string `json:"cwd,omitempty"`
	// LocalDir seeds a file session's local pane start directory. Empty keeps
	// the local home directory. For local-file connections saved before the
	// field existed the left pane falls back to Cwd, which used to seed both
	// panes.
	LocalDir string `json:"localDir,omitempty"`
	// Serial port configuration
	SerialPort        string  `json:"serialPort,omitempty"`
	SerialBaudRate    int     `json:"serialBaudRate,omitempty"`
	SerialDataBits    int     `json:"serialDataBits,omitempty"`
	SerialStopBits    float64 `json:"serialStopBits,omitempty"`
	SerialParity      string  `json:"serialParity,omitempty"`
	SerialFlowControl string  `json:"serialFlowControl,omitempty"`
	SerialDTR         string  `json:"serialDTR,omitempty"`
	SerialRTS         string  `json:"serialRTS,omitempty"`
	SerialReceiveMode string  `json:"serialReceiveMode,omitempty"`
	SerialSendMode    string  `json:"serialSendMode,omitempty"`
	SerialCharDelay   int     `json:"serialCharDelay,omitempty"`
	SerialLineDelay   int     `json:"serialLineDelay,omitempty"`
	// Database-specific fields
	DBType   string `json:"dbType,omitempty"`   // "mysql", "postgres", "rqlite", "oracle", "sqlserver", "dm", "redis", "mongodb", "elasticsearch"
	DBName   string `json:"dbName,omitempty"`   // default database name
	DBParams string `json:"dbParams,omitempty"` // extra DSN query parameters, e.g. "sslmode=require&connect_timeout=30"
	// Elasticsearch / OpenSearch fields
	EsUseSSL     bool   `json:"esUseSsl,omitempty"`     // use HTTPS
	EsPathPrefix string `json:"esPathPrefix,omitempty"` // optional path prefix, e.g. "/es"
	EsSkipVerify bool   `json:"esSkipVerify,omitempty"` // insecureSkipVerify for self-signed certs
	// Redis Sentinel fields (only used when RedisMode == "sentinel")
	RedisMode        string `json:"redisMode,omitempty"`        // ""/"standalone"(default) | "sentinel"
	RedisMasterName  string `json:"redisMasterName,omitempty"`  // Sentinel primary group name, e.g. "mymaster"
	RedisSentinels   string `json:"redisSentinels,omitempty"`   // comma-separated sentinel host:port list
	SentinelUser     string `json:"sentinelUser,omitempty"`     // Sentinel ACL user (optional)
	SentinelPassword string `json:"sentinelPassword,omitempty"` // Sentinel requirepass (optional)
	// RedisKeySeparator splits keys into a folder tree in the Redis browser.
	// Defaults to ":" when empty; set to a character that never appears in
	// keys to disable grouping (flat list).
	RedisKeySeparator string `json:"redisKeySeparator,omitempty"`
	// SSH post-login script: commands to execute after successful login
	PostLoginScript string `json:"postLoginScript,omitempty"`
	// Post-login expect/send automation: interactive steps executed after login.
	PostLoginExpectSteps []PostLoginExpectStep `json:"postLoginExpectSteps,omitempty"`
	// SSH tunnel: reference to a saved SSH connection or a jump-chain ID.
	// When set, the connection goes through local port forwarding:
	//   127.0.0.1:auto-port → tunnel SSH → target Host:Port
	TunnelSSHConnID string `json:"tunnelSSHConnId,omitempty"`
	// Web (embedded browser tab) fields. The target URL lives in
	// the shared Host field (form label "URL"; optional: empty opens a blank
	// tab with a manual address bar). WebInsecureTLS skips verification of
	// self-signed appliance certificates. Proxy egress reuses
	// TunnelSSHConnID (the shared SSH tunnel field).
	WebInsecureTLS bool `json:"webInsecureTls,omitempty"`
	// Proxy: reference to a saved Proxy (see proxy.go). When set, the
	// first-hop TCP dial goes through this SOCKS5/HTTP proxy instead of
	// connecting directly.
	ProxyId string `json:"proxyId,omitempty"`
	// Proxy is the resolved runtime proxy for this connect attempt. Populated
	// by materializeProxy at connect time; never persisted.
	Proxy             *SocksProxy `json:"-"`
	TunnelSSHUser     string      `json:"tunnelSSHUser,omitempty"`
	TunnelSSHPassword string      `json:"tunnelSSHPassword,omitempty"`
	// TunnelTargetHost/Port preserve the pre-tunnel target for protocols that
	// validate the client-visible destination after Host/Port are rewritten to
	// the local forwarder. Runtime-only; never persisted or sent to the UI.
	TunnelTargetHost string `json:"-"`
	TunnelTargetPort int    `json:"-"`
	// SFTP max concurrent transfers (0 = unlimited)
	SftpMaxConcurrency int `json:"sftpMaxConcurrency,omitempty"`
	// FileTransferProto selects the file-transfer protocol used by the SSH
	// connection's companion file panel and "connect SFTP/SCP" actions:
	// "" / "sftp" (default) | "scp" — for hosts without an SFTP subsystem.
	FileTransferProto string `json:"fileTransferProto,omitempty"`
	// Initial terminal size reported by the frontend BEFORE the
	// SSH/local PTY is created. Without this the backend starts the
	// remote shell with the default 80x24 and Claude Code draws tables
	// at that width; by the time the frontend's fitAddon measures the
	// actual xterm cols and sends SessionResize, several lines are
	// already wrapped at 80 cols and the rest at the real cols — table
	// borders drift apart. 0/0 means "use default"; otherwise fed into
	// SetPendingSize before Connect so getInitialSize picks them up.
	InitialCols int `json:"initialCols,omitempty"`
	InitialRows int `json:"initialRows,omitempty"`
	// FTP-specific fields
	FtpEncryption string `json:"ftpEncryption,omitempty"` // "none"(default) | "auto" | "required"
	// FtpSkipVerify opts in to tls.Config.InsecureSkipVerify for FTPS connections.
	// Defaults to false (verify enabled). Off by default preserves backwards
	// compatibility for users today who rely on it for self-signed certs —
	// but the toggle now exists so the choice is explicit, and a one-shot
	// session-log warning fires on connect when it is enabled.
	FtpSkipVerify bool `json:"ftpSkipVerify,omitempty"`
	// VNC-specific fields (issue #95)
	// VncShared is forwarded to noVNC's RFB constructor as `shared`.
	// true (default) — the new client may connect alongside other clients.
	// false — the server will typically disconnect other clients on connect.
	VncShared          bool                `json:"vncShared,omitempty"`
	DesktopView        *DesktopView        `json:"desktopView,omitempty"`
	DesktopPreferences *DesktopPreferences `json:"desktopPreferences,omitempty"`
	// VncRepeaterID is forwarded to noVNC's RFB constructor as `repeaterID`.
	// Empty (default) — direct connection to the VNC server.
	// Non-empty — connect via an UltraVNC-compatible repeater using the given ID.
	VncRepeaterID string `json:"vncRepeaterID,omitempty"`

	VncClipboardEncoding string `json:"vncClipboardEncoding,omitempty"`
	// VncSecurity controls transport security negotiation for VNC (issue #2083):
	// "" / "auto" (default) negotiates TLS/VeNCrypt when offered and falls back
	// to standard RFB types; "tls" requires TLS via VeNCrypt; "none" disables TLS.
	VncSecurity string `json:"vncSecurity,omitempty"`
	// VncSkipVerify skips TLS certificate verification for VeNCrypt TLS/X509.
	VncSkipVerify bool `json:"vncSkipVerify,omitempty"`
	// VncAuthType constrains authentication negotiation: "" / "auto" (default),
	// "none", "vnc" (VNC password), or "plain" (username + password).
	VncAuthType string `json:"vncAuthType,omitempty"`
	// VncQuality is the noVNC JPEG quality level (0-9). Nil uses noVNC default (6).
	VncQuality *int `json:"vncQuality,omitempty"`
	// VncCompression is the noVNC compression level (0-9). Nil uses noVNC default (2).
	VncCompression *int `json:"vncCompression,omitempty"`
	// VncEncoding selects the preferred RFB encoding: "" / "auto" (default),
	// "tight", "zrle", "hextile", or "raw".
	VncEncoding string `json:"vncEncoding,omitempty"`
	// VncResizeSession forwards to noVNC's RFB.resizeSession option.
	VncResizeSession bool `json:"vncResizeSession,omitempty"`
	// SMB-specific fields
	SmbDomain string `json:"smbDomain,omitempty"`
	SmbShare  string `json:"smbShare,omitempty"`
	// S3-specific fields
	S3Region string `json:"s3Region,omitempty"`
	S3Bucket string `json:"s3Bucket,omitempty"`
	// S3URLStyle chooses URL addressing for S3 requests against a custom
	// endpoint. "" / "virtual" (default) uses virtual-hosted style
	// (https://bucket.endpoint/key) — required by Alibaba Cloud OSS,
	// Tencent COS and Huawei OBS; they reject path-style requests with
	// "SecondLevelDomainForbidden" (issue #452). "path" uses path-style
	// (https://endpoint/bucket/key) for AWS S3 and MinIO.
	S3URLStyle string `json:"s3UrlStyle,omitempty"`
	// Terminal character encoding for ssh/telnet, filename charset for ftp:
	// "" / "utf-8"(default) | "gbk" | "gb2312" | "gb18030" | "big5" | "shift-jis" | "euc-jp" | "euc-kr" | "latin-1"
	Encoding     string `json:"encoding,omitempty"`
	SendEncoding string `json:"sendEncoding,omitempty"`
	// TermType is the terminal type reported to the remote host (SSH
	// pty-req / telnet TTYPE / local TERM env). "" falls back to
	// DefaultTermType; see EffectiveTermType for the whitelist.
	TermType string `json:"termType,omitempty"`
	// FontFamily overrides the terminal font family for this connection.
	// Empty follows the global terminal font setting.
	FontFamily string `json:"fontFamily,omitempty"`
	// Terminal scene options for terminal-stream connections. Empty/zero
	// values mean defaults: fit the pane, Unicode 11 widths, shell input
	// assistance, normal shortcut routing, and the global clear mode.
	GridCols          int    `json:"gridCols,omitempty"`
	GridRows          int    `json:"gridRows,omitempty"`
	SymbolWidth       string `json:"symbolWidth,omitempty"`
	InputAssist       string `json:"inputAssist,omitempty"`
	ShortcutMode      string `json:"shortcutMode,omitempty"`
	BBSMode           string `json:"bbsMode,omitempty"`
	BBSKeepAlive      bool   `json:"bbsKeepAlive,omitempty"`
	ClearToScrollback *bool  `json:"clearToScrollback,omitempty"`
	// X11Forwarding enables SSH X11 forwarding (ssh -X semantics). Sends an
	// "x11-req" global request after RequestPty; accepts "x11" channels from
	// the server and bridges them to the local X server at $DISPLAY. If
	// $DISPLAY is unset, xauth is missing, or the local X server is
	// unreachable the connection still succeeds and a yellow warning is
	// emitted in the terminal (silent degradation). Trusted mode is used as
	// fallback when MIT-MAGIC-COOKIE-1 cannot be read from $XAUTHORITY.
	X11Forwarding bool `json:"x11Forwarding,omitempty"`
	// AgentForwarding exposes the local SSH agent to the remote SSH session
	// (the equivalent of OpenSSH's -A option). The private keys remain in the
	// local agent; only signing requests are forwarded.
	AgentForwarding bool `json:"agentForwarding,omitempty"`
	// SSHDiscoveryEnabled permits automatic directory and OS probes on extra
	// SSH channels. CLI-only devices may disconnect when a probe is attempted.
	SSHDiscoveryEnabled *bool `json:"sshDiscoveryEnabled,omitempty"`
	// SSHKeepAliveEnabled toggles the application-level SSH keepalive (a
	// send-only "keepalive@openssh.com" global request, one per interval).
	// nil / true keeps it on — the historical default. Some SSH servers
	// (confirmed: MikroTik RouterOS, issue #1696) tear down the whole
	// transport when they receive any global request instead of answering
	// with a request-failure message (RFC 4254 §5.4); disabling this leaves
	// only the OS-level TCP keepalive, which those servers accept.
	SSHKeepAliveEnabled *bool `json:"sshKeepAliveEnabled,omitempty"`
	// SSHKeepAliveInterval is the application-level keepalive cadence in
	// seconds. 0 (unset) falls back to DefaultSSHKeepAliveInterval; values
	// outside [MinSSHKeepAliveInterval, MaxSSHKeepAliveInterval] are clamped
	// (see EffectiveSSHKeepAliveInterval).
	SSHKeepAliveInterval int `json:"sshKeepAliveInterval,omitempty"`
	// Backspace key byte sequence for terminal-stream types (ssh/telnet/serial).
	// The frontend translates input in applyBackspaceKey. SSH also requests
	// the matching PTY VERASE for single-byte modes.
	// ""(default) | "del"(0x7F) | "bs"(0x08) | "vt220"(ESC[3~)
	BackspaceKey string `json:"backspaceKey,omitempty"`
	// Mosh-specific fields
	// MoshPort is the UDP port range passed to mosh-server's -p option
	// ("min:max" or a single port) for hosts behind firewalls that only
	// forward a fixed UDP range. Empty keeps mosh-server's default
	// (random high port).
	MoshPort string `json:"moshPort,omitempty"`
	// MoshLang is the locale passed to mosh-server's -l option
	// (LANG=<value>, e.g. "en_US.UTF-8"). mosh-server refuses to start when
	// the server's default locale is not UTF-8 (POSIX/C); this lets the user
	// pick one explicitly.
	MoshLang string `json:"moshLang,omitempty"`
	// Telnet-specific fields
	// TelnetNegotiationMode controls who initiates option negotiation.
	// "active" (default) — client sends WILL/DO after connect.
	// "passive" — client only responds to server negotiation.
	TelnetNegotiationMode string `json:"telnetNegotiationMode,omitempty"`
	// LocalEcho echoes typed characters locally when the remote side doesn't.
	LocalEcho bool `json:"localEcho,omitempty"`
	// TelnetSendMode: "character" (default) — each keystroke sent immediately.
	// "line" — buffer until Enter, send the whole line.
	TelnetSendMode string `json:"telnetSendMode,omitempty"`
	// NewlineMode: "cr" (default) — Enter sends \r. "crlf" — Enter sends \r\n.
	// "lf" — Enter sends \n and bare \n in device output is rendered as \r\n.
	NewlineMode string `json:"newlineMode,omitempty"`
	// WinRM-specific fields
	// WinRMUseHTTPS selects HTTPS transport. The default port follows the
	// scheme: 5985 for HTTP, 5986 for HTTPS.
	WinRMUseHTTPS bool `json:"winrmUseHttps,omitempty"`
	// WinRMSkipVerify disables TLS certificate verification for HTTPS.
	WinRMSkipVerify bool `json:"winrmSkipVerify,omitempty"`
	// WinRMAuthType selects the HTTP authentication mechanism for WinRM
	// password-based credential sources: "" / "ntlm" (default) | "basic".
	// Kerberos is selected through the shared AuthType ("kerberos"); Windows
	// domains for NTLM/Basic reuse RdpDomain.
	WinRMAuthType string `json:"winrmAuthType,omitempty"`
	// K8s-specific fields
	K8sConfigPath   string `json:"k8sConfigPath,omitempty"`   // File 模式：kubeconfig 文件路径
	K8sConfigInline string `json:"k8sConfigInline,omitempty"` // Inline 模式：kubeconfig YAML 全文（明文存储，同其他连接密码策略）
	K8sContext      string `json:"k8sContext,omitempty"`      // 选中的 context 名，为空则用 current-context
	K8sNamespace    string `json:"k8sNamespace,omitempty"`    // 默认 namespace，"" = all
	K8sInsecureTls  bool   `json:"k8sInsecureTls,omitempty"`  // 覆盖 kubeconfig 中的 insecure-skip-tls-verify
	// Container-specific fields
	ContainerTransport string `json:"containerTransport,omitempty"` // "ssh" | "local"
	ContainerSSHConnID string `json:"containerSSHConnId,omitempty"` // 引用的 SSH 连接（transport=ssh）
	ContainerRuntime   string `json:"containerRuntime,omitempty"`   // "docker" | "podman" | "nerdctl"
	// ContainerRunMode selects how the runtime CLI reaches the daemon:
	// "" / "user" (current user) or "sudo" (passwordless sudo, SSH or local
	// Linux). Kept as a string so more modes can be added later.
	ContainerRunMode string `json:"containerRunMode,omitempty"`
	// 容器文件会话（type=container-file）的目标容器 ID；容器连接走 config.ID
	// ContainerNamespace 仅 k8s 连接使用（目标 Pod 的资源 namespace）
	ContainerID        string `json:"containerId,omitempty"`
	ContainerNamespace string `json:"containerNamespace,omitempty"`
	// LogOnConnect, when true, tells the App layer to enable the
	// session output log automatically the first time this panel binds
	// a session. It has no effect on later reconnects — a manually
	// stopped log stays stopped for the life of the panel.
	LogOnConnect bool `json:"logOnConnect,omitempty"`
	// DetectedOS is the distro/vendor classification id the frontend writes
	// back after the first successful connect ("windows", "ubuntu", "cisco",
	// ...). Display-only: drives the per-OS brand icon in the sidebar tree and
	// start page. Never set by the user; a stale value self-corrects on the
	// next connect.
	DetectedOS string `json:"detectedOS,omitempty"`
	// X11Desktop fields. Used when Type == "x11-desktop".
	// This type carries its own SSH credentials (Host, Port, User,
	// AuthType, Password, KeyPath) and connects directly — it no
	// longer references a separate SSH connection. X11 forward is
	// forced on automatically (this type is meaningless without it).
	//   DesktopType — "gnome" | "kde" | "xfce" | "mate" | "cinnamon" |
	//                 "openbox" | "custom". Mapped to a built-in command or
	//                 to CustomCmd verbatim.
	//   CustomCmd   — only used when DesktopType == "custom". The string is
	//                 passed to sshd verbatim (so it goes through
	//                 /bin/sh -c on the remote).
	X11DesktopDesktopType string `json:"x11DesktopDesktopType,omitempty"`
	X11DesktopCustomCmd   string `json:"x11DesktopCustomCmd,omitempty"`
	// Saved-workspace fields. Used when Type == "workspace": the config is a
	// named, persisted workspace snapshot living in the connection tree.
	// Members hold only a ConnectionID reference — host credentials re-resolve
	// through the normal connection decryption path at connect time, so no
	// secret is ever duplicated here.
	WorkspaceMembers []SavedWorkspaceMember    `json:"workspaceMembers,omitempty"`
	WorkspaceLayout  *SavedWorkspaceLayoutNode `json:"workspaceLayout,omitempty"`
}

// SecurityOffersCredSSP reports whether the RDP client should offer CredSSP
// (NLA) during X.224 negotiation. RdpSecurityMode is the current control:
// "nla-prefer" and "nla" offer it; "tls" and "unencrypted" do not.
// Connections saved before the field existed fall back to the legacy
// RdpEnableNLA boolean.
func (c ConnectionConfig) SecurityOffersCredSSP() bool {
	switch c.RdpSecurityMode {
	case "nla-prefer", "nla":
		return true
	case "tls", "unencrypted": // unencrypted: the client never offers HYBRID anyway
		return false
	}
	return c.RdpEnableNLA
}

// DefaultTermType is the terminal type reported to remote hosts when the
// connection does not configure one (the pty-req terminal name for SSH, the
// TTYPE reply for telnet, and the TERM environment entry for local shells).
const DefaultTermType = "xterm-256color"

// DefaultColorTerm is the COLORTERM value advertised to local shells when the
// environment does not already set a non-empty one. xterm.js renders 24-bit
// SGR colors, and prompts/TUI tools (Terminator/VTE set the same value) only
// emit truecolor output when COLORTERM says the terminal supports it.
const DefaultColorTerm = "truecolor"

// ensureColorTermEnv appends COLORTERM=truecolor when env has no non-empty
// COLORTERM. Inherited non-empty values are kept; empty entries are dropped
// so they cannot shadow the injected value.
func ensureColorTermEnv(env []string) []string {
	cleaned := make([]string, 0, len(env)+1)
	hasColorTerm := false
	for _, kv := range env {
		if strings.HasPrefix(kv, "COLORTERM=") {
			if kv == "COLORTERM=" {
				continue
			}
			hasColorTerm = true
		}
		cleaned = append(cleaned, kv)
	}
	if !hasColorTerm {
		cleaned = append(cleaned, "COLORTERM="+DefaultColorTerm)
	}
	return cleaned
}

// supportedTermTypes whitelists the terminal names a connection may choose
// from. The value is sent verbatim to remote hosts (SSH pty-req, telnet
// TTYPE), so anything outside this set falls back to DefaultTermType instead
// of reaching the server's terminfo lookup.
var supportedTermTypes = map[string]bool{
	"xterm-256color": true,
	"xterm":          true,
	"vt100":          true,
	"vt220":          true,
	"vt320":          true,
	"ansi":           true,
	"linux":          true,
}

// EffectiveTermType maps the connection's terminal type to the value sent to
// the remote host: the configured value when supported, DefaultTermType
// otherwise (including for the empty/unset case).
func EffectiveTermType(cfgTermType string) string {
	if supportedTermTypes[cfgTermType] {
		return cfgTermType
	}
	return DefaultTermType
}

// SSH keepalive cadence for the per-connection setting (issue #1696). The
// application-level keepalive is one send-only "keepalive@openssh.com"
// global request per interval; see SSHKeepAliveEnabled for why it must be
// disableable per connection.
const (
	DefaultSSHKeepAliveInterval = 90 * time.Second
	MinSSHKeepAliveInterval     = 10 * time.Second
	MaxSSHKeepAliveInterval     = 60 * time.Minute
)

// SSHDiscoveryOn defaults to enabled for connections without a saved preference.
func (c ConnectionConfig) SSHDiscoveryOn() bool {
	return c.SSHDiscoveryEnabled == nil || *c.SSHDiscoveryEnabled
}

// SSHKeepAliveOn reports whether the application-level SSH keepalive should
// run for this connection. nil (old saved connections) means enabled — the
// historical behavior.
func (c ConnectionConfig) SSHKeepAliveOn() bool {
	return c.SSHKeepAliveEnabled == nil || *c.SSHKeepAliveEnabled
}

// EffectiveSSHKeepAliveInterval resolves the keepalive cadence: the default
// when unset, otherwise the configured seconds clamped into the accepted
// range so a typo can neither hot-loop the server nor silently idle out.
func (c ConnectionConfig) EffectiveSSHKeepAliveInterval() time.Duration {
	if c.SSHKeepAliveInterval <= 0 {
		return DefaultSSHKeepAliveInterval
	}
	d := time.Duration(c.SSHKeepAliveInterval) * time.Second
	return min(max(d, MinSSHKeepAliveInterval), MaxSSHKeepAliveInterval)
}

// sshKeepAliveCadence is the keepalive call-site convenience: the resolved
// interval, or 0 when the connection disables the application-level keepalive.
func sshKeepAliveCadence(c ConnectionConfig) time.Duration {
	if !c.SSHKeepAliveOn() {
		return 0
	}
	return c.EffectiveSSHKeepAliveInterval()
}

// ExplicitTermType returns the connection's terminal type only when the user
// explicitly chose a supported one, and "" otherwise. Local-shell sessions
// use this to keep their existing "never override inherited environment"
// behavior unless the user made an explicit per-connection choice.
func ExplicitTermType(cfgTermType string) string {
	if supportedTermTypes[cfgTermType] {
		return cfgTermType
	}
	return ""
}

// SavedWorkspaceMember is one terminal slot inside a saved workspace.
type SavedWorkspaceMember struct {
	// ID is the stable member identity; saved-layout leaves reference it.
	// The frontend reuses the source panel's id, so a re-save of the same
	// live workspace keeps ids stable.
	ID string `json:"id"`
	// ConnectionID references the saved host the member connects to; empty
	// for self-contained members (local/wsl terminals).
	ConnectionID string `json:"connectionId,omitempty"`
	// Type is the terminal panel kind (ssh/local/wsl/telnet/serial/...).
	Type string `json:"type"`
	// Title is the display title saved from the live panel.
	Title string `json:"title"`
	// ShellPath recreates local/wsl members (wsl://<distro> carries the distro).
	ShellPath string `json:"shellPath,omitempty"`
}

// SavedWorkspaceLayoutNode mirrors the frontend LayoutNode with the leaf
// panelId replaced by the stable member ID (runtime panel ids are ephemeral).
type SavedWorkspaceLayoutNode struct {
	Type      string                     `json:"type"` // "leaf" | "split"
	MemberID  string                     `json:"memberId,omitempty"`
	Direction string                     `json:"direction,omitempty"` // "horizontal" | "vertical"
	Children  []SavedWorkspaceLayoutNode `json:"children,omitempty"`
	Sizes     []float64                  `json:"sizes,omitempty"`
}

// ConnectionStoreData is the top-level structure persisted to connections.json.
type JumpChain struct {
	ID   string             `json:"id"`
	Name string             `json:"name"`
	Hops []ConnectionConfig `json:"hops"` // entry first, exit last
}

type ConnectionStoreData struct {
	JumpChains  []JumpChain        `json:"jumpChains,omitempty"`
	Groups      []ConnectionGroup  `json:"groups"`
	Connections []ConnectionConfig `json:"connections"`
}

type SessionInfo struct {
	ID     string        `json:"id"`
	Type   string        `json:"type"`
	Title  string        `json:"title"`
	Status SessionStatus `json:"status"`
	// ProxyAddr is the local WebSocket URL for VNC/SPICE sessions whose
	// client (noVNC / spice-html5) connects through the WebSocket↔TCP proxy.
	// Returned synchronously from CreateSession so the frontend can start
	// the RFB/SPICE client without racing the session:status event.
	ProxyAddr string `json:"proxyAddr,omitempty"`
}

type Session interface {
	ID() string
	Type() string
	Title() string
	Status() SessionStatus

	Connect(config ConnectionConfig) error
	Disconnect() error
	IsConnected() bool
	Resize(cols, rows int) error
	// SetPendingSize stashes cols/rows to be applied at Connect time, for
	// the deferred-start flow where the frontend mounts the xterm and
	// measures the real size AFTER CreateSession has already created the
	// session object but BEFORE SessionStart runs Connect.
	SetPendingSize(cols, rows int)

	Write(data []byte) error
	SetOnDataCallback(cb func([]byte))
	SetOnBinaryCallback(cb func([]byte))
	SetOnStatusChangeCallback(cb func(SessionStatus))
	SetZmodemMode(bool)
	EndZmodem([]byte)
	IsZmodemMode() bool
}

type baseSession struct {
	id               string
	sessionType      string
	title            string
	status           SessionStatus
	onDataCallback   func([]byte)
	onBinaryCallback func([]byte)
	onStatusCallback func(SessionStatus)
	// statusListeners are ADDITIONAL status observers (AddStatusListener),
	// fired after onStatusCallback. Cross-cutting concerns (the Android
	// foreground-keepalive counter) register here so they survive the App
	// layer re-registering onStatusCallback via SetOnStatusChangeCallback.
	statusListeners []func(SessionStatus)
	// dataTaps are ADDITIONAL data observers (AddDataTap), fired alongside the
	// single-slot onDataCallback without replacing it. Used by the MCP
	// foreground job tap to collect a typed command's output without disturbing
	// the frontend's own stream subscription.
	dataTaps []func([]byte)
	// statusTaps are REMOVABLE status observers (AddStatusTap); a short-lived
	// watcher (MCP foreground job EOF) detaches when its job ends, unlike
	// session-lifetime statusListeners. Guarded by s.mu.
	statusTaps       []func(SessionStatus)
	mu               sync.RWMutex
	pendingCols      int
	pendingRows      int
	zmodemMode       bool
	zmodemTimer      *time.Timer
	zmodemDeadline   time.Time
	zmodemGeneration uint64
	lastReadTime     atomic.Int64
	// outputLogWriter, if non-nil, receives a copy of every byte emitted
	// via emitData. It is set by the App layer and lives longer than any
	// single session — a reconnect re-uses the same underlying logger by
	// installing the same writer on the new session.
	outputLogWriter func([]byte)
	// logOnConnect mirrors ConnectionConfig.LogOnConnect so the App
	// layer can query it via AutoLogOnConnect() and decide whether to
	// enable the log the first time this session binds to a panel.
	logOnConnect   bool
	logSessionName string
	logHost        string
	// connectionProfileID is the saved connection profile id this session
	// belongs to; empty for ad-hoc terminals. Used as a stable scope for
	// per-connection decisions that must survive reconnects.
	connectionProfileID string
	// idleSignal is sent-to (non-blocking) every time RecordReadActivity
	// runs. waitIdle subscribes to this channel to avoid the busy-loop
	// that previously woke every 50ms; see F-017. idleSignalOnce makes
	// the channel lazy-allocated so we don't have to touch every
	// baseSession constructor.
	idleSignal     chan struct{}
	idleSignalOnce sync.Once
	// Async emit machinery (issue #1053). Terminal sessions call
	// startEmitLoop so emitData hands chunks to the emitLoop goroutine
	// instead of invoking the (synchronous) Wails event callback inline —
	// a cat of a binary file used to back-pressure the PTY readLoop
	// through the frontend and froze the whole app. Sessions that never
	// call startEmitLoop (zero-value test sessions, monitor JSON
	// consumers) keep the synchronous path. Guarded by emitMu.
	emitMu      sync.Mutex
	emitCond    *sync.Cond
	emitQueue   [][]byte
	emitDropped int
	emitClosing bool
	// emitOverflow marks degraded drop-oldest mode: set when the producer
	// blocked on a full queue past emitBlockWatchdog, cleared once the
	// queue fully drains. Guarded by emitMu.
	emitOverflow bool
	// emitQuit is closed (and emitCond broadcast) once by stopEmitLoop;
	// emitDone is closed by emitLoop when it has fully exited. nil until
	// startEmitLoop runs.
	emitQuit chan struct{}
	emitDone chan struct{}
	emitOnce sync.Once
	// Binary (zmodem) output coalescer — same shape as the data emit queue,
	// but lossless by design (no drop-oldest tier): a dropped binary chunk
	// breaks the zmodem byte stream (issue #1582). Backpressure instead comes
	// from the channel buffer, which backpressures the SSH readLoop and the
	// remote sender. Lazy-started by the first emitBinary; stopped (with a
	// final flush) from stopEmitLoop.
	binaryMu    sync.Mutex
	binaryOnce  sync.Once
	binaryQueue chan []byte
	binaryQuit  chan struct{}
	binaryDone  chan struct{}
}

const (
	// emitQueueCapacity bounds the pending chunk queue. When the consumer
	// (frontend) falls behind, the producer blocks first (flow control —
	// see queueEmit); the OLDEST chunks are dropped only after the
	// emitBlockWatchdog expires, mirroring Alacritty/WezTerm where fresher
	// output matters more than stale bytes. Losing stale `cat` output is
	// cosmetic, but losing bytes from a full-screen TUI (menuconfig, vim,
	// ...) desyncs the screen — so dropping is a last resort, not the norm.
	emitQueueCapacity = 64

	// binaryQueueChunks bounds the pending binary chunk queue. The producer
	// (readLoop) blocks when full, which backpressures the PTY/SSH channel
	// and pauses the remote sender — flow control, never byte loss. 512
	// chunks of up to 16 KB ≈ 8 MB, far more than a wedged frontend needs
	// before the transfer simply stalls.
	binaryQueueChunks = 512

	// binaryFlushMaxBytes caps a coalesced binary event. The frontend's
	// zmodem decoder appends each received chunk with
	// `push.apply(input_buffer, input)` (zmodem.js zsession.js), and apply
	// blows the JS engine's argument limit on very large arrays — a merged
	// event of several hundred KB crashes the transfer with "Maximum call
	// stack size exceeded". 64 KB keeps each event comfortably below that
	// limit while still cutting the event rate 4-8x versus one event per
	// 16 KB SSH read.
	binaryFlushMaxBytes = 64 * 1024
)

var (
	// emitFlushInterval coalesces high-frequency chunks into one IPC
	// event per window, cutting Wails emit count 10-100x under load.
	// Package-level var so tests can shorten it.
	emitFlushInterval = 16 * time.Millisecond
	// emitBlockWatchdog bounds how long queueEmit blocks the producer while
	// the queue is full. Blocking backpressures the PTY/SSH channel and
	// pauses the remote writer — the way a physical terminal applies flow
	// control — keeping the byte stream lossless for full-screen TUIs. If
	// the consumer stays wedged past the watchdog, the producer degrades
	// to drop-oldest so the readLoop and terminal input stay alive.
	// Package-level var so tests can shorten it.
	emitBlockWatchdog = 3 * time.Second
)

const (
	// emitStopWait bounds how long stopEmitLoop waits for the final
	// flush. If the consumer is wedged, disconnect must not hang on it.
	emitStopWait = 2 * time.Second
)

func (s *baseSession) ID() string            { return s.id }
func (s *baseSession) Type() string          { return s.sessionType }
func (s *baseSession) Title() string         { return s.title }
func (s *baseSession) Status() SessionStatus { s.mu.RLock(); defer s.mu.RUnlock(); return s.status }

func (s *baseSession) SetOnDataCallback(cb func([]byte)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.onDataCallback = cb
}

func (s *baseSession) SetOnStatusChangeCallback(cb func(SessionStatus)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.onStatusCallback = cb
}

// AddStatusListener registers an ADDITIONAL status observer. Unlike
// SetOnStatusChangeCallback (single slot, owned by the App layer and
// overwritten on re-register), listeners accumulate — used by cross-cutting
// concerns like the Android foreground-keepalive tracker that must survive
// the app layer re-registering its own callback.
func (s *baseSession) AddStatusListener(cb func(SessionStatus)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.statusListeners = append(s.statusListeners, cb)
}

// AddDataTap registers an additive data observer. Unlike the single-slot
// SetOnDataCallback (owned by the App layer and overwritten on re-register),
// taps accumulate and are fired alongside it, so a job tap never replaces the
// frontend's stream subscription. Returns an unsubscribe function.
func (s *baseSession) AddDataTap(cb func([]byte)) func() {
	s.mu.Lock()
	idx := len(s.dataTaps)
	for i, tap := range s.dataTaps {
		if tap == nil {
			idx = i
			break
		}
	}
	if idx == len(s.dataTaps) {
		s.dataTaps = append(s.dataTaps, cb)
	} else {
		s.dataTaps[idx] = cb
	}
	s.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			s.mu.Lock()
			s.dataTaps[idx] = nil
			s.mu.Unlock()
		})
	}
}

// AddStatusTap registers a removable observer with a stable slot. Removing
// one observer must never change the identity of another observer's slot.
func (s *baseSession) AddStatusTap(cb func(SessionStatus)) func() {
	s.mu.Lock()
	idx := len(s.statusTaps)
	for i, tap := range s.statusTaps {
		if tap == nil {
			idx = i
			break
		}
	}
	if idx == len(s.statusTaps) {
		s.statusTaps = append(s.statusTaps, cb)
	} else {
		s.statusTaps[idx] = cb
	}
	s.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			s.mu.Lock()
			s.statusTaps[idx] = nil
			s.mu.Unlock()
		})
	}
}

func (s *baseSession) setStatus(st SessionStatus) {
	s.mu.Lock()
	s.status = st
	cb := s.onStatusCallback
	listeners := make([]func(SessionStatus), len(s.statusListeners))
	copy(listeners, s.statusListeners)
	taps := make([]func(SessionStatus), len(s.statusTaps))
	copy(taps, s.statusTaps)
	s.mu.Unlock()
	if st == StatusDisconnected || st == StatusError {
		// Terminal output is over; flush anything still queued (e.g. the
		// disconnect notice emitted right before Disconnect) and release
		// the emitLoop goroutine. emitData falls back to the synchronous
		// path afterwards.
		s.stopEmitLoop()
	}
	if cb != nil {
		cb(st)
	}
	for _, l := range listeners {
		l(st)
	}
	for _, tap := range taps {
		if tap != nil {
			tap(st)
		}
	}
}

// startEmitLoop enables the async, bounded emit path for this session.
// Called by terminal session types from Connect. Idempotent.
func (s *baseSession) startEmitLoop() {
	s.emitOnce.Do(func() {
		s.emitQuit = make(chan struct{})
		s.emitDone = make(chan struct{})
		s.emitCond = sync.NewCond(&s.emitMu)
		go s.emitLoop()
	})
}

// stopEmitLoop shuts the emit loop down, flushing everything still queued
// so the tail of the output (e.g. a disconnect notice queued right before
// Disconnect) is never lost. After it returns, emitData falls back to the
// synchronous path. Safe to call multiple times and when never started.
func (s *baseSession) stopEmitLoop() {
	s.stopBinaryEmitLoop()
	s.emitMu.Lock()
	if s.emitQuit == nil || s.emitClosing {
		s.emitMu.Unlock()
		return
	}
	s.emitClosing = true
	s.emitMu.Unlock()
	close(s.emitQuit)
	s.emitCond.Broadcast()
	select {
	case <-s.emitDone:
	case <-time.After(emitStopWait):
		log.Writef("session %s: emitLoop did not exit within %s during stop", s.id, emitStopWait)
	}
}

func (s *baseSession) emitData(data []byte) {
	s.mu.RLock()
	w := s.outputLogWriter
	cb := s.onDataCallback
	taps := make([]func([]byte), len(s.dataTaps))
	copy(taps, s.dataTaps)
	s.mu.RUnlock()
	if w != nil {
		w(data)
	}
	for _, tap := range taps {
		if tap != nil {
			tap(data)
		}
	}
	if cb == nil {
		return
	}
	if s.queueEmit(data) {
		return
	}
	// Synchronous path: emit loop never started (zero-value sessions and
	// tests), already stopped, or a zmodem transfer is in progress — file
	// transfer bytes must never be dropped or delayed.
	cb(data)
}

// queueEmit hands data to the emit loop. Returns false when the caller must
// emit synchronously instead. Copies the bytes: readLoops reuse their read
// buffer across iterations.
//
// When the queue is full the producer blocks first (flow control): the PTY/
// SSH channel backpressures and the remote writer pauses, so no bytes are
// lost and full-screen TUIs stay in sync. Only when the block outlives
// emitBlockWatchdog — the consumer is wedged, not merely slow — does it
// degrade to drop-oldest, keeping the readLoop and terminal input alive.
// Degradation is sticky until the queue fully drains, so a long wedged
// period drops steadily instead of re-waiting the watchdog on every chunk.
func (s *baseSession) queueEmit(data []byte) bool {
	if s.IsZmodemMode() {
		return false
	}
	s.emitMu.Lock()
	defer s.emitMu.Unlock()
	if s.emitQuit == nil || s.emitClosing {
		return false
	}
	if len(s.emitQueue) >= emitQueueCapacity && !s.emitOverflow {
		watchdog := time.AfterFunc(emitBlockWatchdog, s.emitCond.Broadcast)
		defer watchdog.Stop()
		deadline := time.Now().Add(emitBlockWatchdog)
		for len(s.emitQueue) >= emitQueueCapacity && !s.emitClosing {
			if !time.Now().Before(deadline) {
				// Consumer wedged past the watchdog: degrade to
				// drop-oldest until the queue drains again.
				s.emitOverflow = true
				break
			}
			s.emitCond.Wait()
		}
	}
	for len(s.emitQueue) >= emitQueueCapacity {
		// Drop-oldest keeps the readLoop unblocked and the terminal
		// showing the freshest output. Reached only in degraded mode.
		s.emitQueue = s.emitQueue[1:]
		s.emitDropped++
	}
	if s.emitClosing {
		// stopEmitLoop broadcast while we waited: the queue has been
		// force-flushed, so hand this chunk to the synchronous path.
		return false
	}
	s.emitQueue = append(s.emitQueue, append([]byte(nil), data...))
	s.emitCond.Signal()
	return true
}

// drainEmitQueue returns all currently queued chunks under one lock.
func (s *baseSession) drainEmitQueue() [][]byte {
	s.emitMu.Lock()
	chunks := s.emitQueue
	s.emitQueue = nil
	// Queue fully drained: the consumer caught up, so return to lossless
	// flow-control mode on the next full queue.
	s.emitOverflow = false
	dropped := s.emitDropped
	s.emitDropped = 0
	s.emitMu.Unlock()
	// Wake any producer blocked in queueEmit on a full queue now that space
	// has freed. Without this the readLoop waits out the full
	// emitBlockWatchdog (3s) on EVERY queue-full episode — even when the
	// consumer drains promptly — turning a big burst (e.g. `dir`) into
	// "front half, then a ~3s freeze, then the rest". Broadcast is a no-op
	// when no producer is waiting, and drop-oldest (degraded) mode is
	// unaffected because it no longer blocks on the condition.
	s.emitCond.Broadcast()
	if dropped > 0 {
		log.Writef("session %s: emit queue overflow, dropped %d stale chunk(s)", s.id, dropped)
	}
	return chunks
}

// flushEmitChunks coalesces chunks into a single callback invocation so a
// flood of output costs one IPC event per flush window, not one per chunk.
func (s *baseSession) flushEmitChunks(chunks [][]byte) {
	s.mu.RLock()
	cb := s.onDataCallback
	s.mu.RUnlock()
	if cb == nil || len(chunks) == 0 {
		return
	}
	if len(chunks) == 1 {
		cb(chunks[0])
		return
	}
	total := 0
	for _, c := range chunks {
		total += len(c)
	}
	joined := make([]byte, 0, total)
	for _, c := range chunks {
		joined = append(joined, c...)
	}
	cb(joined)
}

func (s *baseSession) emitLoop() {
	defer close(s.emitDone)
	timer := time.NewTimer(time.Hour)
	if !timer.Stop() {
		<-timer.C
	}
	for {
		// Sleep until data arrives or shutdown is requested.
		s.emitMu.Lock()
		for len(s.emitQueue) == 0 && !s.emitClosing {
			s.emitCond.Wait()
		}
		s.emitMu.Unlock()

		for {
			// Batch window: give the producer a beat to accumulate more
			// chunks before flushing.
			timer.Reset(emitFlushInterval)
			select {
			case <-s.emitQuit:
				s.flushEmitChunks(s.drainEmitQueue())
				return
			case <-timer.C:
			}
			chunks := s.drainEmitQueue()
			if len(chunks) == 0 {
				break
			}
			s.flushEmitChunks(chunks)
		}
	}
}

// SetOutputLogWriter installs (or clears with nil) the sink that
// receives each byte emitted via emitData. Ownership of the underlying
// logger lives at the App layer so it can outlive any single session
// and survive reconnects.
func (s *baseSession) SetOutputLogWriter(w func([]byte)) {
	s.mu.Lock()
	s.outputLogWriter = w
	s.mu.Unlock()
}

// SetLogOnConnect records the per-connection auto-log preference so
// the App layer can read it via AutoLogOnConnect(). Each session type
// calls this from Connect based on ConnectionConfig.LogOnConnect.
func (s *baseSession) SetLogOnConnect(v bool) { s.logOnConnect = v }

// AutoLogOnConnect reports whether this session was created from a
// connection configured to start logging automatically.
func (s *baseSession) AutoLogOnConnect() bool { return s.logOnConnect }

// SetLogIdentity records the connection fields used by the session-log
// filename template. It is called before Connect, so auto-logging can use the
// original configured name and host even while the connection is starting.
func (s *baseSession) SetLogIdentity(name, host string) {
	s.mu.Lock()
	s.logSessionName = name
	s.logHost = host
	s.mu.Unlock()
}

func (s *baseSession) LogIdentity() (name, host string) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.logSessionName, s.logHost
}

// SetConnectionProfileID records the saved connection profile id this session
// belongs to. Empty for ad-hoc terminals. It is called before Connect.
func (s *baseSession) SetConnectionProfileID(id string) {
	s.mu.Lock()
	s.connectionProfileID = id
	s.mu.Unlock()
}

func (s *baseSession) ConnectionProfileID() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.connectionProfileID
}

func (s *baseSession) SetPendingSize(cols, rows int) {
	s.mu.Lock()
	s.pendingCols = cols
	s.pendingRows = rows
	s.mu.Unlock()
}

func (s *baseSession) GetPendingSize() (cols, rows int) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.pendingCols, s.pendingRows
}

func (s *baseSession) getInitialSize(defCols, defRows int) (int, int) {
	cols, rows := s.GetPendingSize()
	if cols <= 0 {
		cols = defCols
	}
	if rows <= 0 {
		rows = defRows
	}
	return cols, rows
}

func (s *baseSession) SetZmodemMode(v bool) {
	s.mu.Lock()
	s.setZmodemModeLocked(v)
	s.mu.Unlock()
}

// EndZmodem leaves binary mode and emits terminal bytes that followed the
// protocol's final handshake through the normal text-output path. Session
// types with an output decoder can override this method.
func (s *baseSession) EndZmodem(trailing []byte) {
	s.mu.Lock()
	s.setZmodemModeLocked(false)
	w := s.outputLogWriter
	cb := s.onDataCallback
	s.mu.Unlock()
	if w != nil && len(trailing) > 0 {
		w(trailing)
	}
	if cb != nil && len(trailing) > 0 {
		cb(trailing)
	}
}

// This is only a final safety net for an abandoned frontend transfer. Keep it
// longer than the frontend protocol watchdog so file-picker interaction is not
// mistaken for a stalled transfer.
var zmodemModeTimeout = 2 * time.Minute

func (s *baseSession) setZmodemModeLocked(v bool) {
	s.zmodemGeneration++
	s.zmodemMode = v
	if s.zmodemTimer != nil {
		s.zmodemTimer.Stop()
		s.zmodemTimer = nil
	}
	if !v {
		s.zmodemDeadline = time.Time{}
		return
	}
	generation := s.zmodemGeneration
	s.zmodemDeadline = time.Now().Add(zmodemModeTimeout)
	s.zmodemTimer = time.AfterFunc(zmodemModeTimeout, func() {
		s.mu.Lock()
		if s.zmodemMode && s.zmodemGeneration == generation {
			s.zmodemMode = false
			s.zmodemTimer = nil
			s.zmodemDeadline = time.Time{}
		}
		s.mu.Unlock()
	})
}

func (s *baseSession) IsZmodemMode() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.zmodemMode
}

func (s *baseSession) SetOnBinaryCallback(cb func([]byte)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.onBinaryCallback = cb
}

// emitBinary delivers binary (zmodem) output to the frontend. Chunks are
// coalesced over emitFlushInterval so a burst of SSH reads costs one IPC
// event per window instead of one per read: the zmodem byte stream is
// order-preserving under concatenation, so joining chunks is lossless, and
// the 10-100x lower event rate keeps the webview's script dispatch queue
// shallow instead of letting a fast transfer outpace the frontend. The
// event payload store's age-based drop that originally surfaced this as
// broken zmodem CRCs is fixed in wails v3.2.0, but the throttled event rate
// remains useful.
func (s *baseSession) emitBinary(data []byte) {
	s.mu.Lock()
	cb := s.onBinaryCallback
	if s.zmodemMode {
		s.setZmodemModeLocked(true)
	}
	s.mu.Unlock()
	if cb == nil {
		return
	}
	s.binaryOnce.Do(s.startBinaryEmitLoop)
	// Copy: the readLoop reuses its read buffer across iterations.
	chunk := append([]byte(nil), data...)
	select {
	case <-s.binaryQuit:
		// Loop is shutting down (session disconnecting): fall back to the
		// synchronous path so the tail is never lost.
		cb(data)
		return
	default:
	}
	select {
	case s.binaryQueue <- chunk:
	case <-s.binaryQuit:
		cb(data)
	}
}

// startBinaryEmitLoop lazily starts the binary coalescing loop. Called via
// sync.Once from emitBinary; guarded by binaryMu for the once-callback
// deadlock safety of concurrent first emitters.
func (s *baseSession) startBinaryEmitLoop() {
	s.binaryMu.Lock()
	defer s.binaryMu.Unlock()
	if s.binaryQueue != nil {
		return
	}
	s.binaryQueue = make(chan []byte, binaryQueueChunks)
	s.binaryQuit = make(chan struct{})
	s.binaryDone = make(chan struct{})
	go s.binaryEmitLoop()
}

// stopBinaryEmitLoop shuts the coalescing loop down, flushing everything
// still queued so the tail of a transfer (final zmodem frames) is never
// lost. Safe to call multiple times and when never started.
func (s *baseSession) stopBinaryEmitLoop() {
	s.binaryMu.Lock()
	if s.binaryQuit == nil {
		s.binaryMu.Unlock()
		return
	}
	select {
	case <-s.binaryQuit:
		s.binaryMu.Unlock()
		return
	default:
	}
	close(s.binaryQuit)
	s.binaryMu.Unlock()
	select {
	case <-s.binaryDone:
	case <-time.After(emitStopWait):
		log.Writef("session %s: binaryEmitLoop did not exit within %s during stop", s.id, emitStopWait)
	}
}

func (s *baseSession) binaryEmitLoop() {
	defer close(s.binaryDone)
	timer := time.NewTimer(time.Hour)
	if !timer.Stop() {
		<-timer.C
	}
	var pending [][]byte
	for {
		var first []byte
		select {
		case first = <-s.binaryQueue:
		case <-s.binaryQuit:
			// Shutting down: flush whatever is still queued so the tail of a
			// transfer (final zmodem frames) is never lost.
			s.drainBinaryQueue(&pending)
			s.flushBinaryChunks(pending)
			return
		}
		pending = pending[:0]
		pending = append(pending, first)
		pendingBytes := len(first)
		timer.Reset(emitFlushInterval)
	collect:
		for {
			select {
			case chunk := <-s.binaryQueue:
				pending = append(pending, chunk)
				pendingBytes += len(chunk)
				if pendingBytes >= binaryFlushMaxBytes {
					// Size cap reached before the window expired: flush now
					// so a single event never exceeds the JS engine's
					// push.apply argument limit.
					break collect
				}
			case <-timer.C:
				break collect
			case <-s.binaryQuit:
				// Shutting down mid-window: flush what has accumulated.
				s.drainBinaryQueue(&pending)
				break collect
			}
		}
		s.flushBinaryChunks(pending)
		pending = pending[:0]
		select {
		case <-s.binaryQuit:
			s.drainBinaryQueue(&pending)
			s.flushBinaryChunks(pending)
			return
		default:
		}
	}
}

// drainBinaryQueue moves every chunk that is already in the queue (non-
// blocking) into pending. Chunks that a producer is mid-send when the loop
// exits fall back to the synchronous path via the done channel.
func (s *baseSession) drainBinaryQueue(pending *[][]byte) {
	for {
		select {
		case chunk := <-s.binaryQueue:
			*pending = append(*pending, chunk)
		default:
			return
		}
	}
}

// flushBinaryChunks joins the coalesced chunks into callback invocations.
// The callback is looked up at flush time (SetOnBinaryCallback may have been
// re-registered after a reconnect). Events are split at binaryFlushMaxBytes:
// the frontend's zmodem decoder appends event bytes with push.apply, which
// blows the JS engine's argument limit on very large arrays, so no single
// event may exceed it — the shutdown drain in particular can accumulate far
// more than the collect-loop cap.
func (s *baseSession) flushBinaryChunks(pending [][]byte) {
	s.mu.RLock()
	cb := s.onBinaryCallback
	s.mu.RUnlock()
	if cb == nil || len(pending) == 0 {
		return
	}
	joined := make([]byte, 0, binaryFlushMaxBytes+16*1024)
	for _, c := range pending {
		if len(joined)+len(c) > binaryFlushMaxBytes && len(joined) > 0 {
			cb(joined)
			joined = make([]byte, 0, binaryFlushMaxBytes+16*1024)
		}
		joined = append(joined, c...)
	}
	if len(joined) > 0 {
		cb(joined)
	}
}

// looksLikeZmodemHeader reports whether data contains a ZMODEM frame header.
// A real header is ZPAD ZPAD ZDLE frame-type: `**` `\x18` `[A-C]`. The ZDLE
// (0x18) control byte is mandatory and effectively never appears in ordinary
// terminal output, so requiring it avoids false positives — e.g. vim rendering
// a file whose content contains `**` followed by a long hex string, which used
// to trip a looser heuristic and flip the session into binary mode, crashing
// the remote shell (issue #242).
func looksLikeZmodemHeader(data []byte) bool {
	for i := 0; i+3 < len(data); i++ {
		if data[i] == '*' && data[i+1] == '*' && data[i+2] == 0x18 &&
			data[i+3] >= 'A' && data[i+3] <= 'C' {
			return true
		}
	}
	return false
}

// RecordReadActivity updates the last-read timestamp for idle detection.
// Each session's readLoop should call this whenever data is received.
func (s *baseSession) RecordReadActivity() {
	s.lastReadTime.Store(time.Now().UnixNano())
	// Non-blocking signal to any waitIdle goroutine. A 1-slot buffer is
	// enough: waitIdle only cares that "something happened since the last
	// tick"; coalescing repeated signals is fine.
	ch, _ := s.idleSignalCh()
	select {
	case ch <- struct{}{}:
	default:
	}
}

// idleSignalCh returns the lazy-allocated idle signal channel.
func (s *baseSession) idleSignalCh() (chan struct{}, bool) {
	s.idleSignalOnce.Do(func() {
		s.idleSignal = make(chan struct{}, 1)
	})
	return s.idleSignal, true
}

// idleSince reports how long since the last read activity. Returns -1 if no
// read has ever been recorded. Used for disconnect diagnostics.
func (s *baseSession) idleSince() time.Duration {
	ns := s.lastReadTime.Load()
	if ns == 0 {
		return -1
	}
	return time.Since(time.Unix(0, ns))
}

// waitIdle blocks until no read activity has occurred for the given idle
// duration, or the overall timeout expires. It returns true on idle detection.
// Implemented with a 1-slot signal channel + idle timer instead of a 50ms
// busy loop; RecordReadActivity pushes to the channel so we only wake when
// there is something to check (F-017).
func (s *baseSession) waitIdle(timeout, idle time.Duration) bool {
	deadline := time.Now().Add(timeout)
	ch, _ := s.idleSignalCh()
	for {
		last := time.Unix(0, s.lastReadTime.Load())
		if !last.IsZero() && time.Since(last) >= idle {
			return true
		}
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return false
		}
		// Cap the inner wait so a stream of activity can't starve the
		// deadline check; idle granularity is the dominant signal.
		wait := idle
		if wait > remaining {
			wait = remaining
		}
		select {
		case <-ch:
			// Activity happened — re-check the timestamp on next loop.
		case <-time.After(wait):
			// Either we sat idle past `idle`, or the deadline is close;
			// fall through and let the timestamp check decide.
		}
	}
}

// RunPostLoginScript sends each non-empty line of script after the terminal
// output goes idle, and waits for idle between commands. Stops early if ctx
// is cancelled or isConnected returns false. Idle detection is best-effort:
// when the timeout expires without a quiet window (slow profile loading,
// continuous banner output, ...), the lines are still sent — PTY input is
// buffered and the shell consumes it once ready, which beats silently
// dropping the user's script.
func (s *baseSession) RunPostLoginScript(ctx context.Context, script string, send func([]byte), isConnected func() bool) {
	if strings.TrimSpace(script) == "" {
		return
	}
	// Wait for shell to finish initialization.
	if !s.waitIdle(postLoginInitTimeout, 300*time.Millisecond) {
		log.Writef("post-login: no idle window after %s, sending script anyway", postLoginInitTimeout)
	}
	lines := strings.Split(script, "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		select {
		case <-ctx.Done():
			return
		default:
		}
		if !isConnected() {
			return
		}
		send([]byte(line + "\r"))
		// Wait for command output to settle.
		if !s.waitIdle(postLoginStepTimeout, 300*time.Millisecond) {
			log.Writef("post-login: command output still active after %s, sending next line anyway", postLoginStepTimeout)
		}
	}
}

// Readiness timeouts for post-login script execution. Generous enough for
// slow PowerShell profile loads and first-run Defender scans.
const (
	postLoginInitTimeout = 10 * time.Second
	postLoginStepTimeout = 3 * time.Second
)

// splitShellArgs splits a command-line argument string on whitespace,
// treating double-quoted segments as single arguments (Windows command-line
// rules). Used to turn ConnectionConfig.ShellArgs into separate argv entries
// for spawn paths that take an argument slice instead of a command line.
func splitShellArgs(s string) []string {
	var args []string
	var cur strings.Builder
	inQuote := false
	hasArg := false
	for _, r := range s {
		switch {
		case r == '"':
			inQuote = !inQuote
			hasArg = true
		case r == ' ' || r == '\t':
			if inQuote {
				cur.WriteRune(r)
			} else if hasArg {
				args = append(args, cur.String())
				cur.Reset()
				hasArg = false
			}
		default:
			cur.WriteRune(r)
			hasArg = true
		}
	}
	if hasArg {
		args = append(args, cur.String())
	}
	return args
}
