//go:build fluidui && !server && !android

package main

import (
	"fmt"
	"image/color"
	"reflect"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
	"github.com/ys-ll/uniterm/backend/session"
)

func (n *NativeUI) closeModal() {
	n.captureShortcut = nil
	n.activeDialogID = ""
	n.replaceChildren("modal-host")
	if ret := n.modalReturn; ret != nil {
		n.modalReturn = nil
		ret()
	}
}

func (n *NativeUI) showModal(id, title, desc string, widthPx float64, body fluidui.Element, footer fluidui.Element) {
	n.modalReturn = nil
	n.closeModal()
	n.modalGeneration++
	n.activeDialogID = id

	contentID := id + "-content"
	footerID := id + "-footer"
	bodyEl := fluidui.FlexColumn(body).ID(contentID).Width(fluidui.Percent(100))
	children := []fluidui.Element{bodyEl}

	opts := fluidui.DialogOptions{ContentID: contentID}
	if footer.Widget != nil {
		footerEl := fluidui.FlexRow(footer).ID(footerID).Width(fluidui.Percent(100))
		children = append(children, footerEl)
		opts.FooterID = footerID
	}

	dlg := fluidui.NewDialog(fluidui.DialogProps{
		Title:       title,
		Description: desc,
		Options:     opts,
		Open:        true,
		OnOpenChange: func(open bool) {
			if !open {
				n.closeModal()
			}
		},
	}, children...).ID(id)
	if widthPx > 0 {
		dlg = dlg.Width(fluidui.Px(widthPx)).MaxWidth(fluidui.Px(widthPx))
	}

	n.replaceChildren("modal-host", dlg)
}

