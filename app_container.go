package main

import (
	"context"
	"encoding/base64"
	"fmt"
	"net"
	"os"
	"path/filepath"

	"github.com/google/uuid"

	"github.com/ys-ll/uniterm/backend/container"
	"github.com/ys-ll/uniterm/backend/k8s"
	"github.com/ys-ll/uniterm/backend/session"
)

// K8sContextInfo 是前端可见的 context 元信息。
type K8sContextInfo = k8s.ContextInfo

// K8sListContexts 解析给定 kubeconfig 内容并返回 context 列表。
// source 为文件路径或 YAML 内联字符串；根据 sourceIsPath 区分。
func (a *App) K8sListContexts(source string, sourceIsPath bool) ([]K8sContextInfo, error) {
	raw, err := a.readKubeconfigSource(source, sourceIsPath)
	if err != nil {
		return nil, err
	}
	return a.k8sManager.ListContexts(raw)
}

// K8sConnect 建立到 kubeconfig 中指定 context 的连接，返回 connID。
// 若 tunnelSSHConnID 非空，会先起一条 SSH 隧道，把到 apiserver 的 TCP 拨号
// 劫持到本地 loopback；TLS 校验仍按 kubeconfig 里的原 hostname 走。
// 无隧道时 proxyID 非空则把到 apiserver 的拨号路由经 SOCKS5/HTTP 代理。
func (a *App) K8sConnect(source string, sourceIsPath bool, contextName string,
	proxyID, tunnelSSHConnID, tunnelSSHUser, tunnelSSHPassword string) (string, error) {
	raw, err := a.readKubeconfigSource(source, sourceIsPath)
	if err != nil {
		return "", err
	}

	if tunnelSSHConnID == "" {
		if proxyID != "" {
			// The "system" sentinel resolves against a concrete target, so the
			// apiserver address must be known even on the direct path.
			kc, err := k8s.ParseBytes(raw)
			if err != nil {
				return "", fmt.Errorf("kubeconfig: %w", err)
			}
			targetHost, targetPort, err := k8sContextServerAddr(kc, contextName)
			if err != nil {
				return "", err
			}
			mc, err := a.materializeProxy(session.ConnectionConfig{
				ProxyId: proxyID, Host: targetHost, Port: targetPort,
			})
			if err != nil {
				return "", err
			}
			if mc.Proxy != nil {
				return a.k8sManager.ConnectWith(raw, contextName, k8s.ConnectOptions{
					DialOverride: session.ProxyDialFunc(mc.Proxy),
				})
			}
		}
		return a.k8sManager.Connect(a.ctx, raw, contextName)
	}

	// ── SSH Tunnel for K8s (reuses the shared jump-host tunnel logic) ──
	// 从 kubeconfig 解出 apiserver host/port 作为隧道目标
	kc, err := k8s.ParseBytes(raw)
	if err != nil {
		return "", fmt.Errorf("kubeconfig: %w", err)
	}
	targetHost, targetPort, err := k8sContextServerAddr(kc, contextName)
	if err != nil {
		return "", err
	}

	// 用同一个 key 既做 K8s connID 也做 TunnelService 的 sessionID，
	// 方便 Disconnect 时的 onClose 回调直接 Stop 同名隧道。
	tunnelKey := uuid.New().String()
	tunnelConfig := session.ConnectionConfig{
		TunnelSSHConnID:   tunnelSSHConnID,
		TunnelSSHUser:     tunnelSSHUser,
		TunnelSSHPassword: tunnelSSHPassword,
		Host:              targetHost,
		Port:              targetPort,
	}
	// 与其它连接类型共享同一段隧道逻辑：按认证类型解析跳板机凭据并拉起隧道。
	if err := a.setupJumpHostTunnel(tunnelKey, "k8s", &tunnelConfig); err != nil {
		return "", err
	}
	localPort := tunnelConfig.Port

	var dialer net.Dialer
	dialOverride := func(ctx context.Context, _ /*network*/, _ /*addr*/ string) (net.Conn, error) {
		return dialer.DialContext(ctx, "tcp", k8s.LocalAddr(localPort))
	}
	onClose := func() {
		a.tunnelService.Stop(tunnelKey)
	}

	connID, err := a.k8sManager.ConnectWith(raw, contextName, k8s.ConnectOptions{
		PresetID:     tunnelKey,
		DialOverride: dialOverride,
		OnClose:      onClose,
	})
	if err != nil {
		a.tunnelService.Stop(tunnelKey)
		return "", err
	}
	return connID, nil
}

