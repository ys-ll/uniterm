//go:build fluidui && !server && !android

package main

import (
	"os"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/ys-ll/uniterm/backend/session"
	"github.com/ys-ll/uniterm/backend/store"
	"github.com/ys-ll/uniterm/nativeui"
	"github.com/ys-ll/uniterm/nativeui/services"
)

func init() {
	nativeui.ConfigureResources(assets, resolveTrayLanguage, systemPrefersDark)
	createMainWindow = func(w *application.App, app *App, o nativeui.WindowOptions) *application.WebviewWindow {
		if dd, err := appDataDir(); os.Getenv("UNITERM_UI") == "vue" || err != nil || dd.FirstRun {
			return nativeui.NewWebview(w, o)
		}
		return nativeui.NewWindow(w, nativeHost(app), o)
	}
}

func nativeHost(a *App) *nativeui.Host {
	return &nativeui.Host{
		Services: nativeServices{a}, Version: Version, Preview: previewDir != "",
		ConfigureWindow: additionalWindowOptions,
		Window:          func() *application.WebviewWindow { return a.window },
		LocalState:      func() *store.LocalStateStore { return a.localStateStore },
		Sessions:        func() *session.SessionManager { return a.sessionManager },
		Tunnels:         func() *session.TunnelService { return a.tunnelService },
		StoresReady:     a.storesReady.Load, Quitting: a.quitting.Load, SyncEnabled: func() bool { return a.syncService != nil },
		ApprovalPending: func(id string) bool {
			a.mcpApprovalsMu.Lock()
			defer a.mcpApprovalsMu.Unlock()
			_, ok := a.mcpApprovals[id]
			return ok
		},
		MCPSettings: a.mcpSettings, MarkDeepLinkReady: a.markDeepLinkReady,
		SetEventSink: func(fn func(string, []any) bool) {
			if fn == nil {
				a.setUIEventSink(nil)
				return
			}
			a.setUIEventSink(func(name string, data []any) bool {
				if len(data) > 0 {
					if token, ok := data[0].(aiTokenEvent); ok {
						data = append([]any(nil), data...)
						data[0] = services.TokenEvent(token)
					}
				}
				return fn(name, data)
			})
		},
		MaterializeIdentity: a.materializeIdentity, MaterializeProxy: a.materializeProxy,
		SetupTunnel: a.setupJumpHostTunnel, CreateDeferredSession: a.createSession,
	}
}

// Keep the existing Wails DTOs and binding names at the application boundary.
type nativeServices struct{ *App }

func (a nativeServices) GetDataDirInfo() (services.DataDirInfo, error) {
	v, e := a.App.GetDataDirInfo()
	return services.DataDirInfo(v), e
}

func (a nativeServices) GetCredentialStatus() (services.CredentialStatus, error) {
	v, e := a.App.GetCredentialStatus()
	return services.CredentialStatus(v), e
}

func (a nativeServices) GetMCPStatus() services.MCPStatus {
	return services.MCPStatus(a.App.GetMCPStatus())
}

func (a nativeServices) ListMCPTokens() ([]services.MCPTokenView, error) {
	v, e := a.App.ListMCPTokens()
	out := make([]services.MCPTokenView, len(v))
	for i, t := range v {
		out[i] = services.MCPTokenView(t)
	}
	return out, e
}

func (a nativeServices) K8sRequest(id, method, path, body, contentType string) (services.K8sResponse, error) {
	v, e := a.App.K8sRequest(id, method, path, body, contentType)
	return services.K8sResponse(v), e
}

func (a nativeServices) WebProxyStart(url, id, proxy string, insecure bool, local, sessionData map[string]string) (services.WebProxyInfo, error) {
	v, e := a.App.WebProxyStart(url, id, proxy, insecure, local, sessionData)
	return services.WebProxyInfo(v), e
}