func (n *NativeUI) showConnectionFormDialog(edit *session.ConnectionConfig, defaultGroupID string) {
	isEdit := edit != nil && edit.ID != ""
	cfg := session.ConnectionConfig{
		Type:     "ssh",
		Port:     22,
		AuthType: "password",
	}
	if defaultGroupID != "" && defaultGroupID != "__ungrouped__" {
		g := defaultGroupID
		cfg.GroupId = &g
	}
	if edit != nil {
		cfg = *edit
	}
	original := cfg
	if cfg.Type == "" {
		cfg.Type = "ssh"
	}
	if cfg.AuthType == "" {
		cfg.AuthType = "password"
	}

	initGroup := connGroupID(cfg)
	if initGroup == "" {
		initGroup = "__none__"
	}
	initTunnel := cfg.TunnelSSHConnID
	if initTunnel == "" {
		initTunnel = "__none__"
	}
	initIdentity := cfg.IdentityId
	if initIdentity == "" {
		initIdentity = "__none__"
	}
	initProxy := cfg.ProxyId
	if initProxy == "" {
		initProxy = "__none__"
	}

	nameProp := fluidui.NewProperty(cfg.Name)
	kind := cfg.Type
	if kind == "container" {
		switch cfg.ContainerRuntime {
		case "podman", "nerdctl":
			kind = cfg.ContainerRuntime
		default:
			kind = "docker"
		}
	}
	if kind == "database" && cfg.DBType != "" {
		kind = cfg.DBType
	}
	if kind == "" {
		kind = "ssh"
	}

	hostProp := fluidui.NewProperty(cfg.Host)
	portProp := fluidui.NewProperty(strconv.Itoa(cfg.Port))
	userProp := fluidui.NewProperty(cfg.User)
	passProp := fluidui.NewProperty(cfg.Password)
	keyPathProp := fluidui.NewProperty(cfg.KeyPath)
	keyContentProp := fluidui.NewProperty(cfg.KeyContent)
	kerberosRealmProp := fluidui.NewProperty(cfg.KerberosRealm)
	totpSecretProp := fluidui.NewProperty(cfg.TOTPSecret)
	groupProp := fluidui.NewProperty(initGroup)
	tunnelProp := fluidui.NewProperty(initTunnel)
	identityProp := fluidui.NewProperty(initIdentity)
	proxyProp := fluidui.NewProperty(initProxy)
	dbNameProp := fluidui.NewProperty(cfg.DBName)
	dbParamsProp := fluidui.NewProperty(cfg.DBParams)
	remarkProp := fluidui.NewProperty(cfg.Remark)
	serialPortProp := fluidui.NewProperty(cfg.SerialPort)
	baudRateProp := fluidui.NewProperty(func() string {
		if cfg.SerialBaudRate > 0 {
			return strconv.Itoa(cfg.SerialBaudRate)
		}
		return "115200"
	}())
	serialDataBits := cfg.SerialDataBits
	if serialDataBits == 0 {
		serialDataBits = 8
	}
	serialStopBits := cfg.SerialStopBits
	if serialStopBits == 0 {
		serialStopBits = 1
	}
	serialParity := cfg.SerialParity
	if serialParity == "" {
		serialParity = "none"
	}

	// File / Local / SMB / S3 / K8s / Container / Redis / ES / RDP / VNC / FTP / WinRM / Telnet / Mosh / X11
	localDirProp := fluidui.NewProperty(cfg.LocalDir)
	cwdProp := fluidui.NewProperty(cfg.Cwd)
	shellPathProp := fluidui.NewProperty(cfg.ShellPath)
	shellArgsProp := fluidui.NewProperty(cfg.ShellArgs)
	smbDomainProp := fluidui.NewProperty(cfg.SmbDomain)
	smbShareProp := fluidui.NewProperty(cfg.SmbShare)
	s3RegionProp := fluidui.NewProperty(cfg.S3Region)
	s3BucketProp := fluidui.NewProperty(cfg.S3Bucket)
	s3UrlStyle := cfg.S3URLStyle
	if s3UrlStyle == "" {
		s3UrlStyle = "virtual"
	}
	kubePathProp := fluidui.NewProperty(cfg.K8sConfigPath)
	kubeInlineProp := fluidui.NewProperty(cfg.K8sConfigInline)
	kubeCtxProp := fluidui.NewProperty(cfg.K8sContext)
	kubeNsProp := fluidui.NewProperty(cfg.K8sNamespace)
	k8sSourceMode := "file"
	if cfg.K8sConfigInline != "" {
		k8sSourceMode = "inline"
	}
	containerTransport := cfg.ContainerTransport
	if containerTransport == "" {
		containerTransport = "ssh"
	}
	containerSSHConn := cfg.ContainerSSHConnID
	if containerSSHConn == "" {
		containerSSHConn = "__none__"
	}
	containerRunMode := cfg.ContainerRunMode
	if containerRunMode == "" {
		containerRunMode = "user"
	}
	redisMode := cfg.RedisMode
	if redisMode == "" {
		redisMode = "standalone"
	}
	redisMasterProp := fluidui.NewProperty(cfg.RedisMasterName)
	redisSentinelsProp := fluidui.NewProperty(cfg.RedisSentinels)
	sentinelUserProp := fluidui.NewProperty(cfg.SentinelUser)
	sentinelPassProp := fluidui.NewProperty(cfg.SentinelPassword)
	redisKeySepProp := fluidui.NewProperty(cfg.RedisKeySeparator)
	esUseSSL := cfg.EsUseSSL
	esSkipVerify := cfg.EsSkipVerify
	esPathPrefixProp := fluidui.NewProperty(cfg.EsPathPrefix)
	webInsecureTLS := cfg.WebInsecureTLS

	// Advanced SSH / Terminal / Protocol fields
	sshAlgoMode := "compatible"
	if cfg.SSHAlgorithms != nil && cfg.SSHAlgorithms.Mode != "" {
		sshAlgoMode = cfg.SSHAlgorithms.Mode
	}
	fileTransferProto := cfg.FileTransferProto
	if fileTransferProto == "" {
		fileTransferProto = "sftp"
	}
	sftpMaxConcProp := fluidui.NewProperty(func() string {
		if cfg.SftpMaxConcurrency > 0 {
			return strconv.Itoa(cfg.SftpMaxConcurrency)
		}
		return "5"
	}())
	agentForwarding := cfg.AgentForwarding
	sshDiscovery := cfg.SSHDiscoveryEnabled == nil || *cfg.SSHDiscoveryEnabled
	sshKeepAlive := cfg.SSHKeepAliveEnabled == nil || *cfg.SSHKeepAliveEnabled
	sshKeepAliveIntervalProp := fluidui.NewProperty(func() string {
		if cfg.SSHKeepAliveInterval > 0 {
			return strconv.Itoa(cfg.SSHKeepAliveInterval)
		}
		return "90"
	}())
	x11Forwarding := cfg.X11Forwarding
	x11DesktopType := cfg.X11DesktopDesktopType
	if x11DesktopType == "" {
		x11DesktopType = "gnome"
	}
	x11CustomCmdProp := fluidui.NewProperty(cfg.X11DesktopCustomCmd)

	// RDP / VNC / FTP / WinRM / Telnet / Mosh
	rdpDomainProp := fluidui.NewProperty(cfg.RdpDomain)
	rdpRes := "adaptive"
	rdpCustomWProp := fluidui.NewProperty("1280")
	rdpCustomHProp := fluidui.NewProperty("720")
	if cfg.RdpFixedWidth == -1 || cfg.RdpFixedHeight == -1 {
		rdpRes = "fullscreen"
	} else if cfg.RdpFixedWidth > 0 && cfg.RdpFixedHeight > 0 {
		key := fmt.Sprintf("%dx%d", cfg.RdpFixedWidth, cfg.RdpFixedHeight)
		switch key {
		case "1920x1080", "1600x900", "1440x900", "1366x768", "1280x800", "1280x720", "1024x768":
			rdpRes = key
		default:
			rdpRes = "custom"
			rdpCustomWProp.Set(strconv.Itoa(cfg.RdpFixedWidth))
			rdpCustomHProp.Set(strconv.Itoa(cfg.RdpFixedHeight))
		}
	}
	rdpAdminSession := cfg.RdpAdminSession
	rdpQuality := cfg.RdpQuality
	if rdpQuality == "" {
		rdpQuality = "high"
	}
	rdpSecurity := cfg.RdpSecurityMode
	if rdpSecurity == "" {
		rdpSecurity = "nla-prefer"
	}
	rdpKeyCapture := cfg.RdpKeyboardCapture == nil || *cfg.RdpKeyboardCapture
	vncShared := cfg.VncShared
	vncRepeaterProp := fluidui.NewProperty(cfg.VncRepeaterID)
	vncClipEnc := cfg.VncClipboardEncoding
	if vncClipEnc == "" {
		vncClipEnc = "auto"
	}
	ftpEnc := cfg.FtpEncryption
	if ftpEnc == "" {
		ftpEnc = "none"
	}
	ftpSkipVerify := cfg.FtpSkipVerify
	winrmAuthType := cfg.WinRMAuthType
	if winrmAuthType == "" {
		winrmAuthType = "ntlm"
	}
	winrmUseHTTPS := cfg.WinRMUseHTTPS
	winrmSkipVerify := cfg.WinRMSkipVerify
	telnetNegMode := cfg.TelnetNegotiationMode
	if telnetNegMode == "" {
		telnetNegMode = "active"
	}
	telnetSendMode := cfg.TelnetSendMode
	if telnetSendMode == "" {
		telnetSendMode = "character"
	}
	moshPortProp := fluidui.NewProperty(cfg.MoshPort)
	moshLangProp := fluidui.NewProperty(cfg.MoshLang)

	// Terminal group fields
	encoding := cfg.Encoding
	if encoding == "" {
		encoding = "utf-8"
	}
	termType := cfg.TermType
	if termType == "" {
		termType = "xterm-256color"
	}
	backspaceKey := cfg.BackspaceKey
	if backspaceKey == "" {
		backspaceKey = "bs"
	}
	localEcho := cfg.LocalEcho
	newlineMode := cfg.NewlineMode
	if newlineMode == "" {
		newlineMode = "cr"
	}
	postLoginScriptProp := fluidui.NewProperty(cfg.PostLoginScript)
	logOnConnect := cfg.LogOnConnect

	testResProp := fluidui.NewProperty("")
	sqlFilterProp := fluidui.NewProperty("")

	curType := kind
	curAuth := cfg.AuthType
	if curAuth == "" {
		curAuth = "password"
	}
	curColor := cfg.Color
	totpEnabled := cfg.TOTPEnabled
	advOpen := false
	sqlExpanded := false

	categories, sqlProtos := n.protocolCatalog()
	curCat := "terminal"
	for _, cat := range categories {
		for _, pr := range cat.protos {
			if pr.id == curType {
				curCat = cat.id
				if cat.id == "sql" && !pr.pinned {
					sqlExpanded = true
				}
				break
			}
		}
	}

	n.mu.RLock()
	groupOpts := []fluidui.SelectOption{{Value: "__none__", Label: n.T("conn.noGroup")}}
	for _, g := range n.groups {
		groupOpts = append(groupOpts, fluidui.SelectOption{Value: g.ID, Label: g.Name})
	}
	tunnelOpts := []fluidui.SelectOption{{Value: "__none__", Label: n.T("conn.tunnelPlaceholder")}}
	sshConnOpts := []fluidui.SelectOption{{Value: "__none__", Label: n.T("conn.colorNone")}}
	for _, c := range n.connections {
		if c.Type == "ssh" && c.ID != cfg.ID {
			lbl := fmt.Sprintf("%s (%s@%s:%d)", c.Name, c.User, c.Host, c.Port)
			tunnelOpts = append(tunnelOpts, fluidui.SelectOption{Value: c.ID, Label: lbl})
			sshConnOpts = append(sshConnOpts, fluidui.SelectOption{Value: c.ID, Label: lbl})
		}
	}
	n.mu.RUnlock()

	identityOpts := []fluidui.SelectOption{{Value: "__none__", Label: n.T("conn.colorNone")}}
	if idStore, err := n.app.LoadIdentities(); err == nil {
		for _, id := range idStore.Identities {
			identityOpts = append(identityOpts, fluidui.SelectOption{Value: id.ID, Label: fmt.Sprintf("%s (%s)", id.Name, id.Username)})
		}
	}
	proxyOpts := []fluidui.SelectOption{
		{Value: "__none__", Label: n.T("conn.proxyPlaceholder")},
		{Value: session.ProxyIDSystem, Label: n.T("conn.proxySystemOption")},
	}
	if pxStore, err := n.app.LoadProxies(); err == nil {
		for _, px := range pxStore.Proxies {
			proxyOpts = append(proxyOpts, fluidui.SelectOption{Value: px.ID, Label: px.Name})
		}
	}

	defaultPortForType := func(t string) string {
		switch t {
		case "ssh", "sftp", "scp", "mosh", "x11-desktop", "monitor":
			return "22"
		case "ftp":
			return "21"
		case "smb":
			return "445"
		case "telnet", "tcp":
			return "23"
		case "winrm":
			return "5985"
		case "rdp":
			return "3389"
		case "vnc", "spice":
			return "5900"
		case "mysql", "mariadb", "greatsql", "goldendb":
			return "3306"
		case "postgres", "greenplum", "opengauss", "gbase8c", "vastbase", "cloudberry":
			return "5432"
		case "sqlserver", "mssql":
			return "1433"
		case "oracle":
			return "1521"
		case "dm":
			return "5236"
		case "tidb":
			return "4000"
		case "oceanbase":
			return "2881"
		case "doris", "starrocks":
			return "9030"
		case "gbase8a":
			return "5258"
		case "gbase8s":
			return "9088"
		case "kingbase":
			return "54321"
		case "cockroachdb":
			return "26257"
		case "yugabytedb":
			return "5433"
		case "highgo":
			return "5866"
		case "rqlite":
			return "4001"
		case "clickhouse":
			return "9000"
		case "redis", "valkey":
			return "6379"
		case "mongodb":
			return "27017"
		case "elasticsearch", "opensearch":
			return "9200"
		default:
			return ""
		}
	}

	isSQLType := func(t string) bool {
		if strings.HasPrefix(t, "jdbc_") {
			return true
		}
		for _, pr := range sqlProtos {
			if pr.id == t {
				return true
			}
		}
		return false
	}

	readFields := func() session.ConnectionConfig {
		out := cfg
		if cfg.SSHAlgorithms != nil {
			v := *cfg.SSHAlgorithms
			out.SSHAlgorithms = &v
		}
		if out.ID == "" {
			out.ID = uuid.NewString()
		}
		out.Name = strings.TrimSpace(nameProp.Get())
		out.Type = curType
		if out.Type == "docker" || out.Type == "podman" || out.Type == "nerdctl" {
			out.ContainerRuntime = out.Type
			out.Type = "container"
		}
		if isSQLType(out.Type) {
			out.DBType = out.Type
			out.Type = "database"
		}
		out.Host = strings.TrimSpace(hostProp.Get())
		if pVal, err := strconv.Atoi(strings.TrimSpace(portProp.Get())); err == nil && pVal > 0 {
			out.Port = pVal
		}
		out.User = strings.TrimSpace(userProp.Get())
		out.Password = passProp.Get()
		out.KeyPath = strings.TrimSpace(keyPathProp.Get())
		out.KeyContent = keyContentProp.Get()
		out.KerberosRealm = strings.TrimSpace(kerberosRealmProp.Get())
		out.AuthType = curAuth
		out.TOTPEnabled = totpEnabled
		out.TOTPSecret = strings.TrimSpace(totpSecretProp.Get())
		out.Color = curColor
		if g := strings.TrimSpace(groupProp.Get()); g != "" && g != "__none__" {
			out.GroupId = &g
		} else {
			out.GroupId = nil
		}
		if t := strings.TrimSpace(tunnelProp.Get()); t != "" && t != "__none__" {
			out.TunnelSSHConnID = t
		} else {
			out.TunnelSSHConnID = ""
		}
		if idv := strings.TrimSpace(identityProp.Get()); idv != "" && idv != "__none__" {
			out.IdentityId = idv
		} else {
			out.IdentityId = ""
		}
		if pxv := strings.TrimSpace(proxyProp.Get()); pxv != "" && pxv != "__none__" {
			out.ProxyId = pxv
		} else {
			out.ProxyId = ""
		}
		out.DBName = strings.TrimSpace(dbNameProp.Get())
		out.DBParams = strings.TrimSpace(dbParamsProp.Get())
		out.Remark = strings.TrimSpace(remarkProp.Get())

		// Protocol-specific fields
		out.LocalDir = strings.TrimSpace(localDirProp.Get())
		out.Cwd = strings.TrimSpace(cwdProp.Get())
		out.ShellPath = strings.TrimSpace(shellPathProp.Get())
		out.ShellArgs = strings.TrimSpace(shellArgsProp.Get())
		out.SerialPort = strings.TrimSpace(serialPortProp.Get())
		if br, err := strconv.Atoi(strings.TrimSpace(baudRateProp.Get())); err == nil && br > 0 {
			out.SerialBaudRate = br
		}
		out.SerialDataBits = serialDataBits
		out.SerialStopBits = serialStopBits
		out.SerialParity = serialParity
		out.SmbDomain = strings.TrimSpace(smbDomainProp.Get())
		out.SmbShare = strings.TrimSpace(smbShareProp.Get())
		out.S3Region = strings.TrimSpace(s3RegionProp.Get())
		out.S3Bucket = strings.TrimSpace(s3BucketProp.Get())
		out.S3URLStyle = s3UrlStyle
		out.K8sConfigPath = strings.TrimSpace(kubePathProp.Get())
		out.K8sConfigInline = kubeInlineProp.Get()
		out.K8sContext = strings.TrimSpace(kubeCtxProp.Get())
		out.K8sNamespace = strings.TrimSpace(kubeNsProp.Get())
		out.ContainerTransport = containerTransport
		if containerSSHConn != "__none__" {
			out.ContainerSSHConnID = containerSSHConn
		} else {
			out.ContainerSSHConnID = ""
		}
		out.ContainerRunMode = containerRunMode
		out.RedisMode = redisMode
		out.RedisMasterName = strings.TrimSpace(redisMasterProp.Get())
		out.RedisSentinels = strings.TrimSpace(redisSentinelsProp.Get())
		out.SentinelUser = strings.TrimSpace(sentinelUserProp.Get())
		out.SentinelPassword = sentinelPassProp.Get()
		out.RedisKeySeparator = strings.TrimSpace(redisKeySepProp.Get())
		out.EsUseSSL = esUseSSL
		out.EsSkipVerify = esSkipVerify
		out.EsPathPrefix = strings.TrimSpace(esPathPrefixProp.Get())
		out.WebInsecureTLS = webInsecureTLS

		// Advanced SSH / Terminal / Protocol fields
		if sshAlgoMode != "compatible" {
			if out.SSHAlgorithms == nil {
				out.SSHAlgorithms = &session.SSHAlgoConfig{}
			}
			out.SSHAlgorithms.Mode = sshAlgoMode
		} else if out.SSHAlgorithms != nil {
			out.SSHAlgorithms.Mode = "compatible"
		}
		out.FileTransferProto = fileTransferProto
		if conc, err := strconv.Atoi(strings.TrimSpace(sftpMaxConcProp.Get())); err == nil && conc >= 0 {
			out.SftpMaxConcurrency = conc
		}
		out.AgentForwarding = agentForwarding
		disc := sshDiscovery
		out.SSHDiscoveryEnabled = &disc
		ka := sshKeepAlive
		out.SSHKeepAliveEnabled = &ka
		if kai, err := strconv.Atoi(strings.TrimSpace(sshKeepAliveIntervalProp.Get())); err == nil && kai > 0 {
			out.SSHKeepAliveInterval = kai
		}
		out.X11Forwarding = x11Forwarding
		out.X11DesktopDesktopType = x11DesktopType
		out.X11DesktopCustomCmd = strings.TrimSpace(x11CustomCmdProp.Get())
		out.RdpDomain = strings.TrimSpace(rdpDomainProp.Get())
		switch rdpRes {
		case "adaptive":
			out.RdpFixedWidth, out.RdpFixedHeight = -2, -2
		case "fullscreen":
			out.RdpFixedWidth, out.RdpFixedHeight = -1, -1
		case "custom":
			if w, err := strconv.Atoi(strings.TrimSpace(rdpCustomWProp.Get())); err == nil && w > 0 {
				out.RdpFixedWidth = w
			}
			if h, err := strconv.Atoi(strings.TrimSpace(rdpCustomHProp.Get())); err == nil && h > 0 {
				out.RdpFixedHeight = h
			}
		default:
			if parts := strings.Split(rdpRes, "x"); len(parts) == 2 {
				if w, err := strconv.Atoi(parts[0]); err == nil {
					out.RdpFixedWidth = w
				}
				if h, err := strconv.Atoi(parts[1]); err == nil {
					out.RdpFixedHeight = h
				}
			}
		}
		out.RdpAdminSession = rdpAdminSession
		out.RdpQuality = rdpQuality
		out.RdpSecurityMode = rdpSecurity
		rkc := rdpKeyCapture
		out.RdpKeyboardCapture = &rkc
		out.VncShared = vncShared
		out.VncRepeaterID = strings.TrimSpace(vncRepeaterProp.Get())
		out.VncClipboardEncoding = vncClipEnc
		out.FtpEncryption = ftpEnc
		out.FtpSkipVerify = ftpSkipVerify
		out.WinRMAuthType = winrmAuthType
		out.WinRMUseHTTPS = winrmUseHTTPS
		out.WinRMSkipVerify = winrmSkipVerify
		out.TelnetNegotiationMode = telnetNegMode
		out.TelnetSendMode = telnetSendMode
		out.MoshPort = strings.TrimSpace(moshPortProp.Get())
		out.MoshLang = strings.TrimSpace(moshLangProp.Get())
		out.Encoding = encoding
		out.TermType = termType
		out.BackspaceKey = backspaceKey
		out.LocalEcho = localEcho
		out.NewlineMode = newlineMode
		out.PostLoginScript = postLoginScriptProp.Get()
		out.LogOnConnect = logOnConnect

		if out.Name == "" {
			if out.Host != "" {
				out.Name = out.Host
			} else {
				out.Name = strings.ToUpper(curType)
			}
		}
		return out
	}

	// Compare against the displayed defaults, not zero values. An untouched
	// input must preserve omitted fields and unrelated protocol settings.
	initial := readFields()
	buildConfig := func() session.ConnectionConfig {
		c := readFields()
		if isEdit && curType == kind {
			base, draft, src := reflect.ValueOf(initial), reflect.ValueOf(&c).Elem(), reflect.ValueOf(original)
			for i := 0; i < draft.NumField(); i++ {
				if draft.Field(i).CanSet() && reflect.DeepEqual(draft.Field(i).Interface(), base.Field(i).Interface()) {
					draft.Field(i).Set(src.Field(i))
				}
			}
		}
		return c
	}
	saving := false
	validated := func() (session.ConnectionConfig, bool) {
		c := buildConfig()
		if saving {
			return c, false
		}
		reject := func(id, key string) (session.ConnectionConfig, bool) {
			testResProp.Set(n.T(key))
			_ = n.ui.Focus(id)
			return c, false
		}
		switch {
		case c.Type == "container" && containerTransport == "ssh" && c.ContainerSSHConnID == "":
			return reject("cf-ct-ssh", "conn.containerSSHRefRequired")
		case c.Type == "x11-desktop" && c.X11DesktopDesktopType == "custom" && strings.TrimSpace(c.X11DesktopCustomCmd) == "":
			return reject("cf-x11-cmd", "conn.x11DesktopCustomCmdRequired")
		case c.Type == "ssh" && strings.TrimSpace(c.Host) == "":
			return reject("cf-host", "conn.hostRequired")
		case c.Type == "database" && c.DBType == "sqlite" && strings.TrimSpace(c.Host) == "":
			return reject("cf-host", "db.sqlitePath")
		}
		if _, ok := n.ui.Lookup("cf-port"); ok {
			raw := strings.TrimSpace(portProp.Get())
			port, err := strconv.Atoi(raw)
			if raw != "" && (err != nil || port < 1 || port > 65535) && !(isEdit && raw == strconv.Itoa(original.Port)) {
				return reject("cf-port", "conn.port")
			}
		}
		if err := session.ValidateTOTPConfig(c); err != nil {
			testResProp.Set(err.Error())
			return c, false
		}
		return c, true
	}
	save := func(connect bool) {
		c, ok := validated()
		if !ok {
			return
		}
		saving = true
		dialog, _ := n.ui.Lookup("dlg-conn-form")
		go func() {
			err := n.upsertConnection(c)
			n.post(func() {
				saving = false
				current, _ := n.ui.Lookup("dlg-conn-form")
				if err != nil {
					testResProp.Set(err.Error())
					n.toast(n.T("common.save"), err.Error(), fluidui.Destructive)
					return
				}
				n.renderSidebar()
				if t := n.activeTab(); t != nil && t.Type == tabTypeStart {
					n.renderActiveTab()
				}
				if current != dialog {
					return
				}
				n.closeModal()
				if connect {
					n.openConnection(c)
				}
			})
		}()
	}

	tabColorSwatches := []struct {
		key string
		hex uint32
	}{
		{"red", 0xef4444},
		{"orange", 0xf97316},
		{"yellow", 0xeab308},
		{"green", 0x22c55e},
		{"cyan", 0x06b6d4},
		{"blue", 0x3b82f6},
		{"purple", 0xa855f7},
		{"pink", 0xec4899},
		{"brown", 0xb45309},
	}

	title := n.T("conn.newTitle")
	if isEdit {
		title = n.T("conn.editTitle")
	}

	var renderForm func()
	renderForm = func() {
		p := n.palette
		transparent := color.NRGBA{}

		// Helper for segmented radio bar (matching Element Plus el-radio-group)
		segmentedBar := func(prefix string, cur string, opts []struct{ id, label string }, onPick func(string)) fluidui.Element {
			var segEls []fluidui.Element
			for idx, o := range opts {
				opt := o
				act := cur == opt.id
				bg := p.BgBase
				fg := p.TextPrimary
				if act {
					bg = p.Accent
					fg = nrgba(0xffffff)
				}
				if idx > 0 {
					segEls = append(segEls, fluidui.FlexColumn().Width(fluidui.Px(1)).Height(fluidui.Px(32)).Background(fluidui.Solid(p.BorderSubtle)).NoShrink())
				}
				seg := clickable(
					fluidui.FlexRow(fluidui.Text(opt.label).FontSize(13).Weight(500).Color(fg)).
						ID(prefix+"-"+opt.id).MinWidth(fluidui.Px(56)).Height(fluidui.Px(32)).Padding(0, 14, 0, 14).Align(fluidui.AlignCenter).Justify(fluidui.JustifyCenter).Background(fluidui.Solid(bg)).NoShrink(),
					func() {
						onPick(opt.id)
						renderForm()
					},
				)
				if !act {
					seg = attachHoverReveal(seg, nil, p.BgBase, p.BgHover, false)
				}
				segEls = append(segEls, seg)
			}
			return fluidui.FlexRow(
				fluidui.FlexRow(segEls...).Radius(6).ClipContent(true).Border(1, fluidui.Solid(p.BorderSubtle)).NoShrink(),
			).Align(fluidui.AlignCenter).Grow(1)
		}

		// Helper for protocol tile (uses real brand SVG when available, else Lucide icon)
		buildProtoTile := func(pr protoItem) fluidui.Element {
			item := pr
			active := curType == item.id
			bg := transparent
			borderCol := p.BorderSubtle
			icCol := p.TextMuted
			txtCol := p.TextMuted
			if active {
				bg = p.Accent
				borderCol = p.Accent
				icCol = nrgba(0xffffff)
				txtCol = nrgba(0xffffff)
			}
			var icEl fluidui.Element
			if item.brandKey != "" {
				if bmp := brandIconBitmap(item.brandKey, icCol); bmp != nil {
					icEl = fluidui.Image(bmp).Width(fluidui.Px(18)).Height(fluidui.Px(18)).NoShrink()
				}
			}
			if icEl.Widget == nil {
				icEl = fluidui.NewIcon(item.icon, fluidui.IconOptions{Color: icCol}).Width(fluidui.Px(18)).Height(fluidui.Px(18)).NoShrink()
			}
			tile := clickable(
				fluidui.FlexColumn(
					icEl,
					fluidui.Text(item.label).FontSize(12).Weight(500).Color(txtCol),
				).ID("cf-proto-"+item.id).Gap(5).MinWidth(fluidui.Px(70)).Height(fluidui.Px(60)).Padding(0, 8, 0, 8).Align(fluidui.AlignCenter).Justify(fluidui.JustifyCenter).Radius(8).Background(fluidui.Solid(bg)).Border(1, fluidui.Solid(borderCol)).NoShrink(),
				func() {
					curType = item.id
					if dp := defaultPortForType(curType); dp != "" {
						portProp.Set(dp)
					}
					renderForm()
				},
			)
			if !active {
				tile = attachHoverReveal(tile, nil, transparent, p.BgHover, false)
			}
			return tile
		}

		// 1. Left Category Rail
		var catEls []fluidui.Element
		for _, cat := range categories {
			c := cat
			active := curCat == c.id
			bg := transparent
			icCol := p.TextMuted
			txtCol := p.TextMuted
			if active {
				bg = p.AccentSubtle
				icCol = p.Accent
				txtCol = p.Accent
			}
			inner := fluidui.FlexColumn(
				fluidui.NewIcon(c.icon, fluidui.IconOptions{Color: icCol}).Width(fluidui.Px(18)).Height(fluidui.Px(18)).NoShrink(),
				fluidui.Text(c.label).FontSize(12).Weight(500).Color(txtCol).Truncate(true),
			).Gap(5).Grow(1).Height(fluidui.Percent(100)).Align(fluidui.AlignCenter).Justify(fluidui.JustifyCenter)

			var itemContent []fluidui.Element
			if active {
				itemContent = append(itemContent, fluidui.FlexColumn().Width(fluidui.Px(3)).Height(fluidui.Percent(100)).Background(fluidui.Solid(p.Accent)).NoShrink())
			}
			itemContent = append(itemContent, inner)

			item := clickable(
				fluidui.FlexRow(itemContent...).ID("cf-cat-"+c.id).Width(fluidui.Px(96)).Height(fluidui.Px(62)).Align(fluidui.AlignCenter).Radius(8).ClipContent(true).Background(fluidui.Solid(bg)).NoShrink(),
				func() {
					curCat = c.id
					if len(c.protos) > 0 {
						curType = c.protos[0].id
						if dp := defaultPortForType(curType); dp != "" {
							portProp.Set(dp)
						}
					}
					renderForm()
				},
			)
			if !active {
				item = attachHoverReveal(item, nil, transparent, p.BgHover, false)
			}
			catEls = append(catEls, item)
		}
		leftRail := fluidui.FlexColumn(catEls...).Gap(4).Padding(0, 10, 0, 0).Width(fluidui.Px(106)).NoShrink()

		// 2. Top Protocol Tiles (with SQL pinned row + expandable filterable grid)
		var protoSection fluidui.Element
		if curCat == "sql" {
			var pinnedEls []fluidui.Element
			for _, pr := range sqlProtos {
				if pr.pinned {
					pinnedEls = append(pinnedEls, buildProtoTile(pr))
				}
			}
			moreIcon := lucide.ChevronDown
			moreLabel := n.T("common.more")
			if sqlExpanded {
				moreIcon = lucide.ChevronUp
				moreLabel = n.T("conn.fewerDbTypes")
			}
			moreBtn := clickable(
				fluidui.FlexColumn(
					fluidui.NewIcon(moreIcon, fluidui.IconOptions{Color: p.TextMuted}).Width(fluidui.Px(18)).Height(fluidui.Px(18)).NoShrink(),
					fluidui.Text(moreLabel).FontSize(12).Weight(500).Color(p.TextMuted),
				).ID("cf-sql-more").Gap(5).MinWidth(fluidui.Px(70)).Height(fluidui.Px(60)).Padding(0, 8, 0, 8).Align(fluidui.AlignCenter).Justify(fluidui.JustifyCenter).Radius(8).Background(fluidui.Solid(transparent)).Border(1, fluidui.Solid(p.BorderSubtle)).NoShrink(),
				func() {
					sqlExpanded = !sqlExpanded
					renderForm()
				},
			)
			moreBtn = attachHoverReveal(moreBtn, nil, transparent, p.BgHover, false)
			pinnedEls = append(pinnedEls, moreBtn)
			pinnedRow := fluidui.FlexRow(pinnedEls...).Wrap().Gap(6).Justify(fluidui.JustifyCenter).Width(fluidui.Percent(100)).NoShrink()

			if !sqlExpanded {
				protoSection = pinnedRow
			} else {
				q := strings.ToLower(strings.TrimSpace(sqlFilterProp.Get()))
				var extraEls []fluidui.Element
				for _, pr := range sqlProtos {
					if pr.pinned {
						continue
					}
					if q != "" && !strings.Contains(strings.ToLower(pr.label), q) && !strings.Contains(strings.ToLower(pr.id), q) {
						continue
					}
					extraEls = append(extraEls, buildProtoTile(pr))
				}
				filterInput := fluidui.Input().ID("cf-sql-filter").BindValue(sqlFilterProp).Placeholder(n.T("conn.searchDbTypes")).Width(fluidui.Percent(100)).Height(fluidui.Px(32)).OnChange(func(string) {
					renderForm()
				})
				protoSection = fluidui.FlexColumn(
					pinnedRow,
					filterInput,
					fluidui.FlexRow(extraEls...).Wrap().Gap(6).Width(fluidui.Percent(100)),
				).Gap(8).Width(fluidui.Percent(100)).NoShrink()
			}
		} else {
			var activeProtos []protoItem
			for _, cat := range categories {
				if cat.id == curCat {
					activeProtos = cat.protos
					break
				}
			}
			var protoEls []fluidui.Element
			for _, pr := range activeProtos {
				protoEls = append(protoEls, buildProtoTile(pr))
			}
			protoSection = fluidui.FlexRow(protoEls...).Wrap().Gap(6).Justify(fluidui.JustifyCenter).Width(fluidui.Percent(100)).NoShrink()
		}

		// Helper for aligned form rows: right-aligned 104px label + control
		formRow := func(label string, required bool, ctrl fluidui.Element) fluidui.Element {
			var lblParts []fluidui.Element
			if required {
				lblParts = append(lblParts, fluidui.Text("*").FontSize(13).Color(p.Error).NoShrink())
			}
			lblParts = append(lblParts, fluidui.Text(label).FontSize(13).Color(p.TextSecondary))
			lbl := fluidui.FlexRow(lblParts...).Gap(3).Width(fluidui.Px(104)).Justify(fluidui.JustifyEnd).Align(fluidui.AlignCenter).NoShrink()
			return fluidui.FlexRow(lbl, ctrl).Gap(12).Align(fluidui.AlignCenter).Width(fluidui.Percent(100)).NoShrink()
		}

		// Helper for bordered rounded group card inside 高级配置 (1:1 with original)
		advCard := func(cardTitle string, rows ...fluidui.Element) fluidui.Element {
			content := make([]fluidui.Element, 0, len(rows)+1)
			content = append(content, fluidui.Text(cardTitle).FontSize(13).Weight(500).Color(p.TextPrimary))
			content = append(content, rows...)
			return fluidui.FlexColumn(content...).
				Gap(10).
				Padding(14, 16, 14, 16).
				Radius(8).
				Border(1, fluidui.Solid(p.BorderSubtle)).
				Width(fluidui.Percent(100)).
				NoShrink()
		}

		var fields []fluidui.Element
		// Name + Group + Quick "+" Group
		fields = append(fields, formRow(n.T("conn.name"), false,
			fluidui.FlexRow(
				fluidui.Input().ID("cf-name").BindValue(nameProp).Placeholder(n.T("conn.namePlaceholder")).Grow(1).Height(fluidui.Px(34)),
				fluidui.NewSelect(fluidui.SelectProps{
					Value:    groupProp.Get(),
					Options:  groupOpts,
					OnChange: func(v string) { groupProp.Set(v) },
				}).ID("cf-group").Width(fluidui.Px(164)).Height(fluidui.Px(34)),
				iconBtn("cf-add-grp", lucide.Plus, 15, 34, p.TextSecondary, func() {
					var pos float64
					if w, ok := n.ui.Lookup("dlg-conn-form::scroll"); ok {
						pos = w.ScrollY
					}
					n.groupDialog(nil, func(g *session.ConnectionGroup) {
						if g != nil {
							groupOpts = append(groupOpts, fluidui.SelectOption{Value: g.ID, Label: g.Name})
							groupProp.Set(g.ID)
						}
						renderForm()
						if w, ok := n.ui.Lookup("dlg-conn-form::scroll"); ok {
							w.ScrollY = pos
						}
					})
				}).Border(1, fluidui.Solid(p.BorderSubtle)).Background(fluidui.Solid(transparent)),
			).Gap(8).Align(fluidui.AlignCenter).Grow(1),
		))

		isRedis := curType == "redis" || curType == "valkey"
		isES := curType == "elasticsearch" || curType == "opensearch"
		isSSHAlgo := curType == "ssh" || curType == "sftp" || curType == "scp" || curType == "mosh" || curType == "x11-desktop"
		isContainer := curType == "docker" || curType == "podman" || curType == "nerdctl"

		if isRedis {
			fields = append(fields, formRow(n.T("conn.redisMode"), false,
				segmentedBar("cf-redis-mode", redisMode, []struct{ id, label string }{
					{"standalone", n.T("conn.redisModeStandalone")},
					{"sentinel", n.T("conn.redisModeSentinel")},
				}, func(v string) { redisMode = v }),
			))
			if redisMode == "sentinel" {
				fields = append(fields,
					formRow(n.T("conn.redisMasterName"), true, fluidui.Input().ID("cf-redis-master").BindValue(redisMasterProp).Placeholder("mymaster").Grow(1).Height(fluidui.Px(34))),
					formRow(n.T("conn.redisSentinels"), true, fluidui.Input().ID("cf-redis-sentinels").BindValue(redisSentinelsProp).Placeholder("host1:26379,host2:26379").Grow(1).Height(fluidui.Px(34))),
				)
			}
		}

		// Protocol-specific Host / Port / Serial / K8s / Container / Local fields
		switch {
		case curType == "local":
			fields = append(fields, formRow(n.T("conn.shell"), false,
				fluidui.Input().ID("cf-shell").BindValue(shellPathProp).Placeholder("/bin/zsh").Grow(1).Height(fluidui.Px(34)),
			))
		case curType == "local-file":
			// Dual-pane local file browser uses start paths in Advanced Config
		case curType == "serial":
			fields = append(fields,
				formRow(n.T("serial.title"), true,
					fluidui.FlexRow(
						fluidui.Input().ID("cf-serial-port").BindValue(serialPortProp).Placeholder("/dev/ttyUSB0").Grow(1).Height(fluidui.Px(34)),
						fluidui.Text(n.T("serial.baudRate")).FontSize(12).Color(p.TextMuted).NoShrink(),
						fluidui.Input().ID("cf-baud").BindValue(baudRateProp).Placeholder("115200").Width(fluidui.Px(100)).Height(fluidui.Px(34)),
					).Gap(8).Align(fluidui.AlignCenter).Grow(1),
				),
				formRow(n.T("serial.dataBits"), false,
					fluidui.FlexRow(
						fluidui.NewSelect(fluidui.SelectProps{
							Value: strconv.Itoa(serialDataBits),
							Options: []fluidui.SelectOption{
								{Value: "5", Label: "5"}, {Value: "6", Label: "6"}, {Value: "7", Label: "7"}, {Value: "8", Label: "8"},
							},
							OnChange: func(v string) {
								if iv, err := strconv.Atoi(v); err == nil {
									serialDataBits = iv
								}
							},
						}).ID("cf-serial-databits").Width(fluidui.Px(84)).Height(fluidui.Px(34)),
						fluidui.Text(n.T("serial.stopBits")).FontSize(12).Color(p.TextMuted).NoShrink(),
						fluidui.NewSelect(fluidui.SelectProps{
							Value: strconv.FormatFloat(serialStopBits, 'f', -1, 64),
							Options: []fluidui.SelectOption{
								{Value: "1", Label: "1"}, {Value: "1.5", Label: "1.5"}, {Value: "2", Label: "2"},
							},
							OnChange: func(v string) {
								if fv, err := strconv.ParseFloat(v, 64); err == nil {
									serialStopBits = fv
								}
							},
						}).ID("cf-serial-stopbits").Width(fluidui.Px(84)).Height(fluidui.Px(34)),
						fluidui.Text(n.T("serial.parity")).FontSize(12).Color(p.TextMuted).NoShrink(),
						fluidui.NewSelect(fluidui.SelectProps{
							Value: serialParity,
							Options: []fluidui.SelectOption{
								{Value: "none", Label: "None"}, {Value: "odd", Label: "Odd"}, {Value: "even", Label: "Even"},
								{Value: "mark", Label: "Mark"}, {Value: "space", Label: "Space"},
							},
							OnChange: func(v string) { serialParity = v },
						}).ID("cf-serial-parity").Grow(1).Height(fluidui.Px(34)),
					).Gap(8).Align(fluidui.AlignCenter).Grow(1),
				),
			)
		case curType == "k8s":
			fields = append(fields,
				formRow(n.T("conn.k8sConfigSource"), false,
					segmentedBar("cf-k8s-src", k8sSourceMode, []struct{ id, label string }{
						{"inline", n.T("conn.k8sConfigSourceInline")},
						{"file", n.T("conn.k8sConfigSourceFile")},
					}, func(v string) { k8sSourceMode = v }),
				),
			)
			if k8sSourceMode == "inline" {
				fields = append(fields, formRow("Kubeconfig", false,
					fluidui.Textarea().ID("cf-kubeinline").BindValue(kubeInlineProp).Placeholder("apiVersion: v1\nkind: Config...").Grow(1).Height(fluidui.Px(80)),
				))
			} else {
				fields = append(fields, formRow(n.T("conn.k8sConfigPath"), false,
					fluidui.Input().ID("cf-kubeconfig").BindValue(kubePathProp).Placeholder("~/.kube/config").Grow(1).Height(fluidui.Px(34)),
				))
			}
			fields = append(fields,
				formRow("Context", false, fluidui.Input().ID("cf-kubectx").BindValue(kubeCtxProp).Placeholder("current-context").Grow(1).Height(fluidui.Px(34))),
				formRow(n.T("conn.k8sNamespace"), false, fluidui.Input().ID("cf-kubens").BindValue(kubeNsProp).Placeholder(n.T("conn.k8sShowAllNamespaces")).Grow(1).Height(fluidui.Px(34))),
			)
		case isContainer:
			fields = append(fields, formRow(n.T("conn.containerTransport"), false,
				segmentedBar("cf-ct-trans", containerTransport, []struct{ id, label string }{
					{"ssh", n.T("conn.transportSSH")},
					{"local", n.T("conn.transportLocal")},
				}, func(v string) { containerTransport = v }),
			))
			if containerTransport == "ssh" {
				fields = append(fields,
					formRow(n.T("conn.containerSSHRef"), true,
						fluidui.NewSelect(fluidui.SelectProps{
							Value:    containerSSHConn,
							Options:  sshConnOpts,
							OnChange: func(v string) { containerSSHConn = v },
						}).ID("cf-ct-ssh").Grow(1).Height(fluidui.Px(34)),
					),
					formRow(n.T("conn.containerRunMode"), false,
						fluidui.NewSelect(fluidui.SelectProps{
							Value: containerRunMode,
							Options: []fluidui.SelectOption{
								{Value: "user", Label: "user"},
								{Value: "sudo", Label: "sudo"},
							},
							OnChange: func(v string) { containerRunMode = v },
						}).ID("cf-ct-runmode").Grow(1).Height(fluidui.Px(34)),
					),
				)
			}
		case curType == "web":
			fields = append(fields,
				formRow("URL", false, fluidui.Input().ID("cf-host").BindValue(hostProp).Placeholder("https://...").Grow(1).Height(fluidui.Px(34))),
				formRow(n.T("conn.webInsecureTls"), false,
					fluidui.FlexRow(
						fluidui.NewSwitch(fluidui.SwitchProps{
							Checked:  webInsecureTLS,
							OnChange: func(v bool) { webInsecureTLS = v },
						}).ID("cf-web-insecure"),
					).Grow(1).Align(fluidui.AlignCenter),
				),
			)
		case curType == "s3":
			fields = append(fields,
				formRow("Endpoint", true, fluidui.Input().ID("cf-host").BindValue(hostProp).Placeholder("https://s3.amazonaws.com").Grow(1).Height(fluidui.Px(34))),
				formRow("Access Key", false, fluidui.Input().ID("cf-user").BindValue(userProp).Placeholder("Access Key ID").Grow(1).Height(fluidui.Px(34))),
				formRow("Secret Key", false, passwordInput("cf-pass", passProp).Grow(1).Height(fluidui.Px(34))),
				formRow(n.T("conn.s3Region"), true, fluidui.Input().ID("cf-s3-region").BindValue(s3RegionProp).Placeholder("us-east-1").Grow(1).Height(fluidui.Px(34))),
				formRow(n.T("conn.s3Bucket"), false, fluidui.Input().ID("cf-s3-bucket").BindValue(s3BucketProp).Placeholder("my-bucket").Grow(1).Height(fluidui.Px(34))),
				formRow(n.T("conn.s3UrlStyle"), false,
					fluidui.NewSelect(fluidui.SelectProps{
						Value: s3UrlStyle,
						Options: []fluidui.SelectOption{
							{Value: "virtual", Label: "Virtual-hosted (https://bucket.endpoint/key)"},
							{Value: "path", Label: "Path (https://endpoint/bucket/key)"},
						},
						OnChange: func(v string) { s3UrlStyle = v },
					}).ID("cf-s3-style").Grow(1).Height(fluidui.Px(34)),
				),
			)
		case curType == "webdav":
			fields = append(fields,
				formRow("URL", true, fluidui.Input().ID("cf-host").BindValue(hostProp).Placeholder("https://dav.example.com/dav/").Grow(1).Height(fluidui.Px(34))),
			)
		case curType == "sqlite":
			fields = append(fields, formRow(n.T("db.sqlitePath"), true, fluidui.FlexRow(
				fluidui.Input().ID("cf-host").BindValue(hostProp).Placeholder(".sqlite / .db").Grow(1).Height(fluidui.Px(34)),
				fluidui.NewButton(n.T("settings.browse"), fluidui.ButtonProps{Variant: fluidui.Secondary, OnClick: func() {
					if n.app.app == nil {
						return
					}
					go func() {
						path, err := n.app.OpenFileDialogFiltered(n.T("db.sqlitePath"), "SQLite", "*.sqlite;*.db;*.sqlite3")
						n.post(func() {
							if err != nil {
								testResProp.Set(err.Error())
							} else if path != "" {
								hostProp.Set(path)
							}
						})
					}()
				}}).ID("cf-sqlite-browse").Height(fluidui.Px(34)).NoShrink(),
			).Gap(8).Grow(1)))
		default:
			if !(isRedis && redisMode == "sentinel") {
				fields = append(fields, formRow(n.T("conn.host"), true,
					fluidui.FlexRow(
						fluidui.Input().ID("cf-host").BindValue(hostProp).Placeholder(n.T("conn.hostPlaceholder")).Grow(1).Height(fluidui.Px(34)),
						fluidui.Text(":").FontSize(14).Color(p.TextMuted).NoShrink(),
						fluidui.Input().ID("cf-port").BindValue(portProp).Placeholder("22").Width(fluidui.Px(104)).Height(fluidui.Px(34)),
					).Gap(8).Align(fluidui.AlignCenter).Grow(1),
				))
			}
		}

		// SSH / SFTP / SCP / Mosh / X11-Desktop 6-segment Auth bar + dynamic auth fields + TOTP
		if isSSHAlgo {
			authTabs := []struct{ id, label string }{
				{"identity", n.T("conn.identity")},
				{"password", n.T("conn.password")},
				{"key", n.T("conn.keyPath")},
				{"keyText", n.T("conn.keyText")},
				{"kerberos", n.T("conn.kerberos")},
				{"agent", n.T("conn.sshAgent")},
			}
			fields = append(fields, formRow(n.T("conn.authType"), false,
				segmentedBar("cf-auth", curAuth, authTabs, func(v string) { curAuth = v }),
			))

			switch curAuth {
			case "identity":
				fields = append(fields,
					formRow(n.T("conn.identityUserOverride"), false, fluidui.Input().ID("cf-user").BindValue(userProp).Placeholder(n.T("conn.identityUserOverrideHint")).Grow(1).Height(fluidui.Px(34))),
					formRow(n.T("conn.identity"), false,
						fluidui.NewSelect(fluidui.SelectProps{
							Value:    identityProp.Get(),
							Options:  identityOpts,
							OnChange: func(v string) { identityProp.Set(v) },
						}).ID("cf-identity").Grow(1).Height(fluidui.Px(34)),
					),
				)
			case "key":
				fields = append(fields,
					formRow(n.T("conn.user"), false, fluidui.Input().ID("cf-user").BindValue(userProp).Placeholder(n.T("conn.userPlaceholder")).Grow(1).Height(fluidui.Px(34))),
					formRow(n.T("conn.keyPath"), false, fluidui.Input().ID("cf-key").BindValue(keyPathProp).Placeholder(n.T("conn.keyPathPlaceholder")).Grow(1).Height(fluidui.Px(34))),
					formRow(n.T("conn.keyPassphrase"), false, passwordInput("cf-pass", passProp).Grow(1).Height(fluidui.Px(34))),
				)
			case "keyText":
				fields = append(fields,
					formRow(n.T("conn.user"), false, fluidui.Input().ID("cf-user").BindValue(userProp).Placeholder(n.T("conn.userPlaceholder")).Grow(1).Height(fluidui.Px(34))),
					formRow(n.T("conn.keyContent"), false, fluidui.Textarea().ID("cf-keytext").BindValue(keyContentProp).Placeholder(n.T("conn.keyContentPlaceholder")).Grow(1).Height(fluidui.Px(72))),
					formRow(n.T("conn.keyPassphrase"), false, passwordInput("cf-pass", passProp).Grow(1).Height(fluidui.Px(34))),
				)
			case "kerberos":
				fields = append(fields,
					formRow(n.T("conn.user"), false, fluidui.Input().ID("cf-user").BindValue(userProp).Placeholder(n.T("conn.userPlaceholder")).Grow(1).Height(fluidui.Px(34))),
					formRow(n.T("conn.kerberosRealm"), false, fluidui.Input().ID("cf-krb-realm").BindValue(kerberosRealmProp).Placeholder("EXAMPLE.COM").Grow(1).Height(fluidui.Px(34))),
				)
			case "agent":
				fields = append(fields,
					formRow(n.T("conn.user"), false, fluidui.Input().ID("cf-user").BindValue(userProp).Placeholder(n.T("conn.userPlaceholder")).Grow(1).Height(fluidui.Px(34))),
				)
			default: // password
				fields = append(fields,
					formRow(n.T("conn.user"), false, fluidui.Input().ID("cf-user").BindValue(userProp).Placeholder(n.T("conn.userPlaceholder")).Grow(1).Height(fluidui.Px(34))),
					formRow(n.T("conn.password"), false, passwordInput("cf-pass", passProp).Grow(1).Height(fluidui.Px(34))),
				)
			}

			if curAuth != "kerberos" {
				fields = append(fields, formRow(n.T("conn.totpEnabled"), false,
					fluidui.FlexRow(
						fluidui.NewSwitch(fluidui.SwitchProps{
							Checked: totpEnabled,
							OnChange: func(v bool) {
								totpEnabled = v
								renderForm()
							},
						}).ID("cf-totp-sw"),
					).Grow(1).Align(fluidui.AlignCenter),
				))
				if totpEnabled {
					fields = append(fields, formRow(n.T("conn.totpSecret"), true,
						passwordInput("cf-totp-secret", totpSecretProp).Grow(1).Height(fluidui.Px(34)),
					))
				}
			}
			if curType == "x11-desktop" {
				fields = append(fields, formRow(n.T("conn.x11DesktopDE"), true,
					fluidui.NewSelect(fluidui.SelectProps{
						Value: x11DesktopType,
						Options: []fluidui.SelectOption{
							{Value: "gnome", Label: "GNOME"},
							{Value: "kde", Label: "KDE"},
							{Value: "xfce", Label: "XFCE"},
							{Value: "mate", Label: "MATE"},
							{Value: "cinnamon", Label: "Cinnamon"},
							{Value: "openbox", Label: "Openbox"},
							{Value: "custom", Label: n.T("conn.x11DesktopDECustom")},
						},
						OnChange: func(v string) {
							x11DesktopType = v
							renderForm()
						},
					}).ID("cf-x11-de").Grow(1).Height(fluidui.Px(34)),
				))
				if x11DesktopType == "custom" {
					fields = append(fields, formRow(n.T("conn.x11DesktopCustomCmd"), true,
						fluidui.Input().ID("cf-x11-cmd").BindValue(x11CustomCmdProp).Grow(1).Height(fluidui.Px(34)),
					))
				}
			}
		} else if curType != "local" && curType != "local-file" && curType != "serial" && curType != "k8s" && curType != "web" && curType != "sqlite" && curType != "tcp" && curType != "s3" && !isContainer {
			// DB / Remote Desktop / FTP / SMB / WebDAV / Telnet / WinRM credentials (1:1 supportsIdentityAuth)
			if curType != "rqlite" {
				authTabs := []struct{ id, label string }{
					{"identity", n.T("conn.identity")},
					{"password", n.T("conn.password")},
				}
				if curType == "winrm" {
					authTabs = append(authTabs, struct{ id, label string }{"kerberos", n.T("conn.kerberos")})
				}
				if isES {
					authTabs = append(authTabs, struct{ id, label string }{"apikey", n.T("conn.esAuthApiKey")})
				}
				if curAuth != "identity" && curAuth != "password" && !(curType == "winrm" && curAuth == "kerberos") && !(isES && curAuth == "apikey") {
					curAuth = "password"
				}
				fields = append(fields, formRow(n.T("conn.authType"), false,
					segmentedBar("cf-auth", curAuth, authTabs, func(v string) { curAuth = v }),
				))
			}

			if curAuth == "identity" && curType != "rqlite" {
				if curType != "spice" {
					fields = append(fields, formRow(n.T("conn.identityUserOverride"), false,
						fluidui.Input().ID("cf-user").BindValue(userProp).Placeholder(n.T("conn.identityUserOverrideHint")).Grow(1).Height(fluidui.Px(34)),
					))
				}
				fields = append(fields, formRow(n.T("conn.identity"), false,
					fluidui.NewSelect(fluidui.SelectProps{
						Value:    identityProp.Get(),
						Options:  identityOpts,
						OnChange: func(v string) { identityProp.Set(v) },
					}).ID("cf-identity").Grow(1).Height(fluidui.Px(34)),
				))
			} else if curType == "winrm" && curAuth == "kerberos" {
				fields = append(fields, formRow(n.T("conn.kerberosRealm"), false,
					fluidui.Input().ID("cf-krb-realm").BindValue(kerberosRealmProp).Placeholder("EXAMPLE.COM").Grow(1).Height(fluidui.Px(34)),
				))
			} else if isES && curAuth == "apikey" {
				fields = append(fields, formRow(n.T("conn.esApiKey"), false,
					passwordInput("cf-pass", passProp).Grow(1).Height(fluidui.Px(34)),
				))
			} else {
				if curType != "spice" && curType != "rqlite" {
					fields = append(fields, formRow(n.T("conn.user"), false, fluidui.Input().ID("cf-user").BindValue(userProp).Placeholder(n.T("conn.userPlaceholder")).Grow(1).Height(fluidui.Px(34))))
				}
				if curType != "rqlite" {
					fields = append(fields, formRow(n.T("conn.password"), false, passwordInput("cf-pass", passProp).Grow(1).Height(fluidui.Px(34))))
				}
			}

			if (curCat == "sql" && curType != "rqlite") || curType == "mongodb" {
				dbLbl := n.T("db.database")
				dbReq := curType == "postgres" || curType == "kingbase" || curType == "opengauss" || curType == "oracle"
				dbPh := "default"
				if curType == "oracle" {
					dbLbl = n.T("db.serviceName")
					dbPh = "ORCL"
				}
				fields = append(fields, formRow(dbLbl, dbReq,
					fluidui.Input().ID("cf-dbname").BindValue(dbNameProp).Placeholder(dbPh).Grow(1).Height(fluidui.Px(34)),
				))
			}
			if curType == "smb" {
				fields = append(fields,
					formRow(n.T("conn.smbDomain"), true, fluidui.Input().ID("cf-smb-domain").BindValue(smbDomainProp).Placeholder("WORKGROUP").Grow(1).Height(fluidui.Px(34))),
					formRow(n.T("conn.smbShare"), false, fluidui.Input().ID("cf-smb-share").BindValue(smbShareProp).Placeholder("Share name").Grow(1).Height(fluidui.Px(34))),
				)
			}
			if isES {
				fields = append(fields, formRow(n.T("conn.esUseSsl"), false,
					fluidui.FlexRow(
						fluidui.NewSwitch(fluidui.SwitchProps{
							Checked: esUseSSL,
							OnChange: func(v bool) {
								esUseSSL = v
								renderForm()
							},
						}).ID("cf-es-ssl"),
					).Grow(1).Align(fluidui.AlignCenter),
				))
				if esUseSSL {
					fields = append(fields, formRow(n.T("conn.esSkipVerify"), false,
						fluidui.FlexRow(
							fluidui.NewSwitch(fluidui.SwitchProps{
								Checked:  esSkipVerify,
								OnChange: func(v bool) { esSkipVerify = v },
							}).ID("cf-es-skip"),
							fluidui.Text(n.T("conn.esSkipVerifyHint")).FontSize(12).Color(p.TextMuted),
						).Gap(8).Grow(1).Align(fluidui.AlignCenter),
					))
				}
			}
			if isRedis && redisMode == "sentinel" {
				fields = append(fields,
					formRow(n.T("conn.sentinelUser"), false, fluidui.Input().ID("cf-sent-user").BindValue(sentinelUserProp).Grow(1).Height(fluidui.Px(34))),
					formRow(n.T("conn.sentinelPassword"), false, passwordInput("cf-sent-pass", sentinelPassProp).Grow(1).Height(fluidui.Px(34))),
				)
			}
		}

		// Remark textarea
		fields = append(fields, formRow(n.T("conn.remark"), false,
			fluidui.Textarea().ID("cf-remark").BindValue(remarkProp).Grow(1).Height(fluidui.Px(68)),
		))

		// Tab Color swatches (不设置 + 9 rounded squares)
		var colorEls []fluidui.Element
		noneBtn := clickable(
			fluidui.FlexRow(fluidui.Text(n.T("conn.colorNone")).FontSize(12).Color(func() color.NRGBA {
				if curColor == "" {
					return p.Accent
				}
				return p.TextSecondary
			}())).ID("cf-col-none").Height(fluidui.Px(28)).Padding(0, 12, 0, 12).Align(fluidui.AlignCenter).Justify(fluidui.JustifyCenter).Radius(6).Background(fluidui.Solid(transparent)).NoShrink(),
			func() {
				curColor = ""
				renderForm()
			},
		)
		if curColor == "" {
			noneBtn = noneBtn.Border(1, fluidui.Solid(p.Accent))
		} else {
			noneBtn = noneBtn.Border(1, fluidui.Solid(p.BorderSubtle))
		}
		colorEls = append(colorEls, noneBtn)
		for _, sw := range tabColorSwatches {
			s := sw
			sq := clickable(
				fluidui.FlexRow().ID("cf-col-"+s.key).Width(fluidui.Px(28)).Height(fluidui.Px(28)).Radius(6).Background(fluidui.Solid(nrgba(s.hex))).NoShrink(),
				func() {
					curColor = s.key
					renderForm()
				},
			)
			if curColor == s.key {
				sq = sq.Border(2, fluidui.Solid(p.TextPrimary))
			}
			colorEls = append(colorEls, sq)
		}
		fields = append(fields, formRow(n.T("conn.tabColor"), false,
			fluidui.FlexRow(colorEls...).Wrap().Gap(6).Align(fluidui.AlignCenter).Grow(1),
		))

		// Collapsible "> 高级配置" with 1:1 bordered group cards (协议参数 / 终端 / 网络)
		advChev := lucide.ChevronRight
		if advOpen {
			advChev = lucide.ChevronDown
		}
		fields = append(fields, clickable(
			fluidui.FlexRow(
				fluidui.NewIcon(advChev, fluidui.IconOptions{Color: p.TextSecondary}).Width(fluidui.Px(14)).Height(fluidui.Px(14)).NoShrink(),
				fluidui.Text(n.T("conn.advanced")).FontSize(13).Weight(500).Color(p.TextSecondary),
			).ID("cf-adv-toggle").Gap(6).Padding(6, 0, 2, 0).Align(fluidui.AlignCenter).NoShrink(),
			func() {
				advOpen = !advOpen
				renderForm()
			},
		))
		if advOpen {
			// Card 1: 协议参数 (exact 1:1 with ConnectionForm.vue advGroupProtocol)
			var protoAdvRows []fluidui.Element
			if curType == "local" {
				protoAdvRows = append(protoAdvRows,
					formRow(n.T("conn.shellArgs"), false, fluidui.Input().ID("cf-shell-args").BindValue(shellArgsProp).Grow(1).Height(fluidui.Px(34))),
					formRow(n.T("conn.workingDir"), false, fluidui.Input().ID("cf-cwd").BindValue(cwdProp).Grow(1).Height(fluidui.Px(34))),
				)
			}
			// hasFileStartPaths matches ConnectionForm.vue:1579 exactly (excludes ssh, includes container)
			hasFileStart := curType == "sftp" || curType == "scp" || curType == "ftp" || curType == "smb" || curType == "s3" || curType == "webdav" || curType == "local-file" || isContainer
			if hasFileStart {
				protoAdvRows = append(protoAdvRows,
					formRow(n.T("conn.localStartPath"), false, fluidui.Input().ID("cf-local-dir").BindValue(localDirProp).Placeholder(n.T("conn.localStartPathPlaceholder")).Grow(1).Height(fluidui.Px(34))),
					formRow(n.T("conn.remoteStartPath"), false, fluidui.Input().ID("cf-remote-dir").BindValue(cwdProp).Placeholder(n.T("conn.remoteStartPathPlaceholder")).Grow(1).Height(fluidui.Px(34))),
				)
			}
			if isSSHAlgo {
				protoAdvRows = append(protoAdvRows, formRow(n.T("conn.sshAlgoMode"), false,
					segmentedBar("cf-ssh-algo", sshAlgoMode, []struct{ id, label string }{
						{"compatible", n.T("conn.sshAlgoModeCompatible")},
						{"secure", n.T("conn.sshAlgoModeSecure")},
						{"custom", n.T("conn.sshAlgoModeCustom")},
					}, func(v string) { sshAlgoMode = v }),
				))
			}
			if curType == "ssh" {
				protoAdvRows = append(protoAdvRows,
					formRow(n.T("conn.agentForwarding"), false,
						fluidui.FlexRow(
							fluidui.NewSwitch(fluidui.SwitchProps{Checked: agentForwarding, OnChange: func(v bool) { agentForwarding = v }}).ID("cf-agent-fwd"),
							fluidui.Text(n.T("conn.agentForwardingDesc")).FontSize(12).Color(p.TextMuted).Truncate(true).Grow(1),
						).Gap(8).Grow(1).Align(fluidui.AlignCenter),
					),
					formRow(n.T("conn.sshDiscovery"), false,
						fluidui.FlexRow(
							fluidui.NewSwitch(fluidui.SwitchProps{Checked: sshDiscovery, OnChange: func(v bool) { sshDiscovery = v }}).ID("cf-ssh-disc"),
							fluidui.Text(n.T("conn.sshDiscoveryDesc")).FontSize(12).Color(p.TextMuted).Truncate(true).Grow(1),
						).Gap(8).Grow(1).Align(fluidui.AlignCenter),
					),
					formRow(n.T("conn.sshKeepAlive"), false,
						func() fluidui.Element {
							kaRow := []fluidui.Element{
								fluidui.NewSwitch(fluidui.SwitchProps{
									Checked: sshKeepAlive,
									OnChange: func(v bool) {
										sshKeepAlive = v
										renderForm()
									},
								}).ID("cf-ssh-ka"),
							}
							if sshKeepAlive {
								kaRow = append(kaRow,
									fluidui.Text(n.T("conn.sshKeepAliveInterval")+" (s)").FontSize(12).Color(p.TextSecondary).NoShrink(),
									fluidui.Input().ID("cf-ssh-ka-int").BindValue(sshKeepAliveIntervalProp).Placeholder("90").Width(fluidui.Px(90)).Height(fluidui.Px(32)),
								)
							}
							return fluidui.FlexRow(kaRow...).Gap(10).Align(fluidui.AlignCenter).Grow(1)
						}(),
					),
					formRow(n.T("conn.x11Forwarding"), false,
						fluidui.FlexRow(fluidui.NewSwitch(fluidui.SwitchProps{Checked: x11Forwarding, OnChange: func(v bool) { x11Forwarding = v }}).ID("cf-x11-fwd")).Grow(1).Align(fluidui.AlignCenter),
					),
					formRow(n.T("conn.fileTransferProto"), false,
						segmentedBar("cf-ft-proto", fileTransferProto, []struct{ id, label string }{
							{"sftp", "SFTP"},
							{"scp", "SCP"},
							{"none", n.T("conn.fileTransferProtoNone")},
						}, func(v string) { fileTransferProto = v }),
					),
				)
			}
			if (curType == "ssh" && fileTransferProto != "none") || curType == "sftp" || curType == "scp" {
				protoAdvRows = append(protoAdvRows, formRow(n.T("conn.sftpMaxConcurrency"), false,
					fluidui.Input().ID("cf-sftp-conc").BindValue(sftpMaxConcProp).Width(fluidui.Px(120)).Height(fluidui.Px(34)),
				))
			}
			if curType == "rdp" {
				protoAdvRows = append(protoAdvRows,
					formRow(n.T("conn.rdpDomain"), false, fluidui.Input().ID("cf-rdp-domain").BindValue(rdpDomainProp).Placeholder("WORKGROUP").Grow(1).Height(fluidui.Px(34))),
					formRow(n.T("remoteDesktop.resolution"), false,
						fluidui.NewSelect(fluidui.SelectProps{
							Value: rdpRes,
							Options: []fluidui.SelectOption{
								{Value: "adaptive", Label: n.T("rdp.adaptive")},
								{Value: "fullscreen", Label: n.T("remoteDesktop.fullscreen")},
								{Value: "1920x1080", Label: "1920×1080"},
								{Value: "1600x900", Label: "1600×900"},
								{Value: "1440x900", Label: "1440×900"},
								{Value: "1366x768", Label: "1366×768"},
								{Value: "1280x800", Label: "1280×800"},
								{Value: "1280x720", Label: "1280×720"},
								{Value: "1024x768", Label: "1024×768"},
								{Value: "custom", Label: n.T("rdp.customResolution")},
							},
							OnChange: func(v string) {
								rdpRes = v
								renderForm()
							},
						}).ID("cf-rdp-res").Grow(1).Height(fluidui.Px(34)),
					),
				)
				if rdpRes == "custom" {
					protoAdvRows = append(protoAdvRows, formRow(n.T("rdp.customResolution"), false,
						fluidui.FlexRow(
							fluidui.Input().ID("cf-rdp-cw").BindValue(rdpCustomWProp).Placeholder("1280").Width(fluidui.Px(100)).Height(fluidui.Px(34)),
							fluidui.Text("×").FontSize(13).Color(p.TextMuted).NoShrink(),
							fluidui.Input().ID("cf-rdp-ch").BindValue(rdpCustomHProp).Placeholder("720").Width(fluidui.Px(100)).Height(fluidui.Px(34)),
						).Gap(8).Align(fluidui.AlignCenter).Grow(1),
					))
				}
				rdpAdminVal := "false"
				if rdpAdminSession {
					rdpAdminVal = "true"
				}
				protoAdvRows = append(protoAdvRows,
					formRow(n.T("conn.rdpAdminSession"), false,
						fluidui.NewSelect(fluidui.SelectProps{
							Value: rdpAdminVal,
							Options: []fluidui.SelectOption{
								{Value: "false", Label: n.T("conn.rdpAdminSessionOff")},
								{Value: "true", Label: n.T("conn.rdpAdminSessionOn")},
							},
							OnChange: func(v string) { rdpAdminSession = (v == "true") },
						}).ID("cf-rdp-admin").Grow(1).Height(fluidui.Px(34)),
					),
					formRow(n.T("conn.rdpQuality"), false,
						fluidui.NewSelect(fluidui.SelectProps{
							Value: rdpQuality,
							Options: []fluidui.SelectOption{
								{Value: "high", Label: n.T("conn.rdpQualityHigh")},
								{Value: "balanced", Label: n.T("conn.rdpQualityBalanced")},
								{Value: "low", Label: n.T("conn.rdpQualityLow")},
							},
							OnChange: func(v string) { rdpQuality = v },
						}).ID("cf-rdp-qual").Grow(1).Height(fluidui.Px(34)),
					),
					formRow(n.T("conn.rdpSecurityMode"), false,
						fluidui.NewSelect(fluidui.SelectProps{
							Value: rdpSecurity,
							Options: []fluidui.SelectOption{
								{Value: "nla-prefer", Label: n.T("conn.rdpSecurityNlaPrefer")},
								{Value: "nla", Label: n.T("conn.rdpSecurityNla")},
								{Value: "tls", Label: n.T("conn.rdpSecurityTls")},
								{Value: "unencrypted", Label: n.T("conn.rdpSecurityUnencrypted")},
							},
							OnChange: func(v string) { rdpSecurity = v },
						}).ID("cf-rdp-sec").Grow(1).Height(fluidui.Px(34)),
					),
					formRow(n.T("conn.rdpKeyboardCapture"), false,
						fluidui.FlexRow(
							fluidui.NewSwitch(fluidui.SwitchProps{Checked: rdpKeyCapture, OnChange: func(v bool) { rdpKeyCapture = v }}).ID("cf-rdp-kbd"),
							fluidui.Text(n.T("conn.rdpKeyboardCaptureDesc")).FontSize(12).Color(p.TextMuted).Truncate(true).Grow(1),
						).Gap(8).Grow(1).Align(fluidui.AlignCenter),
					),
				)
			}
			if curType == "vnc" {
				protoAdvRows = append(protoAdvRows,
					formRow(n.T("conn.vncShared"), false,
						fluidui.FlexRow(fluidui.NewSwitch(fluidui.SwitchProps{Checked: vncShared, OnChange: func(v bool) { vncShared = v }}).ID("cf-vnc-shared")).Grow(1).Align(fluidui.AlignCenter),
					),
					formRow(n.T("conn.vncRepeaterID"), false, fluidui.Input().ID("cf-vnc-rep").BindValue(vncRepeaterProp).Grow(1).Height(fluidui.Px(34))),
					formRow(n.T("conn.vncClipboardEncoding"), false,
						fluidui.NewSelect(fluidui.SelectProps{
							Value: vncClipEnc,
							Options: []fluidui.SelectOption{
								{Value: "auto", Label: n.T("conn.vncClipboardEncodingDefault")},
								{Value: "utf-8", Label: "Unicode (UTF-8)"},
								{Value: "gbk", Label: "Simplified Chinese (GBK)"},
								{Value: "gb2312", Label: "Simplified Chinese (GB2312)"},
								{Value: "gb18030", Label: "Simplified Chinese (GB18030)"},
								{Value: "big5", Label: "Traditional Chinese (Big5)"},
								{Value: "shift-jis", Label: "Japanese (Shift-JIS)"},
								{Value: "euc-jp", Label: "Japanese (EUC-JP)"},
								{Value: "euc-kr", Label: "Korean (EUC-KR)"},
								{Value: "latin1", Label: "Latin-1"},
							},
							OnChange: func(v string) { vncClipEnc = v },
						}).ID("cf-vnc-clip").Grow(1).Height(fluidui.Px(34)),
					),
				)
			}
			if curType == "ftp" {
				protoAdvRows = append(protoAdvRows,
					formRow(n.T("conn.ftpEncryption"), false,
						fluidui.NewSelect(fluidui.SelectProps{
							Value: ftpEnc,
							Options: []fluidui.SelectOption{
								{Value: "none", Label: n.T("conn.ftpEncryptionNone")},
								{Value: "auto", Label: n.T("conn.ftpEncryptionAuto")},
								{Value: "required", Label: n.T("conn.ftpEncryptionRequired")},
							},
							OnChange: func(v string) {
								ftpEnc = v
								renderForm()
							},
						}).ID("cf-ftp-enc").Grow(1).Height(fluidui.Px(34)),
					),
				)
				if ftpEnc != "none" {
					protoAdvRows = append(protoAdvRows, formRow(n.T("conn.ftpSkipVerify"), false,
						fluidui.FlexRow(
							fluidui.NewSwitch(fluidui.SwitchProps{Checked: ftpSkipVerify, OnChange: func(v bool) { ftpSkipVerify = v }}).ID("cf-ftp-skip"),
							fluidui.Text(n.T("conn.ftpSkipVerifyDesc")).FontSize(12).Color(p.TextMuted).Truncate(true).Grow(1),
						).Gap(8).Grow(1).Align(fluidui.AlignCenter),
					))
				}
			}
			if curType == "winrm" {
				if curAuth != "kerberos" {
					protoAdvRows = append(protoAdvRows,
						formRow(n.T("conn.winrmAuthType"), false,
							segmentedBar("cf-winrm-auth", winrmAuthType, []struct{ id, label string }{
								{"ntlm", "NTLM"}, {"basic", "Basic"},
							}, func(v string) { winrmAuthType = v }),
						),
						formRow(n.T("conn.rdpDomain"), false, fluidui.Input().ID("cf-winrm-dom").BindValue(rdpDomainProp).Placeholder("CORP").Grow(1).Height(fluidui.Px(34))),
					)
				}
				protoAdvRows = append(protoAdvRows,
					formRow(n.T("conn.winrmUseHttps"), false,
						fluidui.FlexRow(
							fluidui.NewSwitch(fluidui.SwitchProps{
								Checked: winrmUseHTTPS,
								OnChange: func(v bool) {
									winrmUseHTTPS = v
									renderForm()
								},
							}).ID("cf-winrm-https"),
							fluidui.Text(n.T("conn.winrmUseHttpsHint")).FontSize(12).Color(p.TextMuted).Truncate(true).Grow(1),
						).Gap(8).Grow(1).Align(fluidui.AlignCenter),
					),
				)
				if winrmUseHTTPS {
					protoAdvRows = append(protoAdvRows, formRow(n.T("conn.winrmSkipVerify"), false,
						fluidui.FlexRow(fluidui.NewSwitch(fluidui.SwitchProps{Checked: winrmSkipVerify, OnChange: func(v bool) { winrmSkipVerify = v }}).ID("cf-winrm-skip")).Grow(1).Align(fluidui.AlignCenter),
					))
				}
			}
			if curType == "telnet" {
				protoAdvRows = append(protoAdvRows,
					formRow(n.T("conn.telnetNegotiationMode"), false,
						fluidui.NewSelect(fluidui.SelectProps{
							Value: telnetNegMode,
							Options: []fluidui.SelectOption{
								{Value: "active", Label: n.T("conn.telnetNegotiationActive")},
								{Value: "passive", Label: n.T("conn.telnetNegotiationPassive")},
							},
							OnChange: func(v string) { telnetNegMode = v },
						}).ID("cf-telnet-neg").Grow(1).Height(fluidui.Px(34)),
					),
					formRow(n.T("conn.telnetSendMode"), false,
						fluidui.NewSelect(fluidui.SelectProps{
							Value: telnetSendMode,
							Options: []fluidui.SelectOption{
								{Value: "character", Label: n.T("conn.telnetSendModeChar")},
								{Value: "line", Label: n.T("conn.telnetSendModeLine")},
							},
							OnChange: func(v string) { telnetSendMode = v },
						}).ID("cf-telnet-send").Grow(1).Height(fluidui.Px(34)),
					),
				)
			}
			if curType == "mosh" {
				protoAdvRows = append(protoAdvRows,
					formRow(n.T("conn.moshPort"), false, fluidui.Input().ID("cf-mosh-port").BindValue(moshPortProp).Placeholder("60000:61000").Grow(1).Height(fluidui.Px(34))),
					formRow(n.T("conn.moshLang"), false, fluidui.Input().ID("cf-mosh-lang").BindValue(moshLangProp).Placeholder("en_US.UTF-8").Grow(1).Height(fluidui.Px(34))),
				)
			}
			if curCat == "sql" || curType == "mongodb" {
				paramsHint := n.T("db.paramsDefault") + ": sslmode=disable"
				switch curType {
				case "mysql", "mariadb", "tidb", "greatsql", "goldendb":
					paramsHint = n.T("db.paramsDefault") + ": charset=utf8mb4"
				case "sqlserver":
					paramsHint = n.T("db.paramsDefault") + ": encrypt=disable"
				case "mongodb":
					paramsHint = n.T("db.paramsDefault") + ": authSource=admin&directConnection=true"
				}
				protoAdvRows = append(protoAdvRows, formRow(n.T("db.params"), false,
					fluidui.Input().ID("cf-db-params").BindValue(dbParamsProp).Placeholder(paramsHint).Grow(1).Height(fluidui.Px(34)),
				))
			}
			if isRedis {
				protoAdvRows = append(protoAdvRows, formRow(n.T("conn.redisKeySeparator"), false,
					fluidui.Input().ID("cf-redis-sep").BindValue(redisKeySepProp).Placeholder(":").Grow(1).Height(fluidui.Px(34)),
				))
			}
			if isES {
				protoAdvRows = append(protoAdvRows, formRow(n.T("conn.esPathPrefix"), false,
					fluidui.Input().ID("cf-es-prefix").BindValue(esPathPrefixProp).Placeholder("/es").Grow(1).Height(fluidui.Px(34)),
				))
			}
			if len(protoAdvRows) > 0 {
				fields = append(fields, advCard(n.T("conn.advGroupProtocol"), protoAdvRows...))
			}

			// Card 2: 终端 (exact 1:1 with ConnectionForm.vue advGroupTerminal)
			isTermStream := curType == "ssh" || curType == "telnet" || curType == "serial" || curType == "mosh" || curType == "local" || curType == "tcp" || curType == "ftp"
			if isTermStream {
				var termRows []fluidui.Element
				termRows = append(termRows, formRow(n.T("conn.encoding"), false,
					fluidui.NewSelect(fluidui.SelectProps{
						Value: encoding,
						Options: []fluidui.SelectOption{
							{Value: "utf-8", Label: "Unicode (UTF-8)"},
							{Value: "gbk", Label: "Simplified Chinese (GBK)"},
							{Value: "gb2312", Label: "Simplified Chinese (GB2312)"},
							{Value: "gb18030", Label: "Simplified Chinese (GB18030)"},
							{Value: "big5", Label: "Traditional Chinese (Big5)"},
							{Value: "shift-jis", Label: "Japanese (Shift-JIS)"},
							{Value: "euc-jp", Label: "Japanese (EUC-JP)"},
							{Value: "euc-kr", Label: "Korean (EUC-KR)"},
							{Value: "latin-1", Label: "Latin-1"},
						},
						OnChange: func(v string) { encoding = v },
					}).ID("cf-encoding").Grow(1).Height(fluidui.Px(34)),
				))
				if curType == "ssh" || curType == "telnet" || curType == "local" {
					termRows = append(termRows, formRow(n.T("conn.termType"), false,
						fluidui.NewSelect(fluidui.SelectProps{
							Value: termType,
							Options: []fluidui.SelectOption{
								{Value: "xterm-256color", Label: "xterm-256color"},
								{Value: "xterm", Label: "xterm"},
								{Value: "vt100", Label: "vt100"},
								{Value: "vt220", Label: "vt220"},
								{Value: "vt320", Label: "vt320"},
								{Value: "ansi", Label: "ansi"},
								{Value: "linux", Label: "linux"},
							},
							OnChange: func(v string) { termType = v },
						}).ID("cf-termtype").Grow(1).Height(fluidui.Px(34)),
					))
				}
				if curType == "ssh" || curType == "telnet" || curType == "serial" || curType == "mosh" || curType == "tcp" {
					termRows = append(termRows, formRow(n.T("conn.backspaceKey"), false,
						fluidui.NewSelect(fluidui.SelectProps{
							Value: backspaceKey,
							Options: []fluidui.SelectOption{
								{Value: "bs", Label: "Backspace (Ctrl+H)"},
								{Value: "del", Label: "ASCII 127 (Ctrl+?)"},
								{Value: "vt220", Label: "VT220 Del (Esc[3~)"},
							},
							OnChange: func(v string) { backspaceKey = v },
						}).ID("cf-bskey").Grow(1).Height(fluidui.Px(34)),
					))
				}
				if curType == "telnet" || curType == "serial" || curType == "tcp" {
					termRows = append(termRows,
						formRow(n.T("conn.localEcho"), false,
							fluidui.FlexRow(fluidui.NewSwitch(fluidui.SwitchProps{Checked: localEcho, OnChange: func(v bool) { localEcho = v }}).ID("cf-local-echo")).Grow(1).Align(fluidui.AlignCenter),
						),
						formRow(n.T("conn.newlineMode"), false,
							fluidui.NewSelect(fluidui.SelectProps{
								Value:    newlineMode,
								Options:  []fluidui.SelectOption{{Value: "cr", Label: "CR"}, {Value: "crlf", Label: "CR+LF"}},
								OnChange: func(v string) { newlineMode = v },
							}).ID("cf-newline").Grow(1).Height(fluidui.Px(34)),
						),
					)
				}
				if curType == "ssh" || curType == "telnet" || curType == "mosh" || curType == "local" {
					termRows = append(termRows, formRow(n.T("conn.postLoginScript"), false,
						fluidui.Textarea().ID("cf-post-login").BindValue(postLoginScriptProp).Grow(1).Height(fluidui.Px(64)),
					))
				}
				if curType != "ftp" {
					termRows = append(termRows, formRow(n.T("conn.logOnConnect"), false,
						fluidui.FlexRow(
							fluidui.NewSwitch(fluidui.SwitchProps{Checked: logOnConnect, OnChange: func(v bool) { logOnConnect = v }}).ID("cf-log-conn"),
							fluidui.Text(n.T("conn.logOnConnectDesc")).FontSize(12).Color(p.TextMuted).Truncate(true).Grow(1),
						).Gap(8).Grow(1).Align(fluidui.AlignCenter),
					))
				}
				fields = append(fields, advCard(n.T("conn.advGroupTerminal"), termRows...))
			}

			// Card 3: 网络 (exact 1:1 with ConnectionForm.vue showTunnel & showProxy)
			showTunnel := curType != "mosh" && curType != "local" && curType != "local-file" && curType != "serial" && !isContainer && curType != "sqlite"
			showProxy := showTunnel && curType != "rqlite" && !(isRedis && redisMode == "sentinel")
			if showTunnel || showProxy {
				var netRows []fluidui.Element
				if showTunnel {
					netRows = append(netRows, formRow(n.T("conn.tunnel"), false,
						fluidui.FlexColumn(
							fluidui.NewSelect(fluidui.SelectProps{
								Value:    tunnelProp.Get(),
								Options:  tunnelOpts,
								OnChange: func(v string) { tunnelProp.Set(v) },
							}).ID("cf-tunnel").Width(fluidui.Percent(100)).Height(fluidui.Px(34)),
							fluidui.Text(n.T("conn.tunnelChainHint")).FontSize(12).Color(p.TextMuted),
						).Gap(4).Grow(1),
					))
				}
				if showProxy {
					netRows = append(netRows, formRow(n.T("conn.proxy"), false,
						fluidui.FlexRow(
							fluidui.NewSelect(fluidui.SelectProps{
								Value:    proxyProp.Get(),
								Options:  proxyOpts,
								OnChange: func(v string) { proxyProp.Set(v) },
							}).ID("cf-proxy").Grow(1).Height(fluidui.Px(34)),
							iconBtn("cf-add-proxy", lucide.Plus, 15, 34, p.TextSecondary, func() {
								newUISettingsTab(n).showAddProxyDialog()
							}).Border(1, fluidui.Solid(p.BorderSubtle)).Background(fluidui.Solid(transparent)),
						).Gap(8).Align(fluidui.AlignCenter).Grow(1),
					))
				}
				fields = append(fields, advCard(n.T("conn.advGroupNetwork"), netRows...))
			}
		}

		rightPane := fluidui.FlexColumn(
			protoSection,
			fluidui.FlexRow().Height(fluidui.Px(1)).Width(fluidui.Percent(100)).Background(fluidui.Solid(p.BorderSubtle)).NoShrink(),
			fluidui.FlexColumn(fields...).Gap(10).Width(fluidui.Percent(100)),
		).Gap(12).Grow(1)

		body := fluidui.FlexRow(
			leftRail,
			fluidui.FlexColumn().Width(fluidui.Px(1)).Background(fluidui.Solid(p.BorderSubtle)).NoShrink(),
			rightPane,
		).Gap(16).Width(fluidui.Percent(100))

		footer := fluidui.FlexRow(
			fluidui.Text("").BindText(testResProp).FontSize(12).Color(p.Accent).Truncate(true).Grow(1),
			fluidui.NewButton(n.T("common.cancel"), fluidui.ButtonProps{
				Variant: fluidui.Secondary,
				OnClick: n.closeModal,
			}).ID("cf-cancel"),
			fluidui.NewButton(n.T("conn.test"), fluidui.ButtonProps{
				Variant: fluidui.Secondary,
				OnClick: func() {
					c, ok := validated()
					if !ok {
						return
					}
					testResProp.Set(n.T("companion.connecting"))
					go func() {
						msg, err := n.app.TestConnection(c)
						n.post(func() {
							if err != nil {
								testResProp.Set(n.T("settings.testFailed") + ": " + err.Error())
							} else {
								testResProp.Set(n.T("settings.testSuccess") + " " + msg)
							}
						})
					}()
				},
			}).ID("cf-test"),
			fluidui.NewButton(n.T("conn.connect"), fluidui.ButtonProps{
				Variant: fluidui.Secondary,
				OnClick: func() {
					c, ok := validated()
					if !ok {
						return
					}
					n.closeModal()
					n.openConnection(c)
				},
			}).ID("cf-connect-only"),
			fluidui.NewButton(n.T("common.save"), fluidui.ButtonProps{
				Variant: fluidui.Secondary,
				OnClick: func() { save(false) },
			}).ID("cf-save").Size(84,34),
			fluidui.NewButton(n.T("conn.saveConnect"), fluidui.ButtonProps{Variant: fluidui.Default, OnClick: func() { save(true) }}).ID("cf-save-connect"),
		).Gap(8).Align(fluidui.AlignCenter).Width(fluidui.Percent(100))
		var prevScrollY float64
		if n.activeDialogID == "dlg-conn-form" {
			if sw, ok := n.ui.Lookup("dlg-conn-form::scroll"); ok && sw != nil {
				prevScrollY = sw.ScrollY
			}
		}
		n.showModal("dlg-conn-form", title, "", 820, body, footer)
		if prevScrollY > 0 {
			if sw, ok := n.ui.Lookup("dlg-conn-form::scroll"); ok && sw != nil {
				sw.ScrollY = prevScrollY
			}
		}
	}

	renderForm()
}

