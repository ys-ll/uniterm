//go:build fluidui && !server && !android

package main

import (
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/fluidui"
)

// Only explicitly supported types enter the native session path. Future
// protocols use the existing launcher until they have a native controller.
func needsCompatibilityWindow(kind string) bool {
	switch kind {
	case "rdp", "vnc", "spice", "x11-desktop", "local-file", "scp", "tcp", "valkey", "opensearch", "local", "ssh", "wsl", "telnet", "serial", "winrm", "mosh", "sftp", "ftp", "smb", "s3", "webdav", "monitor", "web", "container", "docker", "podman", "k8s", "kubernetes", "database", "redis", "mongodb", "elasticsearch":
		return false
	}
	return true
}

func (n *NativeUI) credentialsReady() bool {
	if !n.app.storesReady.Load() {
		return false
	}
	st, err := n.app.GetCredentialStatus()
	return err == nil && st.Unlocked && !st.NeedsSetup && !st.DecryptFailed && !st.KeychainLost
}

// The compatibility window is an ordinary Wails client. This preserves
// bindings, remote proxy ownership, redirects and the original unlock UX.
// No local HTTP listener, configuration endpoint or credential-bearing URL.
func (n *NativeUI) openCompanion(name string, payload any) {
	if n.w3app == nil {
		return
	}
	if n.companion == nil {
		w := n.w3app.Window.NewWithOptions(additionalWindowOptions(application.WebviewWindowOptions{
			Frameless: !n.systemTitleBar,
			Name:      "fluid-compat", Title: "uniTerm · Vue", URL: "/?fluidCompanion=1",
			Width: 1200, Height: 800, MinWidth: 500, MinHeight: 450, EnableFileDrop: true,
		}))
		n.companion = w
		n.releaseCloseHook = w.RegisterHook(events.Common.WindowClosing, func(ev *application.WindowEvent) {
			if !n.app.quitting.Load() {
				ev.Cancel()
				w.Hide()
			}
		})
	}
	w := n.companion
	if w.IsMinimised() {
		w.Restore()
	}
	w.Show()
	w.Focus()
	if name == "" {
		return
	}
	event := &application.CustomEvent{Name: name, Data: payload}
	if n.companionReady && n.credentialsReady() {
		w.DispatchWailsEvent(event)
		return
	}
	if len(n.waiting) >= 64 {
		n.toast("Vue", "Window not ready", fluidui.Destructive)
		return
	}
	n.waiting = append(n.waiting, event)
}
func (n *NativeUI) companionMounted() {
	if n.companion == nil || !n.credentialsReady() {
		return
	}
	n.companionReady = true
	n.hydrate()
	for _, e := range n.waiting {
		if e.Name == "mcp:approval-request" {
			m, _ := e.Data.(map[string]any)
			id, _ := m["id"].(string)
			n.app.mcpApprovalsMu.Lock()
			_, pending := n.app.mcpApprovals[id]
			n.app.mcpApprovalsMu.Unlock()
			if !pending {
				continue
			}
		}
		n.companion.DispatchWailsEvent(e)
	}
	n.waiting = nil
}

// Return true only for events owned exclusively by one window.
func (n *NativeUI) routeEvent(name string, data []any) bool {
	if len(data) > 0 {
		switch name {
		case "session:data":
			m, _ := data[0].(map[string]any)
			id, _ := m["id"].(string)
			if batch, native := n.terminalIDs.Load(id); native {
				chunk, _ := m["data"].(string)
				batch.(*terminalBatch).enqueue(n, id, chunk)
				return true
			}
			return false
		case "app:deeplink", "mcp:approval-request", "session:hostkey-changed":
			n.post(func() { n.openCompanion(name, data[0]) })
			return true
		case "app:startup-error":
			if msg, ok := data[0].(string); ok {
				n.toast("uniTerm", msg, fluidui.Destructive)
			}
		}
	}
	n.onAppEvent(name, data)
	return name == "app:open-settings" || name == "app:open-about"
}
