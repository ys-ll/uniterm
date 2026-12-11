// Single source of truth for connection-type metadata: display label, icon,
// category and default port for every connection type. The new-connection
// form, the sidebar/start-page type filters, the per-type icons and the
// quick-connect protocol map all derive from this registry — adding a
// connection type means adding one entry here.
//
// Scope: registry entries are connection types (values of config.type) plus
// the runtime-only session/panel kinds (wsl-file, k8s-exec, container-exec)
// that share icon/label metadata but never persist as connections and have no
// new-connection form card. Pure UI tab kinds (workspace, settings, start)
// are not connection types and stay local to their consumers.
import type { Component } from 'vue'
import {
  Activity, AppWindow, ArrowLeftRight, Box, Boxes, Cable, Cloud, Database, DatabaseSearch,
  DatabaseZap, FileBox, FileUp, Folder, FolderOpen, FolderUp, Folders, Globe, HardDrive, Laptop,
  LaptopMinimal, LayoutDashboard, Layers, Monitor, MonitorCloud, MonitorSmartphone,
  MoreHorizontal, Settings, ShipWheel, SquarePlus, SquareTerminal, Terminal, Wrench, Zap,
} from '@lucide/vue'

export type ConnectionCategory = 'terminal' | 'filetransfer' | 'remote' | 'sql' | 'nosql' | 'container' | 'group' | 'other'

export interface ConnectionTypeInfo {
  type: string
  dbType?: string           // SQL family discriminator on the 'database' type
  containerRuntime?: string // discriminator on the 'container' type
  // Static display label (type filters, badges).
  label: string
  // i18n key preferred over `label` where a localized name reads better
  // (new-connection form).
  labelKey?: string
  icon: Component
  // Open-state icon for folder-ish entries (group): shown while expanded.
  iconOpen?: Component
  // Filter category. formHidden runtime kinds carry one too so they group
  // with their family; they are excluded from form/filter projections.
  category: ConnectionCategory
  defaultPort?: number
  // Offered only on Windows (WSL, WSLC).
  windowsOnly?: boolean
  // i18n key for the connection's connect-X context-menu entry.
  connectMenuKey?: string
  // Type without a new-connection form card — either a real connection type
  // opened through context menus (monitor) or a runtime-only session kind
  // that is never persisted as a connection (wsl-file, k8s-exec,
  // container-exec). Icons and labels still resolve from the registry.
  formHidden?: boolean
  // Always visible in the new-connection form's collapsed single row (SQL
  // family only). Unpinned SQL types live behind the row's expand toggle.
  formPinned?: boolean
}