func (a *App) K8sDisconnect(connID string) {
	a.k8sManager.Disconnect(connID)
}

// K8sResponse 是前端可见的 REST 响应。Body 为 JSON 原文字符串。
type K8sResponse struct {
	Status int    `json:"status"`
	Body   string `json:"body"`
}

func (a *App) K8sRequest(connID, method, path, body, contentType string) (K8sResponse, error) {
	status, out, err := a.k8sManager.Request(a.ctx, connID, method, path, []byte(body), contentType)
	if err != nil {
		return K8sResponse{}, err
	}
	return K8sResponse{Status: status, Body: string(out)}, nil
}

func (a *App) K8sStartWatch(connID, path string) (string, error) {
	return a.k8sManager.StartWatch(connID, path)
}

func (a *App) K8sStopWatch(watchID string) {
	a.k8sManager.StopWatch(watchID)
}

func (a *App) K8sStartLogStream(connID, namespace, pod, container string, tailLines int, timestamps, previous bool) (string, error) {
	return a.k8sManager.StartLogStream(connID, namespace, pod, container, tailLines, timestamps, previous)
}

func (a *App) K8sStopLogStream(streamID string) {
	a.k8sManager.StopLogStream(streamID)
}

func (a *App) K8sExecSession(connID, namespace, pod, container string) (*session.SessionInfo, error) {
	if a.k8sManager == nil {
		return nil, fmt.Errorf("k8s manager not initialized")
	}
	// initial size fallback; real size arrives via Resize after the frontend mounts xterm
	wsConn, err := a.k8sManager.DialExec(connID, namespace, pod, container, 80, 24)
	if err != nil {
		return nil, err
	}
	id := uuid.New().String()
	// k8s exec 的 WS 通道适配为通用 PTYStream，与容器 exec 会话统一
	sess := session.NewContainerExecSession(id, session.NewK8sExecStream(wsConn))
	sess.SetOnDataCallback(func(data []byte) {
		a.emit("session:data", map[string]interface{}{
			"id":   sess.ID(),
			"data": string(data),
		})
	})
	sess.SetOnStatusChangeCallback(func(status session.SessionStatus) {
		a.emit("session:status", map[string]interface{}{
			"id":     sess.ID(),
			"status": status,
		})
	})
	a.sessionManager.Add(sess)
	return &session.SessionInfo{ID: id, Type: "container-exec", Title: pod, Status: session.StatusConnected}, nil
}

func (a *App) readKubeconfigSource(source string, sourceIsPath bool) ([]byte, error) {
	if !sourceIsPath {
		return []byte(source), nil
	}
	if len(source) > 1 && source[0] == '~' {
		home, err := os.UserHomeDir()
		if err == nil {
			source = filepath.Join(home, source[1:])
		}
	}
	// Server mode: a path-form kubeconfig is a tenant local file, so it must
	// stay inside the tenant roots. Inline YAML (sourceIsPath=false) is not
	// touched. Desktop confinement is a no-op.
	confined, err := a.confineLocalPath(source)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(confined)
}

// k8sContextServerAddr resolves the apiserver host:port of a context. The
// "system" proxy sentinel and the SSH-tunnel target both need it.
func k8sContextServerAddr(kc *k8s.Kubeconfig, contextName string) (string, int, error) {
	ctxName := contextName
	if ctxName == "" {
		ctxName = kc.CurrentContext
	}
	ctxEntry, ok := kc.Contexts[ctxName]
	if !ok {
		return "", 0, fmt.Errorf("context %q not found", ctxName)
	}
	cluster, ok := kc.Clusters[ctxEntry.Cluster]
	if !ok {
		return "", 0, fmt.Errorf("cluster %q not found", ctxEntry.Cluster)
	}
	return k8s.ParseServerAddr(cluster.Server)
}

