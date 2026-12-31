//go:build fluidui && !server && !android

package app

import (
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/ys-ll/uniterm/backend/database"
	"github.com/ys-ll/uniterm/backend/session"
	"github.com/ys-ll/uniterm/backend/store"
	"github.com/ys-ll/uniterm/backend/sync"
	"github.com/ys-ll/uniterm/nativeui/services"
)

// Unit tests only access stores under t.TempDir().
type testServices struct {
	services.Services
	connections *store.ConnectionStore
	ids         *store.IdentityStore
	quick       *store.QuickCommandsStore
	settings    *store.SettingsStore
}

func newTestHost(t *testing.T) *Host {
	t.Helper()
	dir := t.TempDir()
	conns, err := store.NewConnectionStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	ids, err := store.NewIdentityStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	settings, err := store.NewSettingsStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	svc := &testServices{connections: conns, ids: ids, quick: store.NewQuickCommandsStore(dir), settings: settings}
	return &Host{
		Services: svc, Version: "test", Window: func() *application.WebviewWindow { return nil },
		LocalState: func() *store.LocalStateStore { return nil }, Sessions: func() *session.SessionManager { return nil },
		Tunnels: func() *session.TunnelService { return nil }, StoresReady: func() bool { return false },
		SyncEnabled: func() bool { return false }, MCPSettings: store.DefaultMCPSettings, MarkDeepLinkReady: func() {},
	}
}

func (s *testServices) LoadConnections() (session.ConnectionStoreData, error) {
	return s.connections.Load()
}

func (s *testServices) SaveConnections(d session.ConnectionStoreData) error {
	return s.connections.Save(d)
}

func (s *testServices) LoadIdentities() (session.IdentityStoreData, error) { return s.ids.Load() }
func (s *testServices) SaveIdentities(d session.IdentityStoreData) error   { return s.ids.Save(d) }
func (s *testServices) LoadQuickCommands() (store.QuickCommandData, error) { return s.quick.Load() }
func (s *testServices) SaveQuickCommands(d store.QuickCommandData) error   { return s.quick.Save(d) }
func (s *testServices) LoadSettings() (store.AppSettings, error)           { return s.settings.Load() }
func (s *testServices) SaveSettings(d store.AppSettings) error             { return s.settings.Save(d) }
func (s *testServices) LoadProxies() (session.ProxyStoreData, error) {
	return session.ProxyStoreData{}, nil
}

func (s *testServices) LoadTunnels() (session.TunnelStoreData, error) {
	return session.TunnelStoreData{}, nil
}

func (s *testServices) LoadMacros() (store.MacroData, error)               { return store.MacroData{}, nil }
func (s *testServices) LoadNotes() (store.NotesData, error)                { return store.NotesData{}, nil }
func (s *testServices) LoadAIModels() (store.AIStoreData, error)           { return store.AIStoreData{}, nil }
func (s *testServices) LoadTerminalHistory() ([]store.HistoryEntry, error) { return nil, nil }
func (s *testServices) ListTunnelStates() []session.TunnelState            { return nil }
func (s *testServices) ListCommands() ([]store.CommandMeta, error)         { return nil, nil }
func (s *testServices) ListSkills() ([]store.SkillMeta, error)             { return nil, nil }
func (s *testServices) ListMCPClients() ([]store.MCPClientConfig, error)   { return nil, nil }
func (s *testServices) ListMCPTokens() ([]services.MCPTokenView, error)    { return nil, nil }
func (s *testServices) GetMCPStatus() services.MCPStatus                   { return services.MCPStatus{} }
func (s *testServices) GetDataDirInfo() (services.DataDirInfo, error) {
	return services.DataDirInfo{}, nil
}

func (s *testServices) GetCredentialStatus() (services.CredentialStatus, error) {
	return services.CredentialStatus{}, nil
}

func (s *testServices) GetFavoriteConnections() []string                     { return nil }
func (s *testServices) GetRecentConnections() []string                       { return nil }
func (s *testServices) GetAvailableShells() []string                         { return nil }
func (s *testServices) DefaultSessionLogDir() string                         { return "" }
func (s *testServices) JdbcGetEnv() map[string]any                           { return nil }
func (s *testServices) JdbcGetPlugins() ([]database.JDBCPluginConfig, error) { return nil, nil }

func (s *testServices) SyncGetConfig() (sync.SyncConfig, error) { return sync.SyncConfig{}, nil }
func (s *testServices) CloseSession(string) error               { return nil }
func (s *testServices) UnregisterSession(string)                {}
func (s *testServices) RegisterSessionForPanel(string, string)  {}
func (s *testServices) RecordRecentConnection(string)           {}
func (s *testServices) SessionResize(string, int, int) error    { return nil }