export const CONNECTION_TYPES: ConnectionTypeInfo[] = [
  // Terminal
  { type: 'ssh', label: 'SSH', icon: SquareTerminal, category: 'terminal', defaultPort: 22, connectMenuKey: 'sidebar.connectSSH' },
  { type: 'telnet', label: 'Telnet', icon: Terminal, category: 'terminal', defaultPort: 23, connectMenuKey: 'sidebar.connectTelnet' },
  { type: 'mosh', label: 'Mosh', icon: Zap, category: 'terminal', defaultPort: 22, connectMenuKey: 'sidebar.connectMosh' },
  { type: 'local', label: 'Local', labelKey: 'conn.localTerminal', icon: Laptop, category: 'terminal', connectMenuKey: 'sidebar.connectLocal' },
  { type: 'wsl', label: 'WSL', icon: LaptopMinimal, category: 'terminal', windowsOnly: true, connectMenuKey: 'sidebar.connectWsl' },
  { type: 'serial', label: 'Serial', labelKey: 'serial.title', icon: Cable, category: 'terminal', connectMenuKey: 'sidebar.connectSerial' },
  { type: 'tcp', label: 'TCP', icon: ArrowLeftRight, category: 'terminal', defaultPort: 23, connectMenuKey: 'sidebar.connectTcp' },
  { type: 'web', label: 'Web', labelKey: 'conn.web', icon: Globe, category: 'terminal', connectMenuKey: 'sidebar.connectWeb' },
  // Runtime exec panels inside workspace terminals — never persisted
  { type: 'container-exec', label: 'Container Exec', icon: Box, category: 'terminal', formHidden: true },
  // File transfer
  { type: 'sftp', label: 'SFTP', icon: Folders, category: 'filetransfer', defaultPort: 22, connectMenuKey: 'sidebar.connectSftp' },
  { type: 'scp', label: 'SCP', icon: FileUp, category: 'filetransfer', defaultPort: 22, connectMenuKey: 'sidebar.connectScp' },
  { type: 'ftp', label: 'FTP', icon: FolderUp, category: 'filetransfer', defaultPort: 21, connectMenuKey: 'sidebar.connectFtp' },
  { type: 'smb', label: 'SMB', icon: HardDrive, category: 'filetransfer', defaultPort: 445, connectMenuKey: 'sidebar.connectSmb' },
  { type: 's3', label: 'S3', icon: Cloud, category: 'filetransfer', connectMenuKey: 'sidebar.connectS3' },
  { type: 'webdav', label: 'WebDAV', icon: Globe, category: 'filetransfer', connectMenuKey: 'sidebar.connectWebdav' },
  // Local file browser — a dual-pane view over the local filesystem
  { type: 'local-file', label: 'Local Files', labelKey: 'conn.localFiles', icon: Folder, category: 'filetransfer', connectMenuKey: 'sidebar.connectLocalFile' },
  // WSL file browser — a dual-pane view over //wsl.localhost/<distro>
  { type: 'wsl-file', label: 'WSL Files', labelKey: 'conn.wslFiles', icon: FolderOpen, category: 'filetransfer', windowsOnly: true, connectMenuKey: 'sidebar.connectWslFile' },
  // Container file browser — a runtime view over docker exec/cp, never persisted
  { type: 'container-file', label: 'Container Files', icon: FileBox, category: 'filetransfer', formHidden: true },
  // Remote desktop
  { type: 'rdp', label: 'RDP', icon: Monitor, category: 'remote', defaultPort: 3389, connectMenuKey: 'sidebar.connectRDP' },
  { type: 'vnc', label: 'VNC', icon: MonitorSmartphone, category: 'remote', defaultPort: 5900, connectMenuKey: 'sidebar.connectVNC' },
  { type: 'spice', label: 'SPICE', icon: MonitorCloud, category: 'remote', defaultPort: 5900, connectMenuKey: 'sidebar.connectSPICE' },
  { type: 'x11-desktop', label: 'X11 Desktop', icon: AppWindow, category: 'remote', defaultPort: 22, connectMenuKey: 'sidebar.connectX11Desktop' },
  // SQL family: shared 'database' type with a dbType discriminator
  { type: 'database', dbType: 'mysql', label: 'MySQL', icon: Database, category: 'sql', defaultPort: 3306, connectMenuKey: 'db.connectDB', formPinned: true },
  { type: 'database', dbType: 'postgres', label: 'PostgreSQL', icon: Database, category: 'sql', defaultPort: 5432, connectMenuKey: 'db.connectDB', formPinned: true },
  { type: 'database', dbType: 'oracle', label: 'Oracle', icon: Database, category: 'sql', defaultPort: 1521, connectMenuKey: 'db.connectDB', formPinned: true },
  { type: 'database', dbType: 'sqlserver', label: 'SQL Server', icon: Database, category: 'sql', defaultPort: 1433, connectMenuKey: 'db.connectDB', formPinned: true },
  { type: 'database', dbType: 'sqlite', label: 'SQLite', icon: Database, category: 'sql', connectMenuKey: 'db.connectDB', formPinned: true },
  { type: 'database', dbType: 'rqlite', label: 'rqlite', icon: Database, category: 'sql', defaultPort: 4001, connectMenuKey: 'db.connectDB' },
  { type: 'database', dbType: 'dm', label: 'DM', labelKey: 'db.dm', icon: Database, category: 'sql', defaultPort: 5236, connectMenuKey: 'db.connectDB' },
  { type: 'database', dbType: 'mariadb', label: 'MariaDB', icon: Database, category: 'sql', defaultPort: 3306, connectMenuKey: 'db.connectDB' },
  { type: 'database', dbType: 'tidb', label: 'TiDB', icon: Database, category: 'sql', defaultPort: 4000, connectMenuKey: 'db.connectDB' },
  { type: 'database', dbType: 'oceanbase', label: 'OceanBase', icon: Database, category: 'sql', defaultPort: 2881, connectMenuKey: 'db.connectDB' },
  { type: 'database', dbType: 'doris', label: 'Doris', icon: Database, category: 'sql', defaultPort: 9030, connectMenuKey: 'db.connectDB' },
  { type: 'database', dbType: 'starrocks', label: 'StarRocks', icon: Database, category: 'sql', defaultPort: 9030, connectMenuKey: 'db.connectDB' },
  { type: 'database', dbType: 'gbase8a', label: 'GBase 8a', labelKey: 'db.gbase8a', icon: Database, category: 'sql', defaultPort: 5258, connectMenuKey: 'db.connectDB' },
  { type: 'database', dbType: 'gbase8c', label: 'GBase 8c', labelKey: 'db.gbase8c', icon: Database, category: 'sql', defaultPort: 5432, connectMenuKey: 'db.connectDB' },
  { type: 'database', dbType: 'gbase8s', label: 'GBase 8s', labelKey: 'db.gbase8s', icon: Database, category: 'sql', defaultPort: 9088, connectMenuKey: 'db.connectDB' },
  { type: 'database', dbType: 'greenplum', label: 'Greenplum', icon: Database, category: 'sql', defaultPort: 5432, connectMenuKey: 'db.connectDB' },
  { type: 'database', dbType: 'kingbase', label: 'KingbaseES', labelKey: 'db.kingbase', icon: Database, category: 'sql', defaultPort: 54321, connectMenuKey: 'db.connectDB' },
  { type: 'database', dbType: 'opengauss', label: 'openGauss', icon: Database, category: 'sql', defaultPort: 5432, connectMenuKey: 'db.connectDB' },
  { type: 'database', dbType: 'cockroachdb', label: 'CockroachDB', icon: Database, category: 'sql', defaultPort: 26257, connectMenuKey: 'db.connectDB' },
  { type: 'database', dbType: 'yugabytedb', label: 'YugabyteDB', icon: Database, category: 'sql', defaultPort: 5433, connectMenuKey: 'db.connectDB' },
  { type: 'database', dbType: 'greatsql', label: 'GreatSQL', icon: Database, category: 'sql', defaultPort: 3306, connectMenuKey: 'db.connectDB' },
  { type: 'database', dbType: 'goldendb', label: 'GoldenDB', labelKey: 'db.goldendb', icon: Database, category: 'sql', defaultPort: 3306, connectMenuKey: 'db.connectDB' },
  { type: 'database', dbType: 'highgo', label: 'HighGo', labelKey: 'db.highgo', icon: Database, category: 'sql', defaultPort: 5866, connectMenuKey: 'db.connectDB' },
  { type: 'database', dbType: 'vastbase', label: 'Vastbase', labelKey: 'db.vastbase', icon: Database, category: 'sql', defaultPort: 5432, connectMenuKey: 'db.connectDB' },
  { type: 'database', dbType: 'cloudberry', label: 'Cloudberry', icon: Database, category: 'sql', defaultPort: 5432, connectMenuKey: 'db.connectDB' },
  { type: 'database', dbType: 'clickhouse', label: 'ClickHouse', icon: Database, category: 'sql', defaultPort: 9000, connectMenuKey: 'db.connectDB', formPinned: true },
  // NoSQL: standalone connection types
  { type: 'redis', label: 'Redis', icon: DatabaseZap, category: 'nosql', defaultPort: 6379, connectMenuKey: 'sidebar.connectRedis' },
  { type: 'mongodb', label: 'MongoDB', icon: Layers, category: 'nosql', defaultPort: 27017, connectMenuKey: 'sidebar.connectMongodb' },
  { type: 'elasticsearch', label: 'Elasticsearch', icon: DatabaseSearch, category: 'nosql', defaultPort: 9200, connectMenuKey: 'sidebar.connectElasticsearch' },
  { type: 'opensearch', label: 'OpenSearch', icon: DatabaseSearch, category: 'nosql', defaultPort: 9200, connectMenuKey: 'sidebar.connectElasticsearch' },
  // Containers
  { type: 'k8s', label: 'Kubernetes', icon: ShipWheel, category: 'container', connectMenuKey: 'sidebar.connectK8s' },
  { type: 'container', containerRuntime: 'docker', label: 'Docker', icon: Boxes, category: 'container', connectMenuKey: 'sidebar.connectContainer' },
  { type: 'container', containerRuntime: 'podman', label: 'Podman', icon: Boxes, category: 'container', connectMenuKey: 'sidebar.connectContainer' },
  { type: 'container', containerRuntime: 'nerdctl', label: 'nerdctl', icon: Boxes, category: 'container', connectMenuKey: 'sidebar.connectContainer' },
  { type: 'container', containerRuntime: 'wslc', label: 'WSLC', icon: Boxes, category: 'container', windowsOnly: true, connectMenuKey: 'sidebar.connectContainer' },
  // Registry-only: monitor connections are opened from the SSH context menu,
  // not created in the form, and carry no default port.
  { type: 'monitor', label: 'Monitor', icon: Activity, category: 'other', connectMenuKey: 'sidebar.connectMonitor', formHidden: true },
  // Pure UI tab kinds — no connection session behind them, icon/label only.
  { type: 'workspace', label: 'Workspace', icon: LayoutDashboard, category: 'other', formHidden: true, connectMenuKey: 'workspace.openSaved' },
  { type: 'settings', label: 'Settings', icon: Settings, category: 'other', formHidden: true },
  { type: 'netscan', label: 'Network Scan', icon: Activity, category: 'other', formHidden: true },
  { type: 'tools', label: 'Tools', icon: Wrench, category: 'other', formHidden: true },
  { type: 'start', label: 'Start', icon: SquarePlus, category: 'other', formHidden: true },
  // Connection groups (directories): sidebar tree headers and start-page
  // group cards. Not a persisted connection type; carries the closed/open
  // folder icon pair so every consumer renders groups the same way. Its own
  // category owns the color (see CATEGORY_META).
  { type: 'group', label: 'Group', labelKey: 'conn.group', icon: Folder, iconOpen: FolderOpen, category: 'group', formHidden: true },
]

