package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"

	"github.com/ys-ll/uniterm/backend/session"
	"github.com/ys-ll/uniterm/backend/webproxy"
)

// WebProxyInfo describes a running web proxy for an embedded browser tab.
type WebProxyInfo struct {
	ID  string `json:"id"`
	URL string `json:"url"`
}

// WebProxyStart starts the loopback reverse proxy behind an embedded browser
// tab (the "web" connection type, issue #841). The frontend renders the
// returned loopback URL in an iframe; the proxy strips the anti-framing
// headers and can egress through an SSH hop chain (connID, optional), whose
// first hop may itself dial through an outbound proxy (proxyID: a saved
// proxy, or the "system" sentinel resolved against the target). See
// backend/webproxy for the mechanics and phase-1 limitations.
//
// Desktop-only: in server builds the loopback listener would live on the
// server host, unreachable (and unsafe to expose) from the user's browser.
func (a *App) WebProxyStart(targetURL, connID, proxyID string, insecureTLS bool, storageLocal, storageSession map[string]string) (WebProxyInfo, error) {
	if serverMode {
		return WebProxyInfo{}, fmt.Errorf("embedded browser is not available in server mode")
	}
	if a.webProxies == nil {
		return WebProxyInfo{}, fmt.Errorf("web proxy manager not initialized")
	}
	opts := webproxy.Options{
		Target:      targetURL,
		InsecureTLS: insecureTLS,
	}
	// Popup tabs hand off the source page's storage snapshot (session keys
	// like sid/garc) — injected into the popup's first HTML response so the
	// site's own scripts see the session (see webproxy.Options.StorageJSON).
	if len(storageLocal) > 0 || len(storageSession) > 0 {
		if b, err := json.Marshal(map[string]map[string]string{"local": storageLocal, "session": storageSession}); err == nil {
			opts.StorageJSON = string(b)
		}
	}
	if connID != "" {
		if a.tunnelService == nil || a.connectionStore == nil {
			return WebProxyInfo{}, fmt.Errorf("tunnel service not initialized")
		}
		var upstream *session.SocksProxy
		if proxyID != "" {
			p, err := a.resolveWebUpstreamProxy(proxyID, targetURL)
			if err != nil {
				return WebProxyInfo{}, err
			}
			upstream = p
		}
		resolve, err := a.connResolver()
		if err != nil {
			return WebProxyInfo{}, err
		}
		ctx, cancel := context.WithCancel(context.Background())
		dial, cleanup, err := a.tunnelService.ExitDialer(ctx, connID, upstream, resolve)
		if err != nil {
			cancel()
			return WebProxyInfo{}, err
		}
		opts.Dial = dial
		// cleanup closes the SSH clients; cancel is a safety net for the
		// AfterFunc guards (no-op once cleanup ran).
		opts.Cleanup = func() {
			cleanup()
			cancel()
		}
	}
	p, err := a.webProxies.Start(opts)
	if err != nil {
		return WebProxyInfo{}, err
	}
	// Forward each loaded document's <title> and URL to the frontend so the
	// tab label can follow the real page title and the toolbar address bar
	// can follow in-frame navigations (the iframe is cross-origin, the
	// frontend can observe neither directly).
	p.SetPageSink(func(title, url string) {
		a.app.Event.Emit("webproxy:page", map[string]string{"id": p.ID, "title": title, "url": url})
	})
	return WebProxyInfo{ID: p.ID, URL: p.LocalURL}, nil
}

// resolveWebUpstreamProxy resolves the web connection's outbound proxy
// reference into a SocksProxy for the SSH first hop. Mirrors materializeProxy:
// saved proxies come from the proxy store (disabled ones are skipped
// silently); the "system" sentinel resolves the OS system proxy against the
// web target.
func (a *App) resolveWebUpstreamProxy(proxyID, targetURL string) (*session.SocksProxy, error) {
	if proxyID == session.ProxyIDSystem {
		tgt, err := url.Parse(targetURL)
		if err != nil || tgt.Hostname() == "" {
			return nil, fmt.Errorf("invalid target URL %q", targetURL)
		}
		port := 443
		if p := tgt.Port(); p != "" {
			if n, err := strconv.Atoi(p); err == nil && n > 0 {
				port = n
			}
		}
		sp, direct, err := systemProxyFor(tgt.Hostname(), port)
		if err != nil {
			return nil, fmt.Errorf("resolve system proxy: %w", err)
		}
		if direct {
			return nil, nil
		}
		return sp, nil
	}
	resolve, err := a.proxyResolver()
	if err != nil {
		return nil, err
	}
	sp, ok := resolve(proxyID)
	if !ok {
		// Disabled or missing: dial direct, same as materializeProxy.
		return nil, nil
	}
	return &sp, nil
}

// WebProxyStop stops the proxy backing an embedded browser tab.
func (a *App) WebProxyStop(id string) error {
	if serverMode {
		return fmt.Errorf("embedded browser is not available in server mode")
	}
	if a.webProxies == nil {
		return fmt.Errorf("web proxy manager not initialized")
	}
	a.webProxies.Stop(id)
	return nil
}

// WebProxyHistoryBack steps one document navigation back and returns the
// target request URI; "" means already at the oldest entry.
func (a *App) WebProxyHistoryBack(id string) (string, error) {
	if serverMode {
		return "", fmt.Errorf("embedded browser is not available in server mode")
	}
	if a.webProxies == nil {
		return "", fmt.Errorf("web proxy manager not initialized")
	}
	p, ok := a.webProxies.Get(id)
	if !ok {
		return "", fmt.Errorf("web proxy %s not found", id)
	}
	return p.Back(), nil
}

// WebProxyHistoryForward steps one document navigation forward and returns
// the target request URI; "" means already at the newest entry.
func (a *App) WebProxyHistoryForward(id string) (string, error) {
	if serverMode {
		return "", fmt.Errorf("embedded browser is not available in server mode")
	}
	if a.webProxies == nil {
		return "", fmt.Errorf("web proxy manager not initialized")
	}
	p, ok := a.webProxies.Get(id)
	if !ok {
		return "", fmt.Errorf("web proxy %s not found", id)
	}
	return p.Forward(), nil
}

// WebProxyHistory returns the tab proxy's navigation stack and the current
// position in it — the frontend toolbar renders the back/forward right-click
// jump lists from this.
func (a *App) WebProxyHistory(id string) ([]string, int, error) {
	if serverMode {
		return nil, 0, fmt.Errorf("embedded browser is not available in server mode")
	}
	if a.webProxies == nil {
		return nil, 0, fmt.Errorf("web proxy manager not initialized")
	}
	p, ok := a.webProxies.Get(id)
	if !ok {
		return nil, 0, fmt.Errorf("web proxy %s not found", id)
	}
	entries, pos := p.History()
	return entries, pos, nil
}

// WebProxyCurrentURL returns the URL the tab's proxy last served as a
// top-level document ("" when nothing has loaded yet) — the URL a real
// browser's address bar would show. Tab duplication uses it to inherit the
// URL the source tab is currently viewing.
func (a *App) WebProxyCurrentURL(id string) (string, error) {
	if serverMode {
		return "", fmt.Errorf("embedded browser is not available in server mode")
	}
	if a.webProxies == nil {
		return "", fmt.Errorf("web proxy manager not initialized")
	}
	p, ok := a.webProxies.Get(id)
	if !ok {
		return "", fmt.Errorf("web proxy %s not found", id)
	}
	return p.Current(), nil
}