// ContainerConnect 打开容器连接：解析配置、按 transport 建 Local 或 SSH runner。
// SSH 传输时若被引用连接配了跳板机（TunnelSSHConnID），先起本地转发隧道，
// 与 CreateSession 的单层隧道行为一致。
// sshUser/sshPassword/tunnelUser/tunnelPassword 为前端统一凭据补全弹窗
// （useCredentials）提交的临时账密：只填空缺，不覆盖已存储或身份库解析的值。
func (a *App) ContainerConnect(connectionID, sshUser, sshPassword, tunnelUser, tunnelPassword string) error {
	if a.containerManager == nil || a.connectionStore == nil {
		return fmt.Errorf("container manager not initialized")
	}
	data, err := a.connectionStore.Load()
	if err != nil {
		return err
	}
	var cfg *session.ConnectionConfig
	for _, c := range data.Connections {
		if c.ID == connectionID {
			cfg = &c
			break
		}
	}
	if cfg == nil {
		return fmt.Errorf("connection not found: %s", connectionID)
	}
	if cfg.Type != "container" {
		return fmt.Errorf("connection %s is not a container connection", connectionID)
	}
	// Transport guard: the worker-local engine is denied unless the operator
	// enabled workerDocker with iAcceptRisk. The discriminator is
	// ContainerTransport only; sshUser is optional credential completion.
	if err := a.checkContainerTransport(cfg.ContainerTransport); err != nil {
		return err
	}
	rt := container.Runtime(cfg.ContainerRuntime)

	if cfg.ContainerTransport == "local" {
		return a.containerManager.ConnectLocal(connectionID, rt, "", container.RunMode(cfg.ContainerRunMode))
	}

	var sshCfg *session.ConnectionConfig
	for _, c := range data.Connections {
		if c.ID == cfg.ContainerSSHConnID {
			sshCfg = &c
			break
		}
	}
	if sshCfg == nil {
		return fmt.Errorf("referenced SSH connection missing: %s", cfg.ContainerSSHConnID)
	}

	// Resolve an identity reference into a concrete password/key config
	// before handing the SSH runner its connection config.
	if sshCfg.AuthType == "identity" {
		m, err := a.materializeIdentity(*sshCfg)
		if err != nil {
			return err
		}
		sshCfg = &m
	}
	// Resolve the runner SSH connection's proxy reference so the container
	// session inherits it (DialSSHClient honors it).
	pmc, err := a.materializeProxy(*sshCfg)
	if err != nil {
		return err
	}
	sshCfg = &pmc

	// 临时账密（凭据补全弹窗"直接连接"未保存时）：只填空缺，不覆盖
	// 已存储或身份库解析的值，与 setupJumpHostTunnel 的内联凭据语义一致。
	if sshCfg.AuthType != "identity" {
		if sshUser != "" && sshCfg.User == "" {
			sshCfg.User = sshUser
		}
		if sshPassword != "" && sshCfg.Password == "" {
			sshCfg.Password = sshPassword
		}
	}

	// 跳板机的临时账密随 sshCfg 传入，由 setupJumpHostTunnel 内部消费。
	if tunnelUser != "" {
		sshCfg.TunnelSSHUser = tunnelUser
	}
	if tunnelPassword != "" {
		sshCfg.TunnelSSHPassword = tunnelPassword
	}

	// 跳板机：复用统一的 setupJumpHostTunnel（与其它连接类型同一段逻辑）。
	// 它会按认证类型解析被引用跳板机连接的凭据并拉起隧道，同时改写
	// sshCfg.Host/Port 指向本地监听口。
	hasTunnel := sshCfg.TunnelSSHConnID != ""
	if hasTunnel {
		if err := a.setupJumpHostTunnel(connectionID, "container", sshCfg); err != nil {
			return err
		}
	}
	if err := a.containerManager.ConnectSSH(connectionID, rt, "", *sshCfg, container.RunMode(cfg.ContainerRunMode)); err != nil {
		if hasTunnel && a.tunnelService != nil {
			a.tunnelService.Stop(connectionID) // 与其它连接一致：连接失败时回收隧道
		}
		return err
	}
	return nil
}

