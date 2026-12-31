//go:build !server

package main

import (
	"fmt"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/ys-ll/uniterm/backend/serverpolicy"
)

// Desktop counterparts of the server-build seam in app_server.go: the shared
// call sites (file paths, SQLite hosts, container transports, MCP process
// startup) compile against these permissive passthroughs, so the desktop
// feature set is unchanged. Server implementations live in app_server.go.

// currentServerPolicy on desktop is allow-all: the desktop process is not the
// multi-tenant boundary, and the shared container transport guard must keep
// accepting the local Docker transport exactly as before.
func currentServerPolicy() *serverpolicy.Policy {
	return serverpolicy.AllowAll()
}

// appServiceOptions returns empty options on desktop: MethodFilter is nil, so
// every exported App method stays bound and every desktop feature is kept.
func appServiceOptions() application.ServiceOptions {
	return application.ServiceOptions{}
}

// confineLocalPath is a no-op on desktop: the single local user may address
// any path.
func (a *App) confineLocalPath(path string) (string, error) {
	return path, nil
}

// confineSQLiteHost is a no-op on desktop.
func (a *App) confineSQLiteHost(host string) (string, error) {
	return host, nil
}

// checkContainerTransport delegates to the allow-all policy, which keeps
// accepting the local Docker transport.
func (a *App) checkContainerTransport(transport string) error {
	return serverpolicy.CheckContainerTransport(currentServerPolicy(), transport)
}

// Never launch copied external MCP commands or dial services from the isolated preview.
func serverMCPClientProcessEnabled() bool {
	return !previewBuild && previewDir == ""
}

// serverStagingDir has no tenant staging area on desktop; the call site is
// guarded by serverMode, so this only exists to satisfy the shared build.
func serverStagingDir() (string, error) {
	return "", fmt.Errorf("server staging dir is only available in server mode")
}
