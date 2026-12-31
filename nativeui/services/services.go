//go:build fluidui && !server && !android

// Package services describes the services used by the native desktop views.
package services

import (
	"github.com/ys-ll/uniterm/backend/container"
	"github.com/ys-ll/uniterm/backend/database"
	"github.com/ys-ll/uniterm/backend/session"
	"github.com/ys-ll/uniterm/backend/store"
	"github.com/ys-ll/uniterm/backend/sync"
	"github.com/ys-ll/uniterm/backend/update"
)

type DataDirInfo struct {
	DataDir  string
	Type     string
	FirstRun bool
}

type CredentialStatus struct {
	Mode            string
	Unlocked        bool
	NeedsSetup      bool
	KeychainLost    bool
	DecryptFailed   bool
	ExistingSecrets int
}

type K8sResponse struct {
	Status int
	Body   string
}

type MCPStatus struct {
	Running     bool
	Port        int
	BindHost    string
	AllowRemote bool
	LastError   string
}

type MCPTokenView struct {
	Name  string
	Scope string
}

type WebProxyInfo struct {
	ID  string
	URL string
}

type TokenEvent struct {
	RequestID string
	Text      string
	Index     int
}

// Services is implemented by the desktop adapter. It is never bound to JavaScript.
type Services interface {
	Workspace
	AI
	Container
	Terminal
	Database
	FileTransfer
	MCP
	RemoteDesktop
	Tools
	WebProxy
}

type Workspace interface {
	CheckForUpdate(source string) (*update.UpdateInfo, error)
	CreateCommand(name, description, argumentHint, body string) error
	DeleteCommand(name string) error
	ExportConnections(destPath, password string) error
	GetCommandBody(name string) (string, error)
	GetCredentialStatus() (CredentialStatus, error)
	GetDataDirInfo() (DataDirInfo, error)
	GetFavoriteConnections() []string
	ListCommands() ([]store.CommandMeta, error)
	ListTunnelStates() []session.TunnelState
	LoadAIModels() (store.AIStoreData, error)
	LoadConnections() (session.ConnectionStoreData, error)
	LoadIdentities() (session.IdentityStoreData, error)
	LoadMacros() (store.MacroData, error)
	LoadNotes() (store.NotesData, error)
	LoadProxies() (session.ProxyStoreData, error)
	LoadQuickCommands() (store.QuickCommandData, error)
	LoadSettings() (store.AppSettings, error)
	LoadTunnels() (session.TunnelStoreData, error)
	OpenFileDialogFiltered(title, filterDisplayName, filterPattern string, startDir ...string) (string, error)
	SaveAIModels(cfg store.AIStoreData) error
	SaveCommand(name, description, argumentHint, body string) error
	SaveConnections(data session.ConnectionStoreData) error
	SaveFavoriteConnections(ids []string) error
	SaveIdentities(data session.IdentityStoreData) error
	SaveLocalState(state store.LocalState) error
	SaveNotes(data store.NotesData) error
	SaveProxies(data session.ProxyStoreData) error
	SaveQuickCommands(data store.QuickCommandData) error
	SaveSettings(settings store.AppSettings) error
	SaveTunnels(data session.TunnelStoreData) error
	SetCommandEnabled(name string, enabled bool) error
	SetCommandLocked(name string, locked bool) error
	StartTunnel(id, user, password string) (session.TunnelState, error)
	StopTunnel(id string) error
	SyncConfigureRepo(repoURL, username, token, masterPassword string) (*sync.SyncResult, error)
	SyncGetConfig() (sync.SyncConfig, error)
	SyncNow() (*sync.SyncResult, error)
	SyncTestConnection() error
	TestConnection(config session.ConnectionConfig) (string, error)
}

type AI interface {
	CancelAIRequest(requestID string)
	ChatCompletion(apiKey, baseURL, model string, requestJSON string, protocol string, userAgent string, proxyID string, sessionID string, sessionHeader string) (string, error)
	CreateSkill(name, description, body string) error
	DeleteSkill(name string) error
	GetSkillBody(name string) (string, error)
	ListMCPClients() ([]store.MCPClientConfig, error)
	ListSkills() ([]store.SkillMeta, error)
	RemoveMCPClient(name string) error
	SaveMCPClient(cfg store.MCPClientConfig) error
	SaveSkill(name, description, body string) error
	SetSkillEnabled(name string, enabled bool) error
	SetSkillLocked(name string, locked bool) error
	UpdateMCPClient(originalName string, cfg store.MCPClientConfig) error
}

type Container interface {
	ContainerAction(connectionID, containerID, action string) error
	ContainerConnect(connectionID, sshUser, sshPassword, tunnelUser, tunnelPassword string) error
	ContainerImages(connectionID string) ([]container.Image, error)
	ContainerInspect(connectionID, containerID string) (container.InspectResult, error)
	ContainerList(connectionID string) ([]container.Container, error)
	ContainerRemoveImage(connectionID, imageID string) error
	K8sConnect(source string, sourceIsPath bool, contextName string,
		proxyID, tunnelSSHConnID, tunnelSSHUser, tunnelSSHPassword string) (string, error)
	K8sDisconnect(connID string)
	K8sRequest(connID, method, path, body, contentType string) (K8sResponse, error)
}