func (a *App) ContainerDisconnect(connectionID string) {
	a.containerManager.Disconnect(connectionID)
	if a.tunnelService != nil {
		a.tunnelService.Stop(connectionID) // 无同名隧道时为 no-op
	}
}

func (a *App) ContainerList(connectionID string) ([]container.Container, error) {
	p, err := a.containerManager.Provider(connectionID)
	if err != nil {
		return nil, err
	}
	return p.List(a.ctx)
}

func (a *App) ContainerInspect(connectionID, containerID string) (container.InspectResult, error) {
	p, err := a.containerManager.Provider(connectionID)
	if err != nil {
		return container.InspectResult{}, err
	}
	return p.Inspect(a.ctx, containerID)
}

func (a *App) ContainerAction(connectionID, containerID, action string) error {
	p, err := a.containerManager.Provider(connectionID)
	if err != nil {
		return err
	}
	return p.Action(a.ctx, containerID, action)
}

func (a *App) ContainerRename(connectionID, containerID, newName string) error {
	p, err := a.containerManager.Provider(connectionID)
	if err != nil {
		return err
	}
	return p.Rename(a.ctx, containerID, newName)
}

func (a *App) ContainerStats(connectionID string) ([]container.Stats, error) {
	p, err := a.containerManager.Provider(connectionID)
	if err != nil {
		return nil, err
	}
	return p.Stats(a.ctx)
}

func (a *App) ContainerVolumeLinks(connectionID, namespace string, ids []string) ([]container.VolumeLink, error) {
	p, err := a.containerManager.Provider(connectionID)
	if err != nil {
		return nil, err
	}
	return p.VolumeLinks(a.ctx, namespace, ids)
}

func (a *App) ContainerBatch(connectionID, namespace, kind, action string, targets []string) ([]container.BatchFailure, error) {
	p, err := a.containerManager.Provider(connectionID)
	if err != nil {
		return nil, err
	}
	return p.Batch(a.ctx, namespace, kind, action, targets)
}

func (a *App) ContainerCapabilities(connectionID string) (container.Capabilities, error) {
	p, err := a.containerManager.Provider(connectionID)
	if err != nil {
		return container.Capabilities{}, err
	}
	return p.Capabilities(), nil
}

func (a *App) ContainerResources(connectionID, kind string) ([]container.Resource, error) {
	p, err := a.containerManager.Provider(connectionID)
	if err != nil {
		return nil, err
	}
	return p.Resources(a.ctx, kind)
}

func (a *App) ContainerResourceInspect(connectionID, kind, name string) (container.ResourceDetail, error) {
	p, err := a.containerManager.Provider(connectionID)
	if err != nil {
		return container.ResourceDetail{}, err
	}
	return p.ResourceInspect(a.ctx, kind, name)
}

func (a *App) ContainerChangeResource(connectionID string, change container.ResourceChange) error {
	p, err := a.containerManager.Provider(connectionID)
	if err != nil {
		return err
	}
	return p.ChangeResource(a.ctx, change)
}

func (a *App) ContainerImages(connectionID string) ([]container.Image, error) {
	p, err := a.containerManager.Provider(connectionID)
	if err != nil {
		return nil, err
	}
	return p.Images(a.ctx)
}

func (a *App) ContainerRemoveImage(connectionID, imageID string) error {
	p, err := a.containerManager.Provider(connectionID)
	if err != nil {
		return err
	}
	return p.RemoveImage(a.ctx, imageID)
}

func (a *App) ContainerCreate(connectionID string, opts container.CreateOptions) error {
	p, err := a.containerManager.Provider(connectionID)
	if err != nil {
		return err
	}
	return p.Create(a.ctx, opts)
}

func (a *App) ContainerNamespaces(connectionID string) ([]string, error) {
	p, err := a.containerManager.Provider(connectionID)
	if err != nil {
		return nil, err
	}
	return p.Namespaces(a.ctx)
}

