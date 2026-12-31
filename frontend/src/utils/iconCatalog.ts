// Catalog of icons selectable as a connection/group custom icon.
// Two families: a curated Lucide set (every connection/group type icon from
// the registry plus common terminal/database/server/network/cloud glyphs) and
// all integrated brand marks. Keys are stable persisted identifiers — never
// rename one without keeping an alias.
import type { Component } from 'vue'
import {
  SquareTerminal, Terminal, Laptop, LaptopMinimal, Monitor, MonitorSmartphone, MonitorCloud, MonitorCog, AppWindow, Command, Code, Braces, SquareCode, FileCode, FileTerminal, Binary, Globe, Earth, Network, Wifi, Router, Cable, ArrowLeftRight, RadioTower, Satellite, Radar, Webhook, Plug, PlugZap, Power, Folder, FolderOpen, Folders, FolderUp, FolderTree, FolderKanban, FolderCog, FolderSearch, FolderLock, FolderKey, File, Files, FileBox, FileUp, HardDrive, HardDriveDownload, HardDriveUpload, Archive, Download, Upload, Share2, Link, Database, DatabaseZap, DatabaseBackup, Table, Table2, Layers, Server, ServerCog, ServerOff, Container, Box, Boxes, Package, Rocket, Cloud, CloudCog, CloudUpload, CloudDownload, CloudOff, CloudLightning, Cpu, Microchip, MemoryStick, CircuitBoard, Gauge, Activity, Zap, Shield, ShieldCheck, KeyRound, Lock, GitBranch, GitFork, Workflow, Bug, Wrench, Settings, RefreshCw, Filter, Search, LayoutDashboard, SquarePlus,
} from '@lucide/vue'
import BrandAlibabacloud from '../components/icons/brand/BrandAlibabacloud.vue'
import BrandAlmalinux from '../components/icons/brand/BrandAlmalinux.vue'
import BrandAlpinelinux from '../components/icons/brand/BrandAlpinelinux.vue'
import BrandRedshift from '../components/icons/brand/BrandRedshift.vue'
import BrandAnolis from '../components/icons/brand/BrandAnolis.vue'
import BrandAnthropic from '../components/icons/brand/BrandAnthropic.vue'
import BrandDerby from '../components/icons/brand/BrandDerby.vue'
import BrandApachedoris from '../components/icons/brand/BrandApachedoris.vue'
import BrandApachehive from '../components/icons/brand/BrandApachehive.vue'
import BrandApacheimpala from '../components/icons/brand/BrandApacheimpala.vue'
import BrandApachespark from '../components/icons/brand/BrandApachespark.vue'
import BrandApple from '../components/icons/brand/BrandApple.vue'
import BrandArchlinux from '../components/icons/brand/BrandArchlinux.vue'
import BrandBaidu from '../components/icons/brand/BrandBaidu.vue'
import BrandBash from '../components/icons/brand/BrandBash.vue'
import BrandBytedance from '../components/icons/brand/BrandBytedance.vue'
import BrandCentos from '../components/icons/brand/BrandCentos.vue'
import BrandCisco from '../components/icons/brand/BrandCisco.vue'
import BrandClearlinux from '../components/icons/brand/BrandClearlinux.vue'
import BrandClickhouse from '../components/icons/brand/BrandClickhouse.vue'
import BrandCloudberry from '../components/icons/brand/BrandCloudberry.vue'
import BrandCockroachdb from '../components/icons/brand/BrandCockroachdb.vue'
import BrandContainerd from '../components/icons/brand/BrandContainerd.vue'
import BrandCtyunos from '../components/icons/brand/BrandCtyunos.vue'
import BrandDebian from '../components/icons/brand/BrandDebian.vue'
import BrandDeepin from '../components/icons/brand/BrandDeepin.vue'
import BrandDeepseek from '../components/icons/brand/BrandDeepseek.vue'
import BrandDameng from '../components/icons/brand/BrandDameng.vue'
import BrandDocker from '../components/icons/brand/BrandDocker.vue'
import BrandDragonflybsd from '../components/icons/brand/BrandDragonflybsd.vue'
import BrandElasticsearch from '../components/icons/brand/BrandElasticsearch.vue'
import BrandElementary from '../components/icons/brand/BrandElementary.vue'
import BrandFedora from '../components/icons/brand/BrandFedora.vue'
import BrandFirebird from '../components/icons/brand/BrandFirebird.vue'
import BrandFish from '../components/icons/brand/BrandFish.vue'
import BrandFortinet from '../components/icons/brand/BrandFortinet.vue'
import BrandFreebsd from '../components/icons/brand/BrandFreebsd.vue'
import BrandGbase from '../components/icons/brand/BrandGbase.vue'
import BrandGentoo from '../components/icons/brand/BrandGentoo.vue'
import BrandGitbash from '../components/icons/brand/BrandGitbash.vue'
import BrandGithubcopilot from '../components/icons/brand/BrandGithubcopilot.vue'
import BrandGoldendb from '../components/icons/brand/BrandGoldendb.vue'
import BrandGooglegemini from '../components/icons/brand/BrandGooglegemini.vue'
import BrandGreatsql from '../components/icons/brand/BrandGreatsql.vue'
import BrandGreenplum from '../components/icons/brand/BrandGreenplum.vue'
import BrandH2 from '../components/icons/brand/BrandH2.vue'
import BrandH3c from '../components/icons/brand/BrandH3c.vue'
import BrandHighgo from '../components/icons/brand/BrandHighgo.vue'
import BrandHillstone from '../components/icons/brand/BrandHillstone.vue'
import BrandHpe from '../components/icons/brand/BrandHpe.vue'
import BrandHsqldb from '../components/icons/brand/BrandHsqldb.vue'
import BrandHuawei from '../components/icons/brand/BrandHuawei.vue'
import BrandDb2 from '../components/icons/brand/BrandDb2.vue'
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
import BrandLongcat from '../components/icons/brand/BrandLongcat.vue'
import BrandManjaro from '../components/icons/brand/BrandManjaro.vue'
import BrandMariadb from '../components/icons/brand/BrandMariadb.vue'
import BrandMikrotik from '../components/icons/brand/BrandMikrotik.vue'
import BrandMinimax from '../components/icons/brand/BrandMinimax.vue'
import BrandMistral from '../components/icons/brand/BrandMistral.vue'
import BrandMongodb from '../components/icons/brand/BrandMongodb.vue'
import BrandMoonshot from '../components/icons/brand/BrandMoonshot.vue'
import BrandMysql from '../components/icons/brand/BrandMysql.vue'
import BrandNeokylin from '../components/icons/brand/BrandNeokylin.vue'
import BrandNetbsd from '../components/icons/brand/BrandNetbsd.vue'
import BrandNewstart from '../components/icons/brand/BrandNewstart.vue'
import BrandNfsdesktop from '../components/icons/brand/BrandNfsdesktop.vue'
import BrandNixos from '../components/icons/brand/BrandNixos.vue'
import BrandOceanbase from '../components/icons/brand/BrandOceanbase.vue'
import BrandOpenai from '../components/icons/brand/BrandOpenai.vue'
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
import BrandPostgresql from '../components/icons/brand/BrandPostgresql.vue'
import BrandPowershell from '../components/icons/brand/BrandPowershell.vue'
import BrandPresto from '../components/icons/brand/BrandPresto.vue'
import BrandQianxin from '../components/icons/brand/BrandQianxin.vue'
import BrandQuestdb from '../components/icons/brand/BrandQuestdb.vue'
import BrandRedflag from '../components/icons/brand/BrandRedflag.vue'
import BrandRedhat from '../components/icons/brand/BrandRedhat.vue'
import BrandRedis from '../components/icons/brand/BrandRedis.vue'
import BrandRockylinux from '../components/icons/brand/BrandRockylinux.vue'
import BrandRqlite from '../components/icons/brand/BrandRqlite.vue'
import BrandRuijie from '../components/icons/brand/BrandRuijie.vue'
import BrandSangfor from '../components/icons/brand/BrandSangfor.vue'
import BrandSap from '../components/icons/brand/BrandSap.vue'
import BrandSinglestore from '../components/icons/brand/BrandSinglestore.vue'
import BrandSlackware from '../components/icons/brand/BrandSlackware.vue'
import BrandSnowflake from '../components/icons/brand/BrandSnowflake.vue'
import BrandSolaris from '../components/icons/brand/BrandSolaris.vue'
import BrandSqlserver from '../components/icons/brand/BrandSqlserver.vue'
import BrandSqlite from '../components/icons/brand/BrandSqlite.vue'
import BrandStarrocks from '../components/icons/brand/BrandStarrocks.vue'
import BrandTencent from '../components/icons/brand/BrandTencent.vue'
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
import BrandVolcengine from '../components/icons/brand/BrandVolcengine.vue'
import BrandWindows11 from '../components/icons/brand/BrandWindows11.vue'
import BrandXai from '../components/icons/brand/BrandXai.vue'
import BrandXiaomimimo from '../components/icons/brand/BrandXiaomimimo.vue'
import BrandYashandb from '../components/icons/brand/BrandYashandb.vue'
import BrandYugabytedb from '../components/icons/brand/BrandYugabytedb.vue'
import BrandZhipu from '../components/icons/brand/BrandZhipu.vue'
import BrandZsh from '../components/icons/brand/BrandZsh.vue'
import BrandZyxel from '../components/icons/brand/BrandZyxel.vue'

