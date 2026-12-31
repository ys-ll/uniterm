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
import type { IconColorKey } from './iconPalette'
import { iconColorValue } from './iconPalette'
import { customIconComponent } from './iconCatalog'
import {
  Activity, AppWindow, ArrowLeftRight, Box, Boxes, Cable, Cloud, CloudUpload, Database,
  DatabaseZap, FileBox, FileUp, Folder, FolderOpen, FolderUp, Folders, Globe, HardDrive, Laptop,
  LaptopMinimal, LayoutDashboard, Monitor, MonitorCloud, MonitorSmartphone,
  MonitorCog, MoreHorizontal, NotebookPen, Settings, SquarePlus, SquareTerminal, Terminal, Wrench, Zap,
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
  { type: 'winrm', label: 'WinRM', icon: MonitorCog, category: 'terminal', defaultPort: 5985, connectMenuKey: 'sidebar.connectWinrm' },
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
  { type: 'webdav', label: 'WebDAV', icon: CloudUpload, category: 'filetransfer', connectMenuKey: 'sidebar.connectWebdav' },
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
  { type: 'database', dbType: 'mysql', label: 'MySQL', icon: BrandMysql, category: 'sql', defaultPort: 3306, connectMenuKey: 'db.connectDB', formPinned: true },
  { type: 'database', dbType: 'postgres', label: 'PostgreSQL', icon: BrandPostgresql, category: 'sql', defaultPort: 5432, connectMenuKey: 'db.connectDB', formPinned: true },
  { type: 'database', dbType: 'oracle', label: 'Oracle', icon: BrandOracle, category: 'sql', defaultPort: 1521, connectMenuKey: 'db.connectDB', formPinned: true },
  { type: 'database', dbType: 'sqlserver', label: 'SQL Server', icon: BrandSqlserver, category: 'sql', defaultPort: 1433, connectMenuKey: 'db.connectDB', formPinned: true },
  { type: 'database', dbType: 'sqlite', label: 'SQLite', icon: BrandSqlite, category: 'sql', connectMenuKey: 'db.connectDB', formPinned: true },
  { type: 'database', dbType: 'rqlite', label: 'rqlite', icon: BrandRqlite, category: 'sql', defaultPort: 4001, connectMenuKey: 'db.connectDB' },
  { type: 'database', dbType: 'dm', label: 'DM', labelKey: 'db.dm', icon: BrandDameng, category: 'sql', defaultPort: 5236, connectMenuKey: 'db.connectDB' },
  { type: 'database', dbType: 'mariadb', label: 'MariaDB', icon: BrandMariadb, category: 'sql', defaultPort: 3306, connectMenuKey: 'db.connectDB' },
  { type: 'database', dbType: 'tidb', label: 'TiDB', icon: BrandTidb, category: 'sql', defaultPort: 4000, connectMenuKey: 'db.connectDB' },
  { type: 'database', dbType: 'oceanbase', label: 'OceanBase', icon: BrandOceanbase, category: 'sql', defaultPort: 2881, connectMenuKey: 'db.connectDB' },
  { type: 'database', dbType: 'doris', label: 'Doris', icon: BrandApachedoris, category: 'sql', defaultPort: 9030, connectMenuKey: 'db.connectDB' },
  { type: 'database', dbType: 'starrocks', label: 'StarRocks', icon: BrandStarrocks, category: 'sql', defaultPort: 9030, connectMenuKey: 'db.connectDB' },
  { type: 'database', dbType: 'gbase8a', label: 'GBase 8a', labelKey: 'db.gbase8a', icon: BrandGbase, category: 'sql', defaultPort: 5258, connectMenuKey: 'db.connectDB' },
  { type: 'database', dbType: 'gbase8c', label: 'GBase 8c', labelKey: 'db.gbase8c', icon: BrandGbase, category: 'sql', defaultPort: 5432, connectMenuKey: 'db.connectDB' },
  { type: 'database', dbType: 'gbase8s', label: 'GBase 8s', labelKey: 'db.gbase8s', icon: BrandGbase, category: 'sql', defaultPort: 9088, connectMenuKey: 'db.connectDB' },
  { type: 'database', dbType: 'greenplum', label: 'Greenplum', icon: BrandGreenplum, category: 'sql', defaultPort: 5432, connectMenuKey: 'db.connectDB' },
  { type: 'database', dbType: 'kingbase', label: 'KingbaseES', labelKey: 'db.kingbase', icon: BrandKingbase, category: 'sql', defaultPort: 54321, connectMenuKey: 'db.connectDB' },
  { type: 'database', dbType: 'opengauss', label: 'openGauss', icon: BrandOpengauss, category: 'sql', defaultPort: 5432, connectMenuKey: 'db.connectDB' },
  { type: 'database', dbType: 'cockroachdb', label: 'CockroachDB', icon: BrandCockroachdb, category: 'sql', defaultPort: 26257, connectMenuKey: 'db.connectDB' },
  { type: 'database', dbType: 'yugabytedb', label: 'YugabyteDB', icon: BrandYugabytedb, category: 'sql', defaultPort: 5433, connectMenuKey: 'db.connectDB' },
  { type: 'database', dbType: 'greatsql', label: 'GreatSQL', icon: BrandGreatsql, category: 'sql', defaultPort: 3306, connectMenuKey: 'db.connectDB' },
  { type: 'database', dbType: 'goldendb', label: 'GoldenDB', labelKey: 'db.goldendb', icon: BrandGoldendb, category: 'sql', defaultPort: 3306, connectMenuKey: 'db.connectDB' },
  { type: 'database', dbType: 'highgo', label: 'HighGo', labelKey: 'db.highgo', icon: BrandHighgo, category: 'sql', defaultPort: 5866, connectMenuKey: 'db.connectDB' },
  { type: 'database', dbType: 'vastbase', label: 'Vastbase', labelKey: 'db.vastbase', icon: BrandVastbase, category: 'sql', defaultPort: 5432, connectMenuKey: 'db.connectDB' },
  { type: 'database', dbType: 'cloudberry', label: 'Cloudberry', icon: BrandCloudberry, category: 'sql', defaultPort: 5432, connectMenuKey: 'db.connectDB' },
  { type: 'database', dbType: 'clickhouse', label: 'ClickHouse', icon: BrandClickhouse, category: 'sql', defaultPort: 9000, connectMenuKey: 'db.connectDB', formPinned: true },
  // NoSQL: standalone connection types
  { type: 'redis', label: 'Redis', icon: BrandRedis, category: 'nosql', defaultPort: 6379, connectMenuKey: 'sidebar.connectRedis' },
  { type: 'valkey', label: 'Valkey', icon: BrandValkey, category: 'nosql', defaultPort: 6379, connectMenuKey: 'sidebar.connectRedis' },
  { type: 'mongodb', label: 'MongoDB', icon: BrandMongodb, category: 'nosql', defaultPort: 27017, connectMenuKey: 'sidebar.connectMongodb' },
  { type: 'elasticsearch', label: 'Elasticsearch', icon: BrandElasticsearch, category: 'nosql', defaultPort: 9200, connectMenuKey: 'sidebar.connectElasticsearch' },
  { type: 'opensearch', label: 'OpenSearch', icon: BrandOpensearch, category: 'nosql', defaultPort: 9200, connectMenuKey: 'sidebar.connectElasticsearch' },
  // Containers
  { type: 'k8s', label: 'Kubernetes', icon: BrandKubernetes, category: 'container', connectMenuKey: 'sidebar.connectK8s' },
  { type: 'container', containerRuntime: 'docker', label: 'Docker', icon: BrandDocker, category: 'container', connectMenuKey: 'sidebar.connectContainer' },
  { type: 'container', containerRuntime: 'podman', label: 'Podman', icon: BrandPodman, category: 'container', connectMenuKey: 'sidebar.connectContainer' },
  { type: 'container', containerRuntime: 'nerdctl', label: 'nerdctl', icon: BrandContainerd, category: 'container', connectMenuKey: 'sidebar.connectContainer' },
  { type: 'container', containerRuntime: 'wslc', label: 'WSLC', icon: Boxes, category: 'container', windowsOnly: true, connectMenuKey: 'sidebar.connectContainer' },
  // Registry-only: monitor connections are opened from the SSH context menu,
  // not created in the form, and carry no default port.
  { type: 'monitor', label: 'Monitor', icon: Activity, category: 'other', connectMenuKey: 'sidebar.connectMonitor', formHidden: true },
  // Pure UI tab kinds — no connection session behind them, icon/label only.
  { type: 'workspace', label: 'Workspace', icon: LayoutDashboard, category: 'other', formHidden: true, connectMenuKey: 'workspace.openSaved' },
  { type: 'settings', label: 'Settings', icon: Settings, category: 'other', formHidden: true },
  { type: 'netscan', label: 'Network Scan', icon: Activity, category: 'other', formHidden: true },
  { type: 'tools', label: 'Tools', icon: Wrench, category: 'other', formHidden: true },
  { type: 'note', label: 'Note', icon: NotebookPen, category: 'other', formHidden: true },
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

// Icon for a config/panel-like object. Discriminated subtypes ('database'
// with dbType, 'container' with containerRuntime) each carry their own brand
// icon, so the lookup must match the discriminator before falling back to
// the first entry of the base type.
export function connectionTypeIcon(
  config: { type?: string; dbType?: string; containerRuntime?: string } | null | undefined
): Component | undefined {
  const type = config?.type
  if (!type) return undefined
  const sub = config?.dbType || config?.containerRuntime
  if (sub) {
    // JDBC plugin connections carry a dynamic "jdbc_<id>" dbType with no
    // registry entry — resolve the brand icon configured on the plugin, or
    // fall back to the plain Database glyph.
    if (type === 'database' && sub.startsWith('jdbc_')) return jdbcPluginIcon(sub) ?? Database
    const hit = CONNECTION_TYPES.find(t => t.type === type && (t.dbType === sub || t.containerRuntime === sub))
    if (hit) return hit.icon
  }
  return CONNECTION_TYPES.find(t => t.type === type)?.icon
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

// Group icon: a custom catalog icon overrides the folder pair and is shown
// in both states; otherwise the folder switches between closed/open.
export function resolveGroupIcon(group: { icon?: string } | null | undefined, expanded: boolean): Component {
  return customIconComponent(group?.icon) ?? connectionGroupIcon(expanded)
}

export function connectionGroupColor(color: string | undefined): string {
  return iconColorValue(color) || CATEGORY_META.group.color
}

// ── JDBC plugin display names + icons ───────────────────────────────────────
// JDBC plugin connections carry dynamic dbTypes ("jdbc_<id>") that have no
// registry entry, so their display names and brand icon keys (chosen by the
// user in the plugin config) are registered here at startup and on every
// plugin edit. Filter menus and triggers consult this map instead of showing
// the raw dbType.
interface JdbcPluginDisplay {
  name: string
  icon?: string
}

const jdbcPluginDisplays = new Map<string, JdbcPluginDisplay>()

export function setJDBCPluginLabels(plugins: { dbType: string; name: string; icon?: string; enabled?: boolean }[]): void {
  jdbcPluginDisplays.clear()
  for (const p of plugins) {
    if (p.name || p.icon) {
      jdbcPluginDisplays.set(p.dbType, {
        name: p.name,
        icon: p.icon && BRAND_ICON_BY_KEY[p.icon] ? p.icon : undefined,
      })
    }
  }
}

export function jdbcPluginLabel(dbType: string): string | undefined {
  return jdbcPluginDisplays.get(dbType)?.name || undefined
}

export function jdbcPluginIcon(dbType: string): Component | undefined {
  const key = jdbcPluginDisplays.get(dbType)?.icon
  return key ? BRAND_ICON_BY_KEY[key] : undefined
}

// Brand icon key configured on the JDBC plugin (undefined when unset).
export function jdbcPluginIconKey(dbType: string): string | undefined {
  return jdbcPluginDisplays.get(dbType)?.icon
}

// Resolve a brand icon key to its component; undefined for empty/unknown keys
// so callers can fall back to the generic Database glyph.
export function brandIcon(key: string | undefined): Component | undefined {
  return key ? BRAND_ICON_BY_KEY[key] : undefined
}

// Label for a filter key ('database:mysql', 'container:docker', 'redis', ...).
// Returns undefined when the key is unknown so callers can fall back.
export function connectionTypeLabel(key: string): string | undefined {
  const hit = CONNECTION_TYPES.find(t => typeFilterKey(t) === key)?.label
  if (hit) return hit
  if (key.startsWith('database:jdbc_')) return jdbcPluginDisplays.get(key.slice('database:'.length))?.name || undefined
  return undefined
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

// ── Brand icons ──────────────────────────────────────────────────────────────
// Brand glyphs live as plain Vue components under ../components/icons/brand/.
// Each one follows the Lucide
// component contract — optional `size` prop, currentColor fill, 1em default —
// so the registry's `icon` field holds them directly and every consumer
// renders <component :is="icon"> with no brand-specific plumbing.
import BrandAlibabacloud from '../components/icons/brand/BrandAlibabacloud.vue'
import BrandAlmalinux from '../components/icons/brand/BrandAlmalinux.vue'
import BrandAlpinelinux from '../components/icons/brand/BrandAlpinelinux.vue'
import BrandAnolis from '../components/icons/brand/BrandAnolis.vue'
import BrandApachedoris from '../components/icons/brand/BrandApachedoris.vue'
import BrandApachehive from '../components/icons/brand/BrandApachehive.vue'
import BrandApacheimpala from '../components/icons/brand/BrandApacheimpala.vue'
import BrandApachespark from '../components/icons/brand/BrandApachespark.vue'
import BrandApple from '../components/icons/brand/BrandApple.vue'
import BrandArchlinux from '../components/icons/brand/BrandArchlinux.vue'
import BrandBash from '../components/icons/brand/BrandBash.vue'
import BrandCentos from '../components/icons/brand/BrandCentos.vue'
import BrandCisco from '../components/icons/brand/BrandCisco.vue'
import BrandClearlinux from '../components/icons/brand/BrandClearlinux.vue'
import BrandClickhouse from '../components/icons/brand/BrandClickhouse.vue'
import BrandCloudberry from '../components/icons/brand/BrandCloudberry.vue'
import BrandCockroachdb from '../components/icons/brand/BrandCockroachdb.vue'
import BrandContainerd from '../components/icons/brand/BrandContainerd.vue'
import BrandCtyunos from '../components/icons/brand/BrandCtyunos.vue'
import BrandDameng from '../components/icons/brand/BrandDameng.vue'
import BrandDb2 from '../components/icons/brand/BrandDb2.vue'
import BrandDebian from '../components/icons/brand/BrandDebian.vue'
import BrandDeepin from '../components/icons/brand/BrandDeepin.vue'
import BrandDerby from '../components/icons/brand/BrandDerby.vue'
import BrandDocker from '../components/icons/brand/BrandDocker.vue'
import BrandDragonflybsd from '../components/icons/brand/BrandDragonflybsd.vue'
import BrandElasticsearch from '../components/icons/brand/BrandElasticsearch.vue'
import BrandElementary from '../components/icons/brand/BrandElementary.vue'
import BrandFedora from '../components/icons/brand/BrandFedora.vue'
import BrandFirebird from '../components/icons/brand/BrandFirebird.vue'
import BrandFish from '../components/icons/brand/BrandFish.vue'
import BrandFortinet from '../components/icons/brand/BrandFortinet.vue'
import BrandFreebsd from '../components/icons/brand/BrandFreebsd.vue'
import BrandGitbash from '../components/icons/brand/BrandGitbash.vue'
import BrandGbase from '../components/icons/brand/BrandGbase.vue'
import BrandGentoo from '../components/icons/brand/BrandGentoo.vue'
import BrandGoldendb from '../components/icons/brand/BrandGoldendb.vue'
import BrandGreatsql from '../components/icons/brand/BrandGreatsql.vue'
import BrandGreenplum from '../components/icons/brand/BrandGreenplum.vue'
import BrandH2 from '../components/icons/brand/BrandH2.vue'
import BrandH3c from '../components/icons/brand/BrandH3c.vue'
import BrandHighgo from '../components/icons/brand/BrandHighgo.vue'
import BrandHillstone from '../components/icons/brand/BrandHillstone.vue'
import BrandHpe from '../components/icons/brand/BrandHpe.vue'
import BrandHsqldb from '../components/icons/brand/BrandHsqldb.vue'
import BrandHuawei from '../components/icons/brand/BrandHuawei.vue'
import BrandInformix from '../components/icons/brand/BrandInformix.vue'
import BrandInspur from '../components/icons/brand/BrandInspur.vue'
import BrandJuniper from '../components/icons/brand/BrandJuniper.vue'
import BrandKalilinux from '../components/icons/brand/BrandKalilinux.vue'
import BrandKingbase from '../components/icons/brand/BrandKingbase.vue'
import BrandKubernetes from '../components/icons/brand/BrandKubernetes.vue'
import BrandKylinos from '../components/icons/brand/BrandKylinos.vue'
import BrandKylinsec from '../components/icons/brand/BrandKylinsec.vue'
import BrandLinux from '../components/icons/brand/BrandLinux.vue'
import BrandLinuxmint from '../components/icons/brand/BrandLinuxmint.vue'
import BrandLinxos from '../components/icons/brand/BrandLinxos.vue'
import BrandManjaro from '../components/icons/brand/BrandManjaro.vue'
import BrandMariadb from '../components/icons/brand/BrandMariadb.vue'
import BrandMikrotik from '../components/icons/brand/BrandMikrotik.vue'
import BrandMongodb from '../components/icons/brand/BrandMongodb.vue'
import BrandMysql from '../components/icons/brand/BrandMysql.vue'
import BrandNeokylin from '../components/icons/brand/BrandNeokylin.vue'
import BrandNetbsd from '../components/icons/brand/BrandNetbsd.vue'
import BrandNewstart from '../components/icons/brand/BrandNewstart.vue'
import BrandNfsdesktop from '../components/icons/brand/BrandNfsdesktop.vue'
import BrandNixos from '../components/icons/brand/BrandNixos.vue'
import BrandOceanbase from '../components/icons/brand/BrandOceanbase.vue'
import BrandOpenbsd from '../components/icons/brand/BrandOpenbsd.vue'
import BrandOpencloudos from '../components/icons/brand/BrandOpencloudos.vue'
import BrandOpeneuler from '../components/icons/brand/BrandOpeneuler.vue'
import BrandOpengauss from '../components/icons/brand/BrandOpengauss.vue'
import BrandOpensearch from '../components/icons/brand/BrandOpensearch.vue'
import BrandOpensuse from '../components/icons/brand/BrandOpensuse.vue'
import BrandOracle from '../components/icons/brand/BrandOracle.vue'
import BrandPaloalto from '../components/icons/brand/BrandPaloalto.vue'
import BrandPhoton from '../components/icons/brand/BrandPhoton.vue'
import BrandPodman from '../components/icons/brand/BrandPodman.vue'
import BrandPopos from '../components/icons/brand/BrandPopos.vue'
import BrandPowershell from '../components/icons/brand/BrandPowershell.vue'
import BrandPostgresql from '../components/icons/brand/BrandPostgresql.vue'
import BrandPresto from '../components/icons/brand/BrandPresto.vue'
import BrandQuestdb from '../components/icons/brand/BrandQuestdb.vue'
import BrandRedflag from '../components/icons/brand/BrandRedflag.vue'
import BrandRedhat from '../components/icons/brand/BrandRedhat.vue'
import BrandRedis from '../components/icons/brand/BrandRedis.vue'
import BrandRedshift from '../components/icons/brand/BrandRedshift.vue'
import BrandRockylinux from '../components/icons/brand/BrandRockylinux.vue'
import BrandRqlite from '../components/icons/brand/BrandRqlite.vue'
import BrandRuijie from '../components/icons/brand/BrandRuijie.vue'
import BrandSap from '../components/icons/brand/BrandSap.vue'
import BrandSinglestore from '../components/icons/brand/BrandSinglestore.vue'
import BrandSlackware from '../components/icons/brand/BrandSlackware.vue'
import BrandSnowflake from '../components/icons/brand/BrandSnowflake.vue'
import BrandSolaris from '../components/icons/brand/BrandSolaris.vue'
import BrandSqlite from '../components/icons/brand/BrandSqlite.vue'
import BrandSqlserver from '../components/icons/brand/BrandSqlserver.vue'
import BrandStarrocks from '../components/icons/brand/BrandStarrocks.vue'
import BrandTencentos from '../components/icons/brand/BrandTencentos.vue'
import BrandTeradata from '../components/icons/brand/BrandTeradata.vue'
import BrandTidb from '../components/icons/brand/BrandTidb.vue'
import BrandTimescaledb from '../components/icons/brand/BrandTimescaledb.vue'
import BrandTrino from '../components/icons/brand/BrandTrino.vue'
import BrandUbuntu from '../components/icons/brand/BrandUbuntu.vue'
import BrandUos from '../components/icons/brand/BrandUos.vue'
import BrandValkey from '../components/icons/brand/BrandValkey.vue'
import BrandVastbase from '../components/icons/brand/BrandVastbase.vue'
import BrandVertica from '../components/icons/brand/BrandVertica.vue'
import BrandVoidlinux from '../components/icons/brand/BrandVoidlinux.vue'
import BrandWindows11 from '../components/icons/brand/BrandWindows11.vue'
import BrandYashandb from '../components/icons/brand/BrandYashandb.vue'
import BrandYugabytedb from '../components/icons/brand/BrandYugabytedb.vue'
import BrandZsh from '../components/icons/brand/BrandZsh.vue'
import BrandZyxel from '../components/icons/brand/BrandZyxel.vue'

// Brand icon keys selectable for JDBC plugins. Keys are stable identifiers
// persisted in jdbc_plugins.json — never rename one without keeping an alias.
export const BRAND_ICON_BY_KEY: Record<string, Component> = {
  mysql: BrandMysql,
  mariadb: BrandMariadb,
  postgres: BrandPostgresql,
  oracle: BrandOracle,
  sqlserver: BrandSqlserver,
  sqlite: BrandSqlite,
  rqlite: BrandRqlite,
  dm: BrandDameng,
  tidb: BrandTidb,
  oceanbase: BrandOceanbase,
  doris: BrandApachedoris,
  starrocks: BrandStarrocks,
  gbase: BrandGbase,
  greenplum: BrandGreenplum,
  kingbase: BrandKingbase,
  opengauss: BrandOpengauss,
  cockroachdb: BrandCockroachdb,
  yugabytedb: BrandYugabytedb,
  greatsql: BrandGreatsql,
  goldendb: BrandGoldendb,
  highgo: BrandHighgo,
  vastbase: BrandVastbase,
  cloudberry: BrandCloudberry,
  clickhouse: BrandClickhouse,
  redshift: BrandRedshift,
  hive: BrandApachehive,
  impala: BrandApacheimpala,
  derby: BrandDerby,
  firebird: BrandFirebird,
  h2: BrandH2,
  hsqldb: BrandHsqldb,
  db2: BrandDb2,
  informix: BrandInformix,
  presto: BrandPresto,
  questdb: BrandQuestdb,
  sap: BrandSap,
  singlestore: BrandSinglestore,
  snowflake: BrandSnowflake,
  spark: BrandApachespark,
  teradata: BrandTeradata,
  timescaledb: BrandTimescaledb,
  trino: BrandTrino,
  vertica: BrandVertica,
  yashandb: BrandYashandb,
}

// Selector options for the JDBC plugin editor (tech names stay untranslated).
export const BRAND_ICON_OPTIONS: { key: string; label: string }[] = [
  { key: 'mysql', label: 'MySQL' },
  { key: 'mariadb', label: 'MariaDB' },
  { key: 'postgres', label: 'PostgreSQL' },
  { key: 'oracle', label: 'Oracle' },
  { key: 'sqlserver', label: 'SQL Server' },
  { key: 'sqlite', label: 'SQLite' },
  { key: 'rqlite', label: 'rqlite' },
  { key: 'dm', label: 'DM' },
  { key: 'tidb', label: 'TiDB' },
  { key: 'oceanbase', label: 'OceanBase' },
  { key: 'doris', label: 'Doris' },
  { key: 'starrocks', label: 'StarRocks' },
  { key: 'gbase', label: 'GBase' },
  { key: 'greenplum', label: 'Greenplum' },
  { key: 'kingbase', label: 'KingbaseES' },
  { key: 'opengauss', label: 'openGauss' },
  { key: 'cockroachdb', label: 'CockroachDB' },
  { key: 'yugabytedb', label: 'YugabyteDB' },
  { key: 'greatsql', label: 'GreatSQL' },
  { key: 'goldendb', label: 'GoldenDB' },
  { key: 'highgo', label: 'HighGo' },
  { key: 'vastbase', label: 'Vastbase' },
  { key: 'cloudberry', label: 'Cloudberry' },
  { key: 'clickhouse', label: 'ClickHouse' },
  { key: 'redshift', label: 'Amazon Redshift' },
  { key: 'hive', label: 'Apache Hive' },
  { key: 'impala', label: 'Apache Impala' },
  { key: 'derby', label: 'Derby' },
  { key: 'firebird', label: 'Firebird' },
  { key: 'h2', label: 'H2' },
  { key: 'hsqldb', label: 'HSQLDB' },
  { key: 'db2', label: 'IBM Db2' },
  { key: 'informix', label: 'Informix' },
  { key: 'presto', label: 'PrestoDB' },
  { key: 'questdb', label: 'QuestDB' },
  { key: 'sap', label: 'SAP' },
  { key: 'singlestore', label: 'SingleStore' },
  { key: 'snowflake', label: 'Snowflake' },
  { key: 'spark', label: 'Spark SQL' },
  { key: 'teradata', label: 'Teradata' },
  { key: 'timescaledb', label: 'TimescaleDB' },
  { key: 'trino', label: 'Trino' },
  { key: 'vertica', label: 'Vertica' },
  { key: 'yashandb', label: 'YashanDB' },
].sort((a, b) => a.label.localeCompare(b.label, 'en', { sensitivity: 'base' }))
import { detectPlatformSync, type UiPlatform } from './platform'

// OS keys are the distro ids the backend's SSH detection emits (backend
// ssh_distro.go normalizeDistroID / classifySSHVendor): banner-derived
// windows + network-device vendor ids, and os-release-derived distro ids.
// Distros without their own mark either map to the generic `linux` mark here
// (Linux family) or have no entry and keep the registry's Lucide icon — no
// letter tiles.
export const OS_BRAND_ICONS: Record<string, Component> = {
  // OS-level
  windows: BrandWindows11,
  macos: BrandApple,
  linux: BrandLinux,
  freebsd: BrandFreebsd,
  openbsd: BrandOpenbsd,
  netbsd: BrandNetbsd,
  dragonflybsd: BrandDragonflybsd,
  solaris: BrandSolaris, // Solaris / illumos (os-release ID=solaris or uname SunOS)
  // Linux distributions
  ubuntu: BrandUbuntu,
  debian: BrandDebian,
  centos: BrandCentos,
  rocky: BrandRockylinux,
  fedora: BrandFedora,
  arch: BrandArchlinux,
  alpine: BrandAlpinelinux,
  opensuse: BrandOpensuse,
  redhat: BrandRedhat,
  almalinux: BrandAlmalinux,
  oracle: BrandOracle,
  kali: BrandKalilinux,
  deepin: BrandDeepin,
  openeuler: BrandOpeneuler,
  euleros: BrandOpeneuler, // EulerOS — shares the openEuler mark
  hce: BrandOpeneuler,     // Huawei Cloud EulerOS (ID=hce)
  alinux: BrandAlibabacloud,
  amazon: BrandLinux, // Amazon Linux — no square brand mark, generic Linux
  // Kylin families. The two vendor marks (traced from their published brand
  // imagery) are distinct logos — KylinOS is the low-poly qilin, NeoKylin the
  // brush-stroke qilin — so they keep separate marks.
  kylin: BrandKylinos,     // KylinOS / openKylin
  neokylin: BrandNeokylin, // NeoKylin
  kylinsec: BrandKylinsec, // KylinSec (ID=kylinsec)
  opencloudos: BrandOpencloudos,
  tencentos: BrandTencentos,
  ctyunos: BrandCtyunos,
  clearlinux: BrandClearlinux,
  anolis: BrandAnolis,     // Anolis OS
  uos: BrandUos,           // UnionTech OS (UOS)
  nfsdesktop: BrandNfsdesktop, // NFS China 方德 (os-release ID=nfsdesktop)
  redflag: BrandRedflag,   // Red Flag / Asianux (ID=redflag, asianux)
  newstart: BrandNewstart, // NewStart CGSL (ID=newstart, cgsl)
  linxos: BrandLinxos,     // LinxOS (ID=linx, linxos)
  // keyarchos and loongnix are detected but have no standalone mark; they
  // intentionally fall back to the default SSH icon.
  linuxmint: BrandLinuxmint,
  popos: BrandPopos,
  elementary: BrandElementary,
  manjaro: BrandManjaro,
  gentoo: BrandGentoo,
  nixos: BrandNixos,
  voidlinux: BrandVoidlinux,
  slackware: BrandSlackware,
  photon: BrandPhoton,
  // Network-device vendors
  cisco: BrandCisco,
  juniper: BrandJuniper,
  huawei: BrandHuawei,
  h3c: BrandH3c,
  hpe: BrandHpe,
  mikrotik: BrandMikrotik,
  fortinet: BrandFortinet,
  paloalto: BrandPaloalto,
  zyxel: BrandZyxel,
  ruijie: BrandRuijie,
  inspur: BrandInspur, // Inspur INOP network switches
  hillstone: BrandHillstone,
}

// ── Automatic icon colors ──────────────────────────────────────────────────
// Brand colors are expressed as palette keys (see iconPalette) so every icon
// tint resolves to one of the standard 10 colors; unknown/neutral brands fall
// through to their category color.
export const OS_BRAND_COLORS: Record<string, IconColorKey> = {
  // OS-level
  windows: 'blue',
  macos: 'gray',
  linux: 'yellow',
  freebsd: 'red',
  openbsd: 'yellow',
  netbsd: 'orange',
  dragonflybsd: 'orange',
  solaris: 'orange',
  // Linux distributions
  ubuntu: 'orange',
  debian: 'red',
  centos: 'purple',
  rocky: 'green',
  fedora: 'blue',
  arch: 'blue',
  alpine: 'blue',
  opensuse: 'green',
  redhat: 'red',
  almalinux: 'orange',
  oracle: 'red',
  kali: 'blue',
  deepin: 'blue',
  openeuler: 'blue',
  euleros: 'blue',
  hce: 'blue',
  alinux: 'orange',
  amazon: 'orange',
  kylin: 'blue',
  neokylin: 'blue',
  kylinsec: 'blue',
  opencloudos: 'blue',
  tencentos: 'blue',
  ctyunos: 'blue',
  clearlinux: 'cyan',
  anolis: 'green',
  uos: 'blue',
  nfsdesktop: 'blue',
  redflag: 'red',
  newstart: 'red',
  linxos: 'blue',
  linuxmint: 'green',
  popos: 'cyan',
  elementary: 'blue',
  manjaro: 'green',
  gentoo: 'purple',
  nixos: 'blue',
  voidlinux: 'green',
  slackware: 'blue',
  photon: 'pink',
  // Network-device vendors
  cisco: 'cyan',
  juniper: 'green',
  huawei: 'red',
  h3c: 'red',
  hpe: 'green',
  mikrotik: 'gray',
  fortinet: 'red',
  paloalto: 'orange',
  zyxel: 'blue',
  ruijie: 'red',
  inspur: 'blue', // Inspur
  hillstone: 'blue', // Hillstone Networks
}

// Database brand colors keyed by registry dbType and by JDBC plugin brand
// icon key (the two share the same names for the types covered here).
export const DB_BRAND_COLORS: Record<string, IconColorKey> = {
  mysql: 'cyan',
  postgres: 'blue',
  oracle: 'red',
  sqlserver: 'red',
  sqlite: 'blue',
  rqlite: 'cyan',
  dm: 'red',
  mariadb: 'brown',
  tidb: 'red',
  oceanbase: 'blue',
  doris: 'cyan',
  starrocks: 'blue',
  gbase: 'blue',
  gbase8a: 'blue',
  gbase8c: 'blue',
  gbase8s: 'blue',
  greenplum: 'green',
  kingbase: 'red',
  opengauss: 'orange',
  cockroachdb: 'purple',
  yugabytedb: 'orange',
  greatsql: 'green',
  goldendb: 'yellow',
  highgo: 'blue',
  vastbase: 'blue',
  cloudberry: 'orange',
  clickhouse: 'yellow',
  redshift: 'blue',
  hive: 'yellow',
  impala: 'cyan',
  derby: 'blue',
  firebird: 'red',
  h2: 'blue',
  hsqldb: 'cyan',
  db2: 'blue',
  informix: 'blue',
  presto: 'pink',
  questdb: 'orange',
  sap: 'blue',
  singlestore: 'purple',
  snowflake: 'cyan',
  spark: 'orange',
  teradata: 'orange',
  timescaledb: 'orange',
  trino: 'purple',
  vertica: 'purple',
  yashandb: 'blue',
}

export const CONTAINER_BRAND_COLORS: Record<string, IconColorKey> = {
  docker: 'blue',
  podman: 'purple',
  nerdctl: 'gray',
}

// Standalone non-SQL connection types that carry a brand mark.
export const TYPE_BRAND_COLORS: Record<string, IconColorKey> = {
  redis: 'red',
  valkey: 'blue',
  mongodb: 'green',
  elasticsearch: 'yellow',
  opensearch: 'blue',
  k8s: 'blue',
}

export const SHELL_BRAND_COLORS: Record<string, IconColorKey> = {
  powershell: 'blue',
  gitbash: 'orange',
  bash: 'green',
  zsh: 'blue',
  fish: 'cyan',
}

// Official-color supplements for custom brand icons that aren't repesented by
// a connection type / OS id / dbType / shell id (so the maps above don't cover
// them). Keyed by the `brand:` suffix (the customIcon key minus the `brand:`
// prefix). Custom brand icons with a match here — or in OS_BRAND_COLORS /
// DB_BRAND_COLORS / TYPE_BRAND_COLORS / CONTAINER_BRAND_COLORS /
// SHELL_BRAND_COLORS — resolve to the brand's official color the moment the
// connection's icon color is set to "auto", matching auto-detection behavior.
export const CUSTOM_BRAND_COLORS: Record<string, IconColorKey> = {
  qianxin: 'yellow', // Qianxin brand yellow
  sangfor: 'blue',   // Sangfor
  anthropic: 'orange',
  openai: 'green',
  deepseek: 'blue',
  googlegemini: 'blue',
  alibabacloud: 'orange',
  baidu: 'blue',
  bytedance: 'cyan',
  tencent: 'blue',
  volcengine: 'cyan',
  xiaomimimo: 'orange',
  zhipu: 'blue',
  longcat: 'red',
}

// Official palette color for a custom brand icon key ('brand:xxx'), resolved
// from any map that knows the brand; undefined when the brand has no official
// tint so callers fall back to the category color.
export function brandIconColorKey(customIcon: string | undefined | null): IconColorKey | undefined {
  const brand = customIcon?.startsWith('brand:') ? customIcon.slice('brand:'.length) : undefined
  if (!brand) return undefined
  return CUSTOM_BRAND_COLORS[brand]
    ?? OS_BRAND_COLORS[brand]
    ?? DB_BRAND_COLORS[brand]
    ?? TYPE_BRAND_COLORS[brand]
    ?? CONTAINER_BRAND_COLORS[brand]
    ?? SHELL_BRAND_COLORS[brand]
}

export interface ConnectionAppearanceConfig {
  type?: string
  dbType?: string
  containerRuntime?: string
  detectedOS?: string
  shellPath?: string
  customIcon?: string
  customIconColor?: string
}

// Custom or auto-detected brand color for a connection, resolved to a concrete
// CSS color. Undefined when neither applies so callers can fall back to the
// type/category color. Custom color wins over detection.
export function connectionBrandColor(
  config: ConnectionAppearanceConfig | null | undefined,
  liveDistro?: string,
): string | undefined {
  if (!config) return undefined
  const custom = iconColorValue(config.customIconColor)
  if (custom) return custom
  // A hand-picked brand icon uses the brand's official color when the icon
  // color is "auto", matching auto-detection behavior (e.g. brand:huawei → red).
  const customIconKey = brandIconColorKey(config.customIcon)
  if (customIconKey) return iconColorValue(customIconKey)
  const type = config.type ?? ''
  if (type === 'ssh') {
    const os = liveDistro || config.detectedOS
    return iconColorValue(os ? OS_BRAND_COLORS[os] : undefined)
  }
  if (type === 'local' || type === 'wsl') {
    const mark = localShellMarkId(config.shellPath, undefined, type)
    const key = mark ? OS_BRAND_COLORS[mark] ?? SHELL_BRAND_COLORS[mark] : undefined
    return iconColorValue(key)
  }
  if (type === 'database') {
    let key = config.dbType ? DB_BRAND_COLORS[config.dbType] : undefined
    if (!key && config.dbType?.startsWith('jdbc_')) {
      const iconKey = jdbcPluginIconKey(config.dbType)
      key = iconKey ? DB_BRAND_COLORS[iconKey] : undefined
    }
    return iconColorValue(key)
  }
  if (type === 'container') {
    const key = config.containerRuntime ? CONTAINER_BRAND_COLORS[config.containerRuntime] : undefined
    return iconColorValue(key)
  }
  return iconColorValue(TYPE_BRAND_COLORS[type])
}

// Icon color for a connection: custom/brand color when available, else the
// category color (a --cat-* CSS variable that follows the active theme).
export function connectionDisplayColor(
  config: ConnectionAppearanceConfig | null | undefined,
  liveDistro?: string,
): string | undefined {
  return connectionBrandColor(config, liveDistro) ?? connectionTypeColor(config)
}

// Dedicated per-shell marks for local terminals (monochrome, currentColor).
// Shells without a mark here fall back through the OS marks below and
// ultimately keep the registry's Lucide icon.
export const SHELL_BRAND_ICONS: Record<string, Component> = {
  powershell: BrandPowershell,
  gitbash: BrandGitbash,
  bash: BrandBash,
  zsh: BrandZsh,
  fish: BrandFish,
}

// Resolves the mark id for a local-shell config. Unlike SSH there is nothing
// to detect: the shell chosen at launch already determines the icon (the
// shellPath encoding itself is documented on ConnectionConfig). Shells with
// a dedicated mark in SHELL_BRAND_ICONS resolve to it, WSL resolves to its
// distro's OS mark; anything unrecognized returns null so the caller keeps
// the registry's Lucide icon.
export function localShellMarkId(
  shellPath: string | undefined,
  hostPlatform?: UiPlatform,
  sessionType?: string
): string | null {
  const path = (shellPath ?? '').toLowerCase()
  if (path.startsWith('wsl://')) {
    const distro = path.slice(6)
    if (!distro) return 'linux'
    if (OS_BRAND_ICONS[distro]) return distro
    // versioned distro names (ubuntu-22.04) — try the bare id
    const base = distro.split(/[-_.]/)[0]
    return OS_BRAND_ICONS[base] ? base : 'linux'
  }
  if (sessionType === 'wsl') return 'linux'
  const platform = hostPlatform ?? detectPlatformSync()
  if (platform === 'darwin' || platform === 'linux') {
    if (path.includes('zsh')) return 'zsh'
    if (path.includes('pwsh') || path.includes('powershell')) return 'powershell'
    if (path.includes('fish')) return 'fish'
    if (path.includes('bash')) return 'bash'
    return null
  }
  if (platform !== 'windows') return null // android/ios keep the registry icon
  const inner = path.startsWith('admin://') ? path.slice(8) : path
  if (inner.includes('pwsh') || inner.includes('powershell')) return 'powershell'
  if (inner.includes('zsh')) return 'zsh'
  if (inner.includes('fish')) return 'fish'
  if (inner.includes('bash')) {
    // Git for Windows ships bash under a `git` path segment; the chocolatey
    // shim carries no `git` segment but its bash comes from the git package.
    if (/[\\/]git[\\/]/.test(inner) || inner.includes('chocolatey')) return 'gitbash'
    return 'bash'
  }
  return null
}

// Display icon for a connection. Brand glyphs live directly on the registry
// entries' `icon` field (as Lucide-contract components: `size` prop,
// currentColor fill, 1em default), so every type resolves statically. Two
// families need runtime resolution: SSH carries the remote OS detected per
// session (the live session's remoteDistro when passed, else the persisted
// `detectedOS`); local/WSL shells resolve from the launched shell itself
// (shell mark, WSL distro mark). Unrecognized shells keep the registry icon.
export function connectionDisplayIcon(
  config: ConnectionAppearanceConfig | null | undefined,
  liveDistro?: string
): Component | undefined {
  if (!config) return undefined
  const custom = customIconComponent(config.customIcon)
  if (custom) return custom
  if (config.type === 'ssh') {
    const os = liveDistro || config.detectedOS
    const mark = os ? OS_BRAND_ICONS[os] : undefined
    if (mark) return mark
  }
  if (config.type === 'local' || config.type === 'wsl') {
    const id = localShellMarkId(config.shellPath, undefined, config.type)
    const mark = id ? SHELL_BRAND_ICONS[id] ?? OS_BRAND_ICONS[id] : undefined
    if (mark) return mark
  }
  return connectionTypeIcon(config)
}