func (a *App) ContainerSetNamespace(connectionID, ns string) error {
	return a.containerManager.SetNamespace(connectionID, ns)
}

func (a *App) ContainerStartLogs(connectionID, containerID string, tail int, timestamps bool) (string, error) {
	return a.containerManager.StartLogStream(connectionID, containerID, tail, timestamps)
}

func (a *App) ContainerStartPull(connectionID, image string, opts container.TransferOptions) (string, error) {
	return a.containerManager.StartPullStream(connectionID, image, opts)
}

func (a *App) ContainerStartPush(connectionID, image string, opts container.TransferOptions) (string, error) {
	return a.containerManager.StartPushStream(connectionID, image, opts)
}

func (a *App) ContainerTagImage(connectionID, image, repoTag string) error {
	p, err := a.containerManager.Provider(connectionID)
	if err != nil {
		return err
	}
	return p.TagImage(a.ctx, image, repoTag)
}

func (a *App) ContainerImagePrune(connectionID string) error {
	p, err := a.containerManager.Provider(connectionID)
	if err != nil {
		return err
	}
	return p.ImagePrune(a.ctx)
}

// ContainerImageInspect 返回镜像 inspect 原始 JSON（结构与容器 inspect 不同，不归一化）。
func (a *App) ContainerImageInspect(connectionID, imageID string) (string, error) {
	p, err := a.containerManager.Provider(connectionID)
	if err != nil {
		return "", err
	}
	return p.ImageInspect(a.ctx, imageID)
}

// ContainerImageHistory 返回镜像的分层信息（history 输出）。
func (a *App) ContainerImageHistory(connectionID, imageID string) ([]container.ImageLayer, error) {
	p, err := a.containerManager.Provider(connectionID)
	if err != nil {
		return nil, err
	}
	return p.ImageHistory(a.ctx, imageID)
}

// ContainerRuntimeInfo 返回概览页运行时信息；info/version 失败时字段为空，不阻断。
func (a *App) ContainerRuntimeInfo(connectionID string) (container.RuntimeInfo, error) {
	p, err := a.containerManager.Provider(connectionID)
	if err != nil {
		return container.RuntimeInfo{}, err
	}
	return p.Info(a.ctx)
}

func (a *App) ContainerRegistryLogin(connectionID string, opts container.LoginOptions) error {
	p, err := a.containerManager.Provider(connectionID)
	if err != nil {
		return err
	}
	return p.Login(a.ctx, opts)
}

// ContainerMirrorConfig reads the host's Docker registry mirrors from
// /etc/docker/daemon.json plus the mirrors the running daemon picked up.
func (a *App) ContainerMirrorConfig(connectionID string) (container.MirrorConfig, error) {
	p, err := a.containerManager.Provider(connectionID)
	if err != nil {
		return container.MirrorConfig{}, err
	}
	return p.ReadMirrors(a.ctx)
}

// ContainerSaveMirrors atomically rewrites registry-mirrors (with a timestamped
// backup) after checking the file did not change since it was read; restart is
// explicit because it interrupts running container work.
func (a *App) ContainerSaveMirrors(connectionID, expectedRaw string, mirrors []string, restart bool) (container.MirrorSaveResult, error) {
	p, err := a.containerManager.Provider(connectionID)
	if err != nil {
		return container.MirrorSaveResult{}, err
	}
	return p.SaveMirrors(a.ctx, expectedRaw, mirrors, restart)
}

func (a *App) ContainerStopStream(streamID string) {
	a.containerManager.StopStream(streamID)
}

func (a *App) ContainerExecSession(connectionID, containerID, shell string) (*session.SessionInfo, error) {
	if a.containerManager == nil {
		return nil, fmt.Errorf("container manager not initialized")
	}
	// initial size fallback; real size arrives via Resize after the frontend mounts xterm
	pty, err := a.containerManager.Exec(connectionID, containerID, shell, 80, 24)
	if err != nil {
		return nil, err
	}
	id := uuid.New().String()
	sess := session.NewContainerExecSession(id, pty)
	sess.SetOnDataCallback(func(data []byte) {
		a.emit("session:data", map[string]interface{}{
			"id":   sess.ID(),
			"data": string(data),
		})
	})
	sess.SetOnStatusChangeCallback(func(status session.SessionStatus) {
		a.emit("session:status", map[string]interface{}{
			"id":     sess.ID(),
			"status": status,
		})
	})
	a.sessionManager.Add(sess)
	return &session.SessionInfo{ID: id, Type: "container-exec", Title: containerID, Status: session.StatusConnected}, nil
}