export type IconCatalogGroup = 'lucide' | 'brand'

export interface IconCatalogEntry {
  key: string
  label: string
  icon: Component
  group: IconCatalogGroup
}

export const LUCIDE_ICON_CATALOG: IconCatalogEntry[] = [
  { key: 'lucide:square-terminal', label: "Terminal", icon: SquareTerminal, group: 'lucide' },
  { key: 'lucide:terminal', label: "Terminal (alt)", icon: Terminal, group: 'lucide' },
  { key: 'lucide:laptop', label: "Laptop", icon: Laptop, group: 'lucide' },
  { key: 'lucide:laptop-minimal', label: "Laptop Minimal", icon: LaptopMinimal, group: 'lucide' },
  { key: 'lucide:monitor', label: "Monitor", icon: Monitor, group: 'lucide' },
  { key: 'lucide:monitor-smartphone', label: "Monitor Smartphone", icon: MonitorSmartphone, group: 'lucide' },
  { key: 'lucide:monitor-cloud', label: "Monitor Cloud", icon: MonitorCloud, group: 'lucide' },
  { key: 'lucide:monitor-cog', label: "Monitor Cog", icon: MonitorCog, group: 'lucide' },
  { key: 'lucide:app-window', label: "App Window", icon: AppWindow, group: 'lucide' },
  { key: 'lucide:command', label: "Command", icon: Command, group: 'lucide' },
  { key: 'lucide:code', label: "Code", icon: Code, group: 'lucide' },
  { key: 'lucide:braces', label: "Braces", icon: Braces, group: 'lucide' },
  { key: 'lucide:square-code', label: "Square Code", icon: SquareCode, group: 'lucide' },
  { key: 'lucide:file-code', label: "File Code", icon: FileCode, group: 'lucide' },
  { key: 'lucide:file-terminal', label: "File Terminal", icon: FileTerminal, group: 'lucide' },
  { key: 'lucide:binary', label: "Binary", icon: Binary, group: 'lucide' },
  { key: 'lucide:globe', label: "Globe", icon: Globe, group: 'lucide' },
  { key: 'lucide:earth', label: "Earth", icon: Earth, group: 'lucide' },
  { key: 'lucide:network', label: "Network", icon: Network, group: 'lucide' },
  { key: 'lucide:wifi', label: "Wi-Fi", icon: Wifi, group: 'lucide' },
  { key: 'lucide:router', label: "Router", icon: Router, group: 'lucide' },
  { key: 'lucide:cable', label: "Cable", icon: Cable, group: 'lucide' },
  { key: 'lucide:arrow-left-right', label: "Arrow Left Right", icon: ArrowLeftRight, group: 'lucide' },
  { key: 'lucide:radio-tower', label: "Radio Tower", icon: RadioTower, group: 'lucide' },
  { key: 'lucide:satellite', label: "Satellite", icon: Satellite, group: 'lucide' },
  { key: 'lucide:radar', label: "Radar", icon: Radar, group: 'lucide' },
  { key: 'lucide:webhook', label: "Webhook", icon: Webhook, group: 'lucide' },
  { key: 'lucide:plug', label: "Plug", icon: Plug, group: 'lucide' },
  { key: 'lucide:plug-zap', label: "Plug Zap", icon: PlugZap, group: 'lucide' },
  { key: 'lucide:power', label: "Power", icon: Power, group: 'lucide' },
  { key: 'lucide:folder', label: "Folder", icon: Folder, group: 'lucide' },
  { key: 'lucide:folder-open', label: "Folder Open", icon: FolderOpen, group: 'lucide' },
  { key: 'lucide:folders', label: "Folders", icon: Folders, group: 'lucide' },
  { key: 'lucide:folder-up', label: "Folder Up", icon: FolderUp, group: 'lucide' },
  { key: 'lucide:folder-tree', label: "Folder Tree", icon: FolderTree, group: 'lucide' },
  { key: 'lucide:folder-kanban', label: "Folder Kanban", icon: FolderKanban, group: 'lucide' },
  { key: 'lucide:folder-cog', label: "Folder Cog", icon: FolderCog, group: 'lucide' },
  { key: 'lucide:folder-search', label: "Folder Search", icon: FolderSearch, group: 'lucide' },
  { key: 'lucide:folder-lock', label: "Folder Lock", icon: FolderLock, group: 'lucide' },
  { key: 'lucide:folder-key', label: "Folder Key", icon: FolderKey, group: 'lucide' },
  { key: 'lucide:file', label: "File", icon: File, group: 'lucide' },
  { key: 'lucide:files', label: "Files", icon: Files, group: 'lucide' },
  { key: 'lucide:file-box', label: "File Box", icon: FileBox, group: 'lucide' },
  { key: 'lucide:file-up', label: "File Up", icon: FileUp, group: 'lucide' },
  { key: 'lucide:hard-drive', label: "Hard Drive", icon: HardDrive, group: 'lucide' },
  { key: 'lucide:hard-drive-download', label: "Hard Drive Download", icon: HardDriveDownload, group: 'lucide' },
  { key: 'lucide:hard-drive-upload', label: "Hard Drive Upload", icon: HardDriveUpload, group: 'lucide' },
  { key: 'lucide:archive', label: "Archive", icon: Archive, group: 'lucide' },
  { key: 'lucide:download', label: "Download", icon: Download, group: 'lucide' },
  { key: 'lucide:upload', label: "Upload", icon: Upload, group: 'lucide' },
  { key: 'lucide:share-2', label: "Share", icon: Share2, group: 'lucide' },
  { key: 'lucide:link', label: "Link", icon: Link, group: 'lucide' },
  { key: 'lucide:database', label: "Database", icon: Database, group: 'lucide' },
  { key: 'lucide:database-zap', label: "Database Zap", icon: DatabaseZap, group: 'lucide' },
  { key: 'lucide:database-backup', label: "Database Backup", icon: DatabaseBackup, group: 'lucide' },
  { key: 'lucide:table', label: "Table", icon: Table, group: 'lucide' },
  { key: 'lucide:table-2', label: "Table (alt)", icon: Table2, group: 'lucide' },
  { key: 'lucide:layers', label: "Layers", icon: Layers, group: 'lucide' },
  { key: 'lucide:server', label: "Server", icon: Server, group: 'lucide' },
  { key: 'lucide:server-cog', label: "Server Cog", icon: ServerCog, group: 'lucide' },
  { key: 'lucide:server-off', label: "Server Off", icon: ServerOff, group: 'lucide' },
  { key: 'lucide:container', label: "Container", icon: Container, group: 'lucide' },
  { key: 'lucide:box', label: "Box", icon: Box, group: 'lucide' },
  { key: 'lucide:boxes', label: "Boxes", icon: Boxes, group: 'lucide' },
  { key: 'lucide:package', label: "Package", icon: Package, group: 'lucide' },
  { key: 'lucide:rocket', label: "Rocket", icon: Rocket, group: 'lucide' },
  { key: 'lucide:cloud', label: "Cloud", icon: Cloud, group: 'lucide' },
  { key: 'lucide:cloud-cog', label: "Cloud Cog", icon: CloudCog, group: 'lucide' },
  { key: 'lucide:cloud-upload', label: "Cloud Upload", icon: CloudUpload, group: 'lucide' },
  { key: 'lucide:cloud-download', label: "Cloud Download", icon: CloudDownload, group: 'lucide' },
  { key: 'lucide:cloud-off', label: "Cloud Off", icon: CloudOff, group: 'lucide' },
  { key: 'lucide:cloud-lightning', label: "Cloud Lightning", icon: CloudLightning, group: 'lucide' },
  { key: 'lucide:cpu', label: "CPU", icon: Cpu, group: 'lucide' },
  { key: 'lucide:microchip', label: "Microchip", icon: Microchip, group: 'lucide' },
  { key: 'lucide:memory-stick', label: "Memory", icon: MemoryStick, group: 'lucide' },
  { key: 'lucide:circuit-board', label: "Circuit Board", icon: CircuitBoard, group: 'lucide' },
  { key: 'lucide:gauge', label: "Gauge", icon: Gauge, group: 'lucide' },
  { key: 'lucide:activity', label: "Activity", icon: Activity, group: 'lucide' },
  { key: 'lucide:zap', label: "Zap", icon: Zap, group: 'lucide' },
  { key: 'lucide:shield', label: "Shield", icon: Shield, group: 'lucide' },
  { key: 'lucide:shield-check', label: "Shield Check", icon: ShieldCheck, group: 'lucide' },
  { key: 'lucide:key-round', label: "Key", icon: KeyRound, group: 'lucide' },
  { key: 'lucide:lock', label: "Lock", icon: Lock, group: 'lucide' },
  { key: 'lucide:git-branch', label: "Git Branch", icon: GitBranch, group: 'lucide' },
  { key: 'lucide:git-fork', label: "Git Fork", icon: GitFork, group: 'lucide' },
  { key: 'lucide:workflow', label: "Workflow", icon: Workflow, group: 'lucide' },
  { key: 'lucide:bug', label: "Bug", icon: Bug, group: 'lucide' },
  { key: 'lucide:wrench', label: "Wrench", icon: Wrench, group: 'lucide' },
  { key: 'lucide:settings', label: "Settings", icon: Settings, group: 'lucide' },
  { key: 'lucide:refresh-cw', label: "Refresh", icon: RefreshCw, group: 'lucide' },
  { key: 'lucide:filter', label: "Filter", icon: Filter, group: 'lucide' },
  { key: 'lucide:search', label: "Search", icon: Search, group: 'lucide' },
  { key: 'lucide:layout-dashboard', label: "Dashboard", icon: LayoutDashboard, group: 'lucide' },
  { key: 'lucide:square-plus', label: "Square Plus", icon: SquarePlus, group: 'lucide' },
]