export const CATEGORY_ORDER: ConnectionCategory[] = ['terminal', 'filetransfer', 'remote', 'sql', 'nosql', 'container']

// Category titles + icons, used by the new-connection form sidebar and the
// two-level type filter menus. `color` tints every connection icon of the
// category (sidebar tree rows + start-page cards) — the category owns the
// hue, individual types don't. Every category has a dedicated --cat-* CSS
// variable (defined per theme in style.css); none reuse the semantic
// --accent/--success/--warning or text colors.
export const CATEGORY_META: Record<ConnectionCategory, { labelKey: string; icon: Component; color: string }> = {
  terminal: { labelKey: 'conn.categoryTerminal', icon: SquareTerminal, color: 'var(--cat-terminal)' },
  filetransfer: { labelKey: 'conn.categoryFileTransfer', icon: FolderUp, color: 'var(--cat-filetransfer)' },
  remote: { labelKey: 'conn.categoryRemote', icon: Monitor, color: 'var(--cat-remote)' },
  sql: { labelKey: 'db.categorySQL', icon: Database, color: 'var(--cat-sql)' },
  nosql: { labelKey: 'db.categoryNoSQL', icon: DatabaseZap, color: 'var(--cat-nosql)' },
  container: { labelKey: 'conn.categoryContainer', icon: Boxes, color: 'var(--cat-container)' },
  group: { labelKey: 'conn.group', icon: Folder, color: 'var(--cat-group)' },
  other: { labelKey: 'conn.categoryOther', icon: MoreHorizontal, color: 'var(--cat-other)' },
}