type Terminal interface {
	CloseSession(sessionID string) error
	CreateSession(sessionType string, config session.ConnectionConfig) (*session.SessionInfo, error)
	DefaultSessionLogDir() string
	DisableSessionOutputLog(panelID string) error
	DuplicateSSHChannel(sourceSessionID string, config session.ConnectionConfig) (*session.SessionInfo, error)
	EnableSessionOutputLog(panelID, dir string) (string, error)
	GetAvailableShells() []string
	GetDisks(sessionID string) ([]session.DiskInfo, error)
	GetNetworkCards(sessionID string) ([]session.NetCardInfo, error)
	GetPorts(sessionID string) ([]session.PortInfo, error)
	GetRecentConnections() []string
	GetServices(sessionID string) ([]session.ServiceInfo, error)
	ListSessions() []session.SessionInfo
	LoadTerminalHistory() ([]store.HistoryEntry, error)
	OpenSessionLogDir() error
	RecordRecentConnection(connId string)
	RecorderOpenDir() error
	RecorderStart(sessionID string, width int, height int, title string) (string, error)
	RecorderStop(filePath string) error
	RecorderWriteData(filePath string, data string) error
	RegisterSessionForPanel(sessionID, panelID string)
	SaveTerminalHistory(entries []store.HistoryEntry) error
	SessionResize(sessionID string, cols, rows int) error
	SessionStart(sessionID string, config session.ConnectionConfig) error
	SessionWrite(sessionID string, data string) error
	UnregisterSession(sessionID string)
}

type Database interface {
	DBDefaultTableQuery(sessionID string, dbName string, tableName string, limit int, offset int) (string, error)
	EsListIndices(sessionID string) ([]session.EsIndexInfo, error)
	EsSearch(sessionID string, index string, bodyJSON string, from int, size int) (*session.EsSearchResult, error)
	ExecuteQuery(sessionID string, dbName string, sql string) (*database.QueryResult, error)
	GetDatabases(sessionID string) ([]string, error)
	GetTableSchema(sessionID string, dbName string, tableName string) (*database.SchemaResult, error)
	GetTables(sessionID string, dbName string) ([]database.TableInfo, error)
	JdbcDeletePlugin(dbType string) error
	JdbcGetEnv() map[string]any
	JdbcGetPlugins() ([]database.JDBCPluginConfig, error)
	JdbcOpenPluginDir() error
	JdbcSavePlugin(pl database.JDBCPluginConfig) error
	MongoFind(sessionID string, dbName string, collection string, filterJSON string, skip int64, limit int64) (*session.MongoQueryResult, error)
	MongoListCollections(sessionID string, dbName string) ([]string, error)
	RedisDeleteKey(sessionID string, key string) error
	RedisGetHashAll(sessionID string, key string) ([]session.FieldEntry, error)
	RedisGetKeyInfo(sessionID string, key string) (*session.RedisKeyInfo, error)
	RedisGetListRange(sessionID string, key string, start int64, stop int64) ([]string, error)
	RedisGetString(sessionID string, key string) (string, error)
	RedisScanKeys(sessionID string, pattern string, cursor uint64, count int64) (*session.ScanResult, error)
}

type FileTransfer interface {
	SftpChmod(sessionID, path, mode string) error
	SftpGet(sessionID, remotePath, localPath string, recursive bool) (string, error)
	SftpGetContent(sessionID, remotePath string) (string, error)
	SftpListLocal(sessionID, dir string) (session.FileListResult, error)
	SftpListRemote(sessionID, dir string) (session.FileListResult, error)
	SftpMakeDir(sessionID, dir string) error
	SftpPut(sessionID, localPath, remotePath string, recursive bool) (string, error)
	SftpPutContent(sessionID, remotePath, contentBase64, encoding string) error
	SftpRemove(sessionID, path string, recursive bool) error
	SftpRename(sessionID, oldPath, newPath string) error
}

type MCP interface {
	GenerateMCPTokenWithScope(name, scope string) (string, error)
	GetMCPStatus() MCPStatus
	ListMCPTokens() ([]MCPTokenView, error)
	RevokeMCPToken(name string) error
	SendKey(sessionID, text, control string, sendEnter bool) error
}

type RemoteDesktop interface {
	X11DesktopConnect(connectionID string, sessionID string) error
}

type Tools interface {
	CronNextRuns(expr string, count int) ([]string, error)
	JsonToYaml(input string) (string, error)
	StartHTTPServer(rootDir string, port int, listDir bool, timeoutSeconds int) (string, error)
	YamlToJson(input string) (string, error)
}

type WebProxy interface {
	WebProxyHistoryBack(id string) (string, error)
	WebProxyHistoryForward(id string) (string, error)
	WebProxyStart(targetURL, connID, proxyID string, insecureTLS bool, storageLocal, storageSession map[string]string) (WebProxyInfo, error)
	WebProxyStop(id string) error
}