func (n *NativeUI) showGroupDialog(edit *session.ConnectionGroup) { n.groupDialog(edit, nil) }
func (n *NativeUI) groupDialog(edit *session.ConnectionGroup, done func(*session.ConnectionGroup)) {
	nameProp := fluidui.NewProperty("")
	if edit != nil {
		nameProp.Set(edit.Name)
	}
	initColor := "__none__"
	if edit != nil && edit.Color != "" {
		initColor = edit.Color
	}
	colorProp := fluidui.NewProperty(initColor)
	colorOpts := []fluidui.SelectOption{{Value: "__none__", Label: n.T("conn.colorNone")}}
	for _, k := range []string{"red", "orange", "yellow", "green", "cyan", "blue", "purple", "pink", "brown", "gray"} {
		colorOpts = append(colorOpts, fluidui.SelectOption{Value: k, Label: strings.ToUpper(k[:1]) + k[1:]})
	}
	dlgTitle := n.T("conn.newGroupTitle")
	if edit != nil {
		dlgTitle = n.T("common.edit")
	}
	body := fluidui.FlexColumn(
		fluidui.NewField(fluidui.FieldProps{Label: n.T("conn.groupName")},
			fluidui.Input().ID("grp-name-input").BindValue(nameProp).Placeholder(n.T("conn.groupName")).Width(fluidui.Percent(100)).Height(fluidui.Px(34)),
		).Width(fluidui.Percent(100)),
		fluidui.NewField(fluidui.FieldProps{Label: n.T("conn.tabColor")},
			fluidui.NewSelect(fluidui.SelectProps{
				Value:    colorProp.Get(),
				Options:  colorOpts,
				OnChange: func(v string) { colorProp.Set(v) },
			}).ID("grp-color-select").Width(fluidui.Percent(100)).Height(fluidui.Px(34)),
		).Width(fluidui.Percent(100)),
	).Gap(12).Width(fluidui.Percent(100))

	busy := false
	footer := fluidui.FlexRow(
		fluidui.NewButton(n.T("common.cancel"), fluidui.ButtonProps{
			Variant: fluidui.Ghost,
			OnClick: n.closeModal,
		}).ID("grp-cancel").Size(84,34),
		fluidui.FlexRow().Grow(1),
		fluidui.NewButton(n.T("common.save"), fluidui.ButtonProps{
			Variant: fluidui.Default,
			OnClick: func() {
				name := strings.TrimSpace(nameProp.Get())
				if name == "" {
					return
				}
				colVal := colorProp.Get()
				if colVal == "__none__" {
					colVal = ""
				}
				if busy {
					return
				}
				busy = true
				dialog, _ := n.ui.Lookup("dlg-group")
				go func() {
					g := session.ConnectionGroup{ID: uuid.NewString()}
					if edit != nil {
						g = *edit
					}
					g.Name = name
					g.Color = colVal
					if err := n.upsertGroup(g); err != nil {
						n.post(func() { busy = false })
						n.toast(n.T("common.save"), err.Error(), fluidui.Destructive)
						return
					}
					n.post(func() {
						if cur, _ := n.ui.Lookup("dlg-group"); cur == dialog {
							n.modalReturn = nil
							n.closeModal()
							if done != nil {
								done(&g)
							}
						}
						n.renderSidebar()
						if t := n.activeTab(); t != nil && t.Type == tabTypeStart {
							n.renderActiveTab()
						}
					})
				}()
			},
		}).ID("grp-save").Size(84,34),
	).Gap(8).Width(fluidui.Percent(100))

	n.showModal("dlg-group", dlgTitle, "", 400, body, footer)
	if done != nil {
		n.modalReturn = func() { done(nil) }
	}
}

