//go:build fluidui && !server && !android

package connection

import (
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
	"github.com/ys-ll/uniterm/backend/session"
	"github.com/ys-ll/uniterm/nativeui/workspace"
)

type Protocol struct {
	ID       string
	Label    string
	Icon     lucide.Icon
	brandKey string
	pinned   bool
}

type Category struct {
	ID     string
	Label  string
	Icon   lucide.Icon
	Protos []Protocol
}

func Catalog(n *workspace.Context) ([]Category, []Protocol) {
	sqlProtos := []Protocol{
		{ID: "mysql", Label: "MySQL", Icon: lucide.Database, brandKey: "mysql", pinned: true},
		{ID: "postgres", Label: "PostgreSQL", Icon: lucide.Database, brandKey: "postgresql", pinned: true},
		{ID: "oracle", Label: "Oracle", Icon: lucide.Database, brandKey: "oracle", pinned: true},
		{ID: "sqlserver", Label: "SQL Server", Icon: lucide.Database, brandKey: "sqlserver", pinned: true},
		{ID: "sqlite", Label: "SQLite", Icon: lucide.Database, brandKey: "sqlite", pinned: true},
		{ID: "clickhouse", Label: "ClickHouse", Icon: lucide.Database, brandKey: "clickhouse", pinned: true},
		{ID: "rqlite", Label: "rqlite", Icon: lucide.Database, brandKey: "rqlite"},
		{ID: "dm", Label: "DM", Icon: lucide.Database, brandKey: "dameng"},
		{ID: "mariadb", Label: "MariaDB", Icon: lucide.Database, brandKey: "mariadb"},
		{ID: "tidb", Label: "TiDB", Icon: lucide.Database, brandKey: "tidb"},
		{ID: "oceanbase", Label: "OceanBase", Icon: lucide.Database, brandKey: "oceanbase"},
		{ID: "doris", Label: "Doris", Icon: lucide.Database, brandKey: "apachedoris"},
		{ID: "starrocks", Label: "StarRocks", Icon: lucide.Database, brandKey: "starrocks"},
		{ID: "gbase8a", Label: "GBase 8a", Icon: lucide.Database, brandKey: "gbase"},
		{ID: "gbase8c", Label: "GBase 8c", Icon: lucide.Database, brandKey: "gbase"},
		{ID: "gbase8s", Label: "GBase 8s", Icon: lucide.Database, brandKey: "gbase"},
		{ID: "greenplum", Label: "Greenplum", Icon: lucide.Database, brandKey: "greenplum"},
		{ID: "kingbase", Label: "KingbaseES", Icon: lucide.Database, brandKey: "kingbase"},
		{ID: "opengauss", Label: "openGauss", Icon: lucide.Database, brandKey: "opengauss"},
		{ID: "cockroachdb", Label: "CockroachDB", Icon: lucide.Database, brandKey: "cockroachdb"},
		{ID: "yugabytedb", Label: "YugabyteDB", Icon: lucide.Database, brandKey: "yugabytedb"},
		{ID: "greatsql", Label: "GreatSQL", Icon: lucide.Database, brandKey: "greatsql"},
		{ID: "goldendb", Label: "GoldenDB", Icon: lucide.Database, brandKey: "goldendb"},
		{ID: "highgo", Label: "HighGo", Icon: lucide.Database, brandKey: "highgo"},
		{ID: "vastbase", Label: "Vastbase", Icon: lucide.Database, brandKey: "vastbase"},
		{ID: "cloudberry", Label: "Cloudberry", Icon: lucide.Database, brandKey: "cloudberry"},
	}
	if plugins, err := n.App.JdbcGetPlugins(); err == nil {
		for _, pl := range plugins {
			sqlProtos = append(sqlProtos, Protocol{
				ID:       pl.DBType,
				Label:    pl.Name,
				Icon:     lucide.Database,
				brandKey: pl.Icon,
			})
		}
	}

	categories := []Category{
		{
			ID: "terminal", Label: n.T("conn.categoryTerminal"), Icon: lucide.SquareTerminal,
			Protos: []Protocol{
				{ID: "ssh", Label: "SSH", Icon: lucide.SquareTerminal},
				{ID: "telnet", Label: "Telnet", Icon: lucide.Terminal},
				{ID: "winrm", Label: "WinRM", Icon: lucide.MonitorCog},
				{ID: "mosh", Label: "Mosh", Icon: lucide.Zap},
				{ID: "local", Label: n.T("conn.localTerminal"), Icon: lucide.Laptop},
				{ID: "serial", Label: n.T("serial.title"), Icon: lucide.Cable},
				{ID: "tcp", Label: "TCP", Icon: lucide.ArrowLeftRight},
				{ID: "web", Label: n.T("conn.web"), Icon: lucide.Globe},
			},
		},
		{
			ID: "file", Label: n.T("conn.categoryFileTransfer"), Icon: lucide.FolderUp,
			Protos: []Protocol{
				{ID: "sftp", Label: "SFTP", Icon: lucide.Folders},
				{ID: "scp", Label: "SCP", Icon: lucide.FileUp},
				{ID: "ftp", Label: "FTP", Icon: lucide.FolderUp},
				{ID: "smb", Label: "SMB", Icon: lucide.HardDrive},
				{ID: "s3", Label: "S3", Icon: lucide.Cloud},
				{ID: "webdav", Label: "WebDAV", Icon: lucide.Globe},
				{ID: "local-file", Label: n.T("conn.localFiles"), Icon: lucide.Folder},
			},
		},
		{
			ID: "remote", Label: n.T("conn.categoryRemote"), Icon: lucide.Monitor,
			Protos: []Protocol{
				{ID: "rdp", Label: "RDP", Icon: lucide.Monitor},
				{ID: "vnc", Label: "VNC", Icon: lucide.MonitorSmartphone},
				{ID: "spice", Label: "SPICE", Icon: lucide.MonitorCloud},
				{ID: "x11-desktop", Label: n.T("conn.x11Desktop"), Icon: lucide.AppWindow},
			},
		},
		{
			ID: "sql", Label: n.T("db.categorySQL"), Icon: lucide.Database,
			Protos: sqlProtos,
		},
		{
			ID: "nosql", Label: n.T("db.categoryNoSQL"), Icon: lucide.DatabaseZap,
			Protos: []Protocol{
				{ID: "redis", Label: "Redis", Icon: lucide.Database, brandKey: "redis"},
				{ID: "valkey", Label: "Valkey", Icon: lucide.Database, brandKey: "valkey"},
				{ID: "mongodb", Label: "MongoDB", Icon: lucide.Database, brandKey: "mongodb"},
				{ID: "elasticsearch", Label: "Elasticsearch", Icon: lucide.Database, brandKey: "elasticsearch"},
				{ID: "opensearch", Label: "OpenSearch", Icon: lucide.Database, brandKey: "opensearch"},
			},
		},
		{
			ID: "container", Label: n.T("conn.categoryContainer"), Icon: lucide.Boxes,
			Protos: []Protocol{
				{ID: "k8s", Label: "Kubernetes", Icon: lucide.Boxes, brandKey: "kubernetes"},
				{ID: "docker", Label: "Docker", Icon: lucide.Box, brandKey: "docker"},
				{ID: "podman", Label: "Podman", Icon: lucide.Box, brandKey: "podman"},
				{ID: "nerdctl", Label: "nerdctl", Icon: lucide.Box, brandKey: "containerd"},
			},
		},
	}

	return categories, sqlProtos
}

func GroupID(c session.ConnectionConfig) string {
	if c.GroupId == nil {
		return ""
	}
	return *c.GroupId
}