// createContainerFileSession 建立容器文件会话（CreateSession 的 container-file
// 分支）：通过 container.Manager 解析目标连接的 Provider，文件操作走 docker
// exec / docker cp 通道。
func (a *App) createContainerFileSession(config session.ConnectionConfig) (*session.SessionInfo, error) {
	if a.containerManager == nil {
		return nil, fmt.Errorf("container manager not initialized")
	}
	// Same transport rule as ContainerConnect. The frontend normally forwards
	// the connection config, but a caller can omit ContainerTransport, so fall
	// back to the stored connection before deciding. A container-file session
	// can only use an established provider below, and a local provider can only
	// have been established through the guarded ContainerConnect path.
	transport := config.ContainerTransport
	if transport == "" && a.connectionStore != nil {
		if data, err := a.connectionStore.Load(); err == nil {
			for _, c := range data.Connections {
				if c.ID == config.ID {
					transport = c.ContainerTransport
					break
				}
			}
		}
	}
	if err := a.checkContainerTransport(transport); err != nil {
		return nil, err
	}
	// 按 connID 分发：容器连接走 docker exec/cp，k8s 连接走 exec WebSocket
	//（k8s 复用 config.ID 作为 k8s 连接 key，config.ContainerID 为 Pod 名）
	id := uuid.New().String()
	var sess session.Session
	if p, err := a.containerManager.Provider(config.ID); err == nil {
		sess = session.NewContainerFileSession(id, container.NewFileBackend(p, config.ContainerID), config.ContainerID, config.Name)
	} else if config.ContainerNamespace != "" {
		backend := k8s.NewFileBackend(a.k8sManager, config.ID, config.ContainerNamespace, config.ContainerID, "")
		sess = session.NewContainerFileSession(id, backend, config.ContainerID, config.Name)
	} else {
		return nil, fmt.Errorf("connection %q not found", config.ID)
	}
	// 与标准 CreateSession 尾部一致：接上数据/状态回调，前端的"已连接"
	// 状态靠 session:status 事件驱动。
	sess.SetOnDataCallback(func(data []byte) {
		a.emit("session:data", map[string]interface{}{
			"id":   sess.ID(),
			"data": string(data),
		})
	})
	sess.SetOnBinaryCallback(func(data []byte) {
		a.emit("session:binary", map[string]interface{}{
			"id":   sess.ID(),
			"data": base64.StdEncoding.EncodeToString(data),
		})
	})
	sess.SetOnStatusChangeCallback(func(status session.SessionStatus) {
		a.emit("session:status", map[string]interface{}{
			"id":     sess.ID(),
			"status": status,
		})
	})
	if err := sess.Connect(config); err != nil {
		return nil, err
	}
	a.sessionManager.Add(sess)
	return &session.SessionInfo{ID: id, Type: "container-file", Title: config.Name, Status: session.StatusConnected}, nil
}

// ContainerPrepareImageOperation allocates a cancellable operation on a Docker connection.
func (a *App) ContainerPrepareImageOperation(connectionID string) (string, error) {
	return a.containerManager.PrepareImageOperation(connectionID)
}

func (a *App) ContainerCancelImageOperation(operationID string) {
	a.containerManager.CancelImageOperation(operationID)
}

func (a *App) ContainerLoadImage(operationID, archivePath string) (string, error) {
	archivePath, err := a.confineLocalPath(archivePath)
	if err != nil {
		return "", err
	}
	return a.containerManager.LoadImageFile(operationID, archivePath)
}

func (a *App) ContainerCommitImage(operationID, containerID string, opts container.CommitOptions) (string, error) {
	return a.containerManager.CommitImage(operationID, containerID, opts)
}