func (n *NativeUI) showAboutDialog() {
	p := n.palette
	body := fluidui.FlexColumn(
		fluidui.FlexRow(
			fluidui.NewIcon(lucide.Terminal, fluidui.IconOptions{Color: p.Accent}).Width(fluidui.Px(28)).Height(fluidui.Px(28)),
			fluidui.FlexColumn(
				fluidui.Text("uniTerm").FontSize(20).Weight(700).Color(p.TextPrimary),
				fluidui.Text(fmt.Sprintf("Version %s · Native FluidUI (Wails v3.2)", Version)).FontSize(12).Color(p.TextMuted),
			).Gap(2),
		).Gap(12).Align(fluidui.AlignCenter),
		fluidui.Text("All-in-one native GPU-rendered terminal, SFTP, database, container, Kubernetes, and AI operations workstation.").FontSize(13).Color(p.TextSecondary),
	).Gap(12).Width(fluidui.Percent(100))

	footer := fluidui.FlexRow(
		fluidui.FlexRow().Grow(1),
		fluidui.NewButton(n.T("common.close"), fluidui.ButtonProps{
			Variant: fluidui.Default,
			OnClick: n.closeModal,
		}).ID("about-close"),
	).Width(fluidui.Percent(100))

	n.showModal("dlg-about", n.T("settings.about"), "", 460, body, footer)
}