export const BRAND_ICON_CATALOG: IconCatalogEntry[] = [
  { key: 'brand:alibabacloud', label: "Alibaba Cloud", icon: BrandAlibabacloud, group: 'brand' },
  { key: 'brand:almalinux', label: "AlmaLinux", icon: BrandAlmalinux, group: 'brand' },
  { key: 'brand:alpinelinux', label: "Alpine Linux", icon: BrandAlpinelinux, group: 'brand' },
  { key: 'brand:redshift', label: "Amazon Redshift", icon: BrandRedshift, group: 'brand' },
  { key: 'brand:anolis', label: "Anolis OS", icon: BrandAnolis, group: 'brand' },
  { key: 'brand:anthropic', label: "Anthropic", icon: BrandAnthropic, group: 'brand' },
  { key: 'brand:derby', label: "Apache Derby", icon: BrandDerby, group: 'brand' },
  { key: 'brand:apachedoris', label: "Apache Doris", icon: BrandApachedoris, group: 'brand' },
  { key: 'brand:apachehive', label: "Apache Hive", icon: BrandApachehive, group: 'brand' },
  { key: 'brand:apacheimpala', label: "Apache Impala", icon: BrandApacheimpala, group: 'brand' },
  { key: 'brand:apachespark', label: "Apache Spark", icon: BrandApachespark, group: 'brand' },
  { key: 'brand:apple', label: "Apple", icon: BrandApple, group: 'brand' },
  { key: 'brand:archlinux', label: "Arch Linux", icon: BrandArchlinux, group: 'brand' },
  { key: 'brand:baidu', label: "Baidu", icon: BrandBaidu, group: 'brand' },
  { key: 'brand:bash', label: "Bash", icon: BrandBash, group: 'brand' },
  { key: 'brand:bytedance', label: "ByteDance", icon: BrandBytedance, group: 'brand' },
  { key: 'brand:centos', label: "CentOS", icon: BrandCentos, group: 'brand' },
  { key: 'brand:cisco', label: "Cisco", icon: BrandCisco, group: 'brand' },
  { key: 'brand:clearlinux', label: "Clear Linux", icon: BrandClearlinux, group: 'brand' },
  { key: 'brand:clickhouse', label: "ClickHouse", icon: BrandClickhouse, group: 'brand' },
  { key: 'brand:cloudberry', label: "Cloudberry", icon: BrandCloudberry, group: 'brand' },
  { key: 'brand:cockroachdb', label: "CockroachDB", icon: BrandCockroachdb, group: 'brand' },
  { key: 'brand:containerd', label: "containerd", icon: BrandContainerd, group: 'brand' },
  { key: 'brand:ctyunos', label: "CTyunOS", icon: BrandCtyunos, group: 'brand' },
  { key: 'brand:debian', label: "Debian", icon: BrandDebian, group: 'brand' },
  { key: 'brand:deepin', label: "Deepin", icon: BrandDeepin, group: 'brand' },
  { key: 'brand:deepseek', label: "DeepSeek", icon: BrandDeepseek, group: 'brand' },
  { key: 'brand:dameng', label: "DM (Dameng)", icon: BrandDameng, group: 'brand' },
  { key: 'brand:docker', label: "Docker", icon: BrandDocker, group: 'brand' },
  { key: 'brand:dragonflybsd', label: "DragonFly BSD", icon: BrandDragonflybsd, group: 'brand' },
  { key: 'brand:elasticsearch', label: "Elasticsearch", icon: BrandElasticsearch, group: 'brand' },
  { key: 'brand:elementary', label: "elementary OS", icon: BrandElementary, group: 'brand' },
  { key: 'brand:fedora', label: "Fedora", icon: BrandFedora, group: 'brand' },
  { key: 'brand:firebird', label: "Firebird", icon: BrandFirebird, group: 'brand' },
  { key: 'brand:fish', label: "Fish", icon: BrandFish, group: 'brand' },
  { key: 'brand:fortinet', label: "Fortinet", icon: BrandFortinet, group: 'brand' },
  { key: 'brand:freebsd', label: "FreeBSD", icon: BrandFreebsd, group: 'brand' },
  { key: 'brand:gbase', label: "GBase", icon: BrandGbase, group: 'brand' },
  { key: 'brand:gentoo', label: "Gentoo", icon: BrandGentoo, group: 'brand' },
  { key: 'brand:gitbash', label: "Git Bash", icon: BrandGitbash, group: 'brand' },
  { key: 'brand:githubcopilot', label: "GitHub Copilot", icon: BrandGithubcopilot, group: 'brand' },
  { key: 'brand:goldendb', label: "GoldenDB", icon: BrandGoldendb, group: 'brand' },
  { key: 'brand:googlegemini', label: "Google Gemini", icon: BrandGooglegemini, group: 'brand' },
  { key: 'brand:greatsql', label: "GreatSQL", icon: BrandGreatsql, group: 'brand' },
  { key: 'brand:greenplum', label: "Greenplum", icon: BrandGreenplum, group: 'brand' },
  { key: 'brand:h2', label: "H2", icon: BrandH2, group: 'brand' },
  { key: 'brand:h3c', label: "H3C", icon: BrandH3c, group: 'brand' },
  { key: 'brand:highgo', label: "HighGo", icon: BrandHighgo, group: 'brand' },
  { key: 'brand:hillstone', label: "Hillstone", icon: BrandHillstone, group: 'brand' },
  { key: 'brand:hpe', label: "HPE", icon: BrandHpe, group: 'brand' },
  { key: 'brand:hsqldb', label: "HSQLDB", icon: BrandHsqldb, group: 'brand' },
  { key: 'brand:huawei', label: "Huawei", icon: BrandHuawei, group: 'brand' },
  { key: 'brand:db2', label: "IBM Db2", icon: BrandDb2, group: 'brand' },
  { key: 'brand:informix', label: "Informix", icon: BrandInformix, group: 'brand' },
  { key: 'brand:inspur', label: "Inspur", icon: BrandInspur, group: 'brand' },
  { key: 'brand:juniper', label: "Juniper", icon: BrandJuniper, group: 'brand' },
  { key: 'brand:kalilinux', label: "Kali Linux", icon: BrandKalilinux, group: 'brand' },
  { key: 'brand:kingbase', label: "KingbaseES", icon: BrandKingbase, group: 'brand' },
  { key: 'brand:kubernetes', label: "Kubernetes", icon: BrandKubernetes, group: 'brand' },
  { key: 'brand:kylinos', label: "KylinOS", icon: BrandKylinos, group: 'brand' },
  { key: 'brand:kylinsec', label: "KylinSec", icon: BrandKylinsec, group: 'brand' },
  { key: 'brand:linux', label: "Linux", icon: BrandLinux, group: 'brand' },
  { key: 'brand:linuxmint', label: "Linux Mint", icon: BrandLinuxmint, group: 'brand' },
  { key: 'brand:linxos', label: "LinxOS", icon: BrandLinxos, group: 'brand' },
  { key: 'brand:longcat', label: "LongCat", icon: BrandLongcat, group: 'brand' },
  { key: 'brand:manjaro', label: "Manjaro", icon: BrandManjaro, group: 'brand' },
  { key: 'brand:mariadb', label: "MariaDB", icon: BrandMariadb, group: 'brand' },
  { key: 'brand:mikrotik', label: "MikroTik", icon: BrandMikrotik, group: 'brand' },
  { key: 'brand:minimax', label: "MiniMax", icon: BrandMinimax, group: 'brand' },
  { key: 'brand:mistral', label: "Mistral", icon: BrandMistral, group: 'brand' },
  { key: 'brand:mongodb', label: "MongoDB", icon: BrandMongodb, group: 'brand' },
  { key: 'brand:moonshot', label: "Moonshot", icon: BrandMoonshot, group: 'brand' },
  { key: 'brand:mysql', label: "MySQL", icon: BrandMysql, group: 'brand' },
  { key: 'brand:neokylin', label: "NeoKylin", icon: BrandNeokylin, group: 'brand' },
  { key: 'brand:netbsd', label: "NetBSD", icon: BrandNetbsd, group: 'brand' },
  { key: 'brand:newstart', label: "NewStart CGSL", icon: BrandNewstart, group: 'brand' },
  { key: 'brand:nfsdesktop', label: "NFS Desktop", icon: BrandNfsdesktop, group: 'brand' },
  { key: 'brand:nixos', label: "NixOS", icon: BrandNixos, group: 'brand' },
  { key: 'brand:oceanbase', label: "OceanBase", icon: BrandOceanbase, group: 'brand' },
  { key: 'brand:openai', label: "OpenAI", icon: BrandOpenai, group: 'brand' },
  { key: 'brand:openbsd', label: "OpenBSD", icon: BrandOpenbsd, group: 'brand' },
  { key: 'brand:opencloudos', label: "OpenCloudOS", icon: BrandOpencloudos, group: 'brand' },
  { key: 'brand:openeuler', label: "openEuler", icon: BrandOpeneuler, group: 'brand' },
  { key: 'brand:opengauss', label: "openGauss", icon: BrandOpengauss, group: 'brand' },
  { key: 'brand:opensearch', label: "OpenSearch", icon: BrandOpensearch, group: 'brand' },
  { key: 'brand:opensuse', label: "openSUSE", icon: BrandOpensuse, group: 'brand' },
  { key: 'brand:oracle', label: "Oracle", icon: BrandOracle, group: 'brand' },
  { key: 'brand:paloalto', label: "Palo Alto Networks", icon: BrandPaloalto, group: 'brand' },
  { key: 'brand:photon', label: "Photon OS", icon: BrandPhoton, group: 'brand' },
  { key: 'brand:podman', label: "Podman", icon: BrandPodman, group: 'brand' },
  { key: 'brand:popos', label: "Pop!_OS", icon: BrandPopos, group: 'brand' },
  { key: 'brand:postgresql', label: "PostgreSQL", icon: BrandPostgresql, group: 'brand' },
  { key: 'brand:powershell', label: "PowerShell", icon: BrandPowershell, group: 'brand' },
  { key: 'brand:presto', label: "PrestoDB", icon: BrandPresto, group: 'brand' },
  { key: 'brand:qianxin', label: "Qianxin", icon: BrandQianxin, group: 'brand' },
  { key: 'brand:questdb', label: "QuestDB", icon: BrandQuestdb, group: 'brand' },
  { key: 'brand:redflag', label: "Red Flag", icon: BrandRedflag, group: 'brand' },
  { key: 'brand:redhat', label: "Red Hat", icon: BrandRedhat, group: 'brand' },
  { key: 'brand:redis', label: "Redis", icon: BrandRedis, group: 'brand' },
  { key: 'brand:rockylinux', label: "Rocky Linux", icon: BrandRockylinux, group: 'brand' },
  { key: 'brand:rqlite', label: "rqlite", icon: BrandRqlite, group: 'brand' },
  { key: 'brand:ruijie', label: "Ruijie", icon: BrandRuijie, group: 'brand' },
  { key: 'brand:sangfor', label: "Sangfor", icon: BrandSangfor, group: 'brand' },
  { key: 'brand:sap', label: "SAP", icon: BrandSap, group: 'brand' },
  { key: 'brand:singlestore', label: "SingleStore", icon: BrandSinglestore, group: 'brand' },
  { key: 'brand:slackware', label: "Slackware", icon: BrandSlackware, group: 'brand' },
  { key: 'brand:snowflake', label: "Snowflake", icon: BrandSnowflake, group: 'brand' },
  { key: 'brand:solaris', label: "Solaris", icon: BrandSolaris, group: 'brand' },
  { key: 'brand:sqlserver', label: "SQL Server", icon: BrandSqlserver, group: 'brand' },
  { key: 'brand:sqlite', label: "SQLite", icon: BrandSqlite, group: 'brand' },
  { key: 'brand:starrocks', label: "StarRocks", icon: BrandStarrocks, group: 'brand' },
  { key: 'brand:tencent', label: "Tencent", icon: BrandTencent, group: 'brand' },
  { key: 'brand:tencentos', label: "TencentOS", icon: BrandTencentos, group: 'brand' },
  { key: 'brand:teradata', label: "Teradata", icon: BrandTeradata, group: 'brand' },
  { key: 'brand:tidb', label: "TiDB", icon: BrandTidb, group: 'brand' },
  { key: 'brand:timescaledb', label: "TimescaleDB", icon: BrandTimescaledb, group: 'brand' },
  { key: 'brand:trino', label: "Trino", icon: BrandTrino, group: 'brand' },
  { key: 'brand:ubuntu', label: "Ubuntu", icon: BrandUbuntu, group: 'brand' },
  { key: 'brand:uos', label: "UOS", icon: BrandUos, group: 'brand' },
  { key: 'brand:valkey', label: "Valkey", icon: BrandValkey, group: 'brand' },
  { key: 'brand:vastbase', label: "Vastbase", icon: BrandVastbase, group: 'brand' },
  { key: 'brand:vertica', label: "Vertica", icon: BrandVertica, group: 'brand' },
  { key: 'brand:voidlinux', label: "Void Linux", icon: BrandVoidlinux, group: 'brand' },
  { key: 'brand:volcengine', label: "Volcengine", icon: BrandVolcengine, group: 'brand' },
  { key: 'brand:windows11', label: "Windows 11", icon: BrandWindows11, group: 'brand' },
  { key: 'brand:xai', label: "xAI", icon: BrandXai, group: 'brand' },
  { key: 'brand:xiaomimimo', label: "Xiaomi MiMo", icon: BrandXiaomimimo, group: 'brand' },
  { key: 'brand:yashandb', label: "YashanDB", icon: BrandYashandb, group: 'brand' },
  { key: 'brand:yugabytedb', label: "YugabyteDB", icon: BrandYugabytedb, group: 'brand' },
  { key: 'brand:zhipu', label: "Zhipu", icon: BrandZhipu, group: 'brand' },
  { key: 'brand:zsh', label: "Zsh", icon: BrandZsh, group: 'brand' },
  { key: 'brand:zyxel', label: "Zyxel", icon: BrandZyxel, group: 'brand' },
]

export const ICON_CATALOG: IconCatalogEntry[] = [...LUCIDE_ICON_CATALOG, ...BRAND_ICON_CATALOG]

const CATALOG_BY_KEY = new Map<string, IconCatalogEntry>(ICON_CATALOG.map(entry => [entry.key, entry]))

// Resolve a persisted custom-icon key to its component; undefined for
// empty/unknown keys so callers fall back to the automatic icon.
export function customIconComponent(key: string | undefined | null): Component | undefined {
  return key ? CATALOG_BY_KEY.get(key)?.icon : undefined
}

export function customIconEntry(key: string | undefined | null): IconCatalogEntry | undefined {
  return key ? CATALOG_BY_KEY.get(key) : undefined
}