// Filter key for an entry: plain type, or `database:<dbType>` /
// `container:<runtime>` for discriminated subtypes — the same shape the type
// filters store in settings.
export function typeFilterKey(info: ConnectionTypeInfo): string {
  if (info.dbType) return `${info.type}:${info.dbType}`
  if (info.containerRuntime) return `${info.type}:${info.containerRuntime}`
  return info.type
}

export function connectionTypeInfo(type: string): ConnectionTypeInfo | undefined {
  return CONNECTION_TYPES.find(t => t.type === type)
}

// Icon for a config/panel-like object. Discriminated subtypes of a base type
// share the same icon, so a type-level lookup is enough.
export function connectionTypeIcon(config: { type?: string } | null | undefined): Component | undefined {
  return connectionTypeInfo(config?.type ?? '')?.icon
}

// Icon for a bare type/kind string (tab.type, panel.type).
export function connectionTypeIconOfKind(type: string | null | undefined): Component | undefined {
  return connectionTypeInfo(type ?? '')?.icon
}

// Icon color for a config-like object: its category's color. Undefined when
// the type is unknown (callers fall back to their neutral icon color).
export function connectionTypeColor(config: { type?: string } | null | undefined): string | undefined {
  return connectionTypeColorOfKind(config?.type ?? '')
}

// Icon color for a bare type/kind string (tab.type, panel.type, 'group').
export function connectionTypeColorOfKind(type: string | null | undefined): string | undefined {
  const info = connectionTypeInfo(type ?? '')
  return info ? CATEGORY_META[info.category].color : undefined
}

// Folder icon for connection groups: closed while collapsed, open while
// expanded. Pair partner of the 'group' registry entry's icon/iconOpen.
export function connectionGroupIcon(expanded: boolean): Component {
  return expanded ? FolderOpen : Folder
}

// Label for a filter key ('database:mysql', 'container:docker', 'redis', ...).
// Returns undefined when the key is unknown so callers can fall back.
export function connectionTypeLabel(key: string): string | undefined {
  return CONNECTION_TYPES.find(t => typeFilterKey(t) === key)?.label
}

// Label the new-connection form displays for an entry (localized when available).
export function connectionTypeFormLabel(info: ConnectionTypeInfo, t: (key: string) => string): string {
  return info.labelKey ? t(info.labelKey) : info.label
}

export const SQL_DB_TYPES = CONNECTION_TYPES
  .filter(t => t.type === 'database' && t.dbType)
  .map(t => t.dbType!)

export function isSqlDbType(dbType?: string): boolean {
  return !!dbType && (SQL_DB_TYPES.includes(dbType) || dbType.startsWith('jdbc_'))
}

export function defaultPortFor(type: string, dbType?: string): number | undefined {
  const info = dbType
    ? CONNECTION_TYPES.find(t => t.type === type && t.dbType === dbType)
    : CONNECTION_TYPES.find(t => t.type === type)
  return info?.defaultPort
}