func (n *NativeUI) upsertConnection(c session.ConnectionConfig) error {
	n.storeWrite.Lock()
	defer n.storeWrite.Unlock()
	data, err := n.app.LoadConnections()
	if err != nil {
		return err
	}
	replaced := false
	for i := range data.Connections {
		if data.Connections[i].ID == c.ID {
			data.Connections[i] = c
			replaced = true
			break
		}
	}
	if !replaced {
		data.Connections = append(data.Connections, c)
	}
	if err := n.app.SaveConnections(data); err != nil {
		return err
	}
	n.mu.Lock()
	n.connections = append([]session.ConnectionConfig(nil), data.Connections...)
	n.mu.Unlock()
	return nil
}

func (n *NativeUI) upsertGroup(g session.ConnectionGroup) error {
	n.storeWrite.Lock()
	defer n.storeWrite.Unlock()
	data, err := n.app.LoadConnections()
	if err != nil {
		return err
	}
	replaced := false
	for i := range data.Groups {
		if data.Groups[i].ID == g.ID {
			data.Groups[i] = g
			replaced = true
			break
		}
	}
	if !replaced {
		data.Groups = append(data.Groups, g)
	}
	if err := n.app.SaveConnections(data); err != nil {
		return err
	}
	n.mu.Lock()
	n.groups = append([]session.ConnectionGroup(nil), data.Groups...)
	n.mu.Unlock()
	return nil
}

func passwordInput(id string, p *fluidui.Property[string]) fluidui.Element {
	e := fluidui.Input().ID(id).BindValue(p)
	e.Widget.Password = true
	return e
}
func (n *NativeUI) confirmAction(title, target string, run func()) {
	n.showModal("native-confirm", title, "", 450, fluidui.Text(target), fluidui.FlexRow(
		fluidui.NewButton(n.T("common.cancel"), fluidui.ButtonProps{OnClick: n.closeModal}),
		fluidui.NewButton(title, fluidui.ButtonProps{Variant: fluidui.Destructive, OnClick: func() { n.closeModal(); run() }}),
	).Gap(10))
}

type protoItem struct {
	id       string
	label    string
	icon     lucide.Icon
	brandKey string
	pinned   bool
}
type catDef struct {
	id     string
	label  string
	icon   lucide.Icon
	protos []protoItem
}

func (n *NativeUI) protocolCatalog() ([]catDef, []protoItem) {
	sqlProtos := []protoItem{
		{id: "mysql", label: "MySQL", icon: lucide.Database, brandKey: "mysql", pinned: true},
		{id: "postgres", label: "PostgreSQL", icon: lucide.Database, brandKey: "postgresql", pinned: true},
		{id: "oracle", label: "Oracle", icon: lucide.Database, brandKey: "oracle", pinned: true},
		{id: "sqlserver", label: "SQL Server", icon: lucide.Database, brandKey: "sqlserver", pinned: true},
		{id: "sqlite", label: "SQLite", icon: lucide.Database, brandKey: "sqlite", pinned: true},
		{id: "clickhouse", label: "ClickHouse", icon: lucide.Database, brandKey: "clickhouse", pinned: true},
		{id: "rqlite", label: "rqlite", icon: lucide.Database, brandKey: "rqlite"},
		{id: "dm", label: "DM", icon: lucide.Database, brandKey: "dameng"},
		{id: "mariadb", label: "MariaDB", icon: lucide.Database, brandKey: "mariadb"},
		{id: "tidb", label: "TiDB", icon: lucide.Database, brandKey: "tidb"},
		{id: "oceanbase", label: "OceanBase", icon: lucide.Database, brandKey: "oceanbase"},
		{id: "doris", label: "Doris", icon: lucide.Database, brandKey: "apachedoris"},
		{id: "starrocks", label: "StarRocks", icon: lucide.Database, brandKey: "starrocks"},
		{id: "gbase8a", label: "GBase 8a", icon: lucide.Database, brandKey: "gbase"},
		{id: "gbase8c", label: "GBase 8c", icon: lucide.Database, brandKey: "gbase"},
		{id: "gbase8s", label: "GBase 8s", icon: lucide.Database, brandKey: "gbase"},
		{id: "greenplum", label: "Greenplum", icon: lucide.Database, brandKey: "greenplum"},
		{id: "kingbase", label: "KingbaseES", icon: lucide.Database, brandKey: "kingbase"},
		{id: "opengauss", label: "openGauss", icon: lucide.Database, brandKey: "opengauss"},
		{id: "cockroachdb", label: "CockroachDB", icon: lucide.Database, brandKey: "cockroachdb"},
		{id: "yugabytedb", label: "YugabyteDB", icon: lucide.Database, brandKey: "yugabytedb"},
		{id: "greatsql", label: "GreatSQL", icon: lucide.Database, brandKey: "greatsql"},
		{id: "goldendb", label: "GoldenDB", icon: lucide.Database, brandKey: "goldendb"},
		{id: "highgo", label: "HighGo", icon: lucide.Database, brandKey: "highgo"},
		{id: "vastbase", label: "Vastbase", icon: lucide.Database, brandKey: "vastbase"},
		{id: "cloudberry", label: "Cloudberry", icon: lucide.Database, brandKey: "cloudberry"},
	}
	if plugins, err := n.app.JdbcGetPlugins(); err == nil {
		for _, pl := range plugins {
			sqlProtos = append(sqlProtos, protoItem{
				id:       pl.DBType,
				label:    pl.Name,
				icon:     lucide.Database,
				brandKey: pl.Icon,
			})
		}
	}

	categories := []catDef{
		{
			id: "terminal", label: n.T("conn.categoryTerminal"), icon: lucide.SquareTerminal,
			protos: []protoItem{
				{id: "ssh", label: "SSH", icon: lucide.SquareTerminal},
				{id: "telnet", label: "Telnet", icon: lucide.Terminal},
				{id: "winrm", label: "WinRM", icon: lucide.MonitorCog},
				{id: "mosh", label: "Mosh", icon: lucide.Zap},
				{id: "local", label: n.T("conn.localTerminal"), icon: lucide.Laptop},
				{id: "serial", label: n.T("serial.title"), icon: lucide.Cable},
				{id: "tcp", label: "TCP", icon: lucide.ArrowLeftRight},
				{id: "web", label: n.T("conn.web"), icon: lucide.Globe},
			},
		},
		{
			id: "file", label: n.T("conn.categoryFileTransfer"), icon: lucide.FolderUp,
			protos: []protoItem{
				{id: "sftp", label: "SFTP", icon: lucide.Folders},
				{id: "scp", label: "SCP", icon: lucide.FileUp},
				{id: "ftp", label: "FTP", icon: lucide.FolderUp},
				{id: "smb", label: "SMB", icon: lucide.HardDrive},
				{id: "s3", label: "S3", icon: lucide.Cloud},
				{id: "webdav", label: "WebDAV", icon: lucide.Globe},
				{id: "local-file", label: n.T("conn.localFiles"), icon: lucide.Folder},
			},
		},
		{
			id: "remote", label: n.T("conn.categoryRemote"), icon: lucide.Monitor,
			protos: []protoItem{
				{id: "rdp", label: "RDP", icon: lucide.Monitor},
				{id: "vnc", label: "VNC", icon: lucide.MonitorSmartphone},
				{id: "spice", label: "SPICE", icon: lucide.MonitorCloud},
				{id: "x11-desktop", label: n.T("conn.x11Desktop"), icon: lucide.AppWindow},
			},
		},
		{
			id: "sql", label: n.T("db.categorySQL"), icon: lucide.Database,
			protos: sqlProtos,
		},
		{
			id: "nosql", label: n.T("db.categoryNoSQL"), icon: lucide.DatabaseZap,
			protos: []protoItem{
				{id: "redis", label: "Redis", icon: lucide.Database, brandKey: "redis"},
				{id: "valkey", label: "Valkey", icon: lucide.Database, brandKey: "valkey"},
				{id: "mongodb", label: "MongoDB", icon: lucide.Database, brandKey: "mongodb"},
				{id: "elasticsearch", label: "Elasticsearch", icon: lucide.Database, brandKey: "elasticsearch"},
				{id: "opensearch", label: "OpenSearch", icon: lucide.Database, brandKey: "opensearch"},
			},
		},
		{
			id: "container", label: n.T("conn.categoryContainer"), icon: lucide.Boxes,
			protos: []protoItem{
				{id: "k8s", label: "Kubernetes", icon: lucide.Boxes, brandKey: "kubernetes"},
				{id: "docker", label: "Docker", icon: lucide.Box, brandKey: "docker"},
				{id: "podman", label: "Podman", icon: lucide.Box, brandKey: "podman"},
				{id: "nerdctl", label: "nerdctl", icon: lucide.Box, brandKey: "containerd"},
			},
		},
	}

	return categories, sqlProtos
}
