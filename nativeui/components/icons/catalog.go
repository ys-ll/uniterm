//go:build fluidui && !server && !android

package icons

import (
	"fmt"
	"image/color"
	"path"
	"runtime"
	"strings"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
	"github.com/ys-ll/uniterm/backend/session"
	"github.com/ys-ll/uniterm/frontend"
	uitheme "github.com/ys-ll/uniterm/nativeui/theme"
)

var (
	brandSVGRawOnce sync.Once
	brandSVGRawMap  map[string]string // lowercase brand key (e.g. "centos", "kylinos", "mysql") -> raw <svg>...</svg>

	brandBitmapMu    sync.Mutex
	brandBitmapCache = map[string]*fluidui.Bitmap{}
)

func Sources() map[string]string {
	brandSVGRawOnce.Do(func() {
		brandSVGRawMap = make(map[string]string, 140)
		entries, err := frontend.Brands.ReadDir("src/components/icons/brand")
		if err != nil {
			return
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".vue") {
				continue
			}
			raw, err := frontend.Brands.ReadFile(path.Join("src/components/icons/brand", e.Name()))
			if err != nil {
				continue
			}
			s := string(raw)
			start := strings.Index(s, "<svg")
			end := strings.LastIndex(s, "</svg>")
			if start < 0 || end < start {
				continue
			}
			svg := s[start : end+len("</svg>")]
			// BrandCentos.vue -> "centos"
			name := strings.TrimSuffix(e.Name(), ".vue")
			name = strings.TrimPrefix(name, "Brand")
			key := strings.ToLower(name)
			brandSVGRawMap[key] = svg
		}
	})
	return brandSVGRawMap
}

// Brand returns a cached vector fluidui.Bitmap for the given brand key
// tinted to color. Returns nil if the brand SVG does not exist or fails to decode.
func Brand(brandKey string, col color.NRGBA) *fluidui.Bitmap {
	key := strings.ToLower(strings.TrimSpace(brandKey))
	if key == "" {
		return nil
	}
	hex := fmt.Sprintf("#%02x%02x%02x", col.R, col.G, col.B)
	cacheKey := key + "|" + hex

	brandBitmapMu.Lock()
	if bmp, ok := brandBitmapCache[cacheKey]; ok {
		brandBitmapMu.Unlock()
		return bmp
	}
	brandBitmapMu.Unlock()

	rawMap := Sources()
	svg, ok := rawMap[key]
	if !ok {
		return nil
	}
	// Replace currentColor and 1em dimensions so DecodeSVG produces a crisp vector bitmap.
	tinted := strings.ReplaceAll(svg, "currentColor", hex)
	tinted = strings.ReplaceAll(tinted, `width="1em"`, `width="64"`)
	tinted = strings.ReplaceAll(tinted, `height="1em"`, `height="64"`)

	bmp, err := fluidui.DecodeSVG([]byte(tinted))
	if err != nil || bmp == nil {
		return nil
	}

	brandBitmapMu.Lock()
	brandBitmapCache[cacheKey] = bmp
	brandBitmapMu.Unlock()
	return bmp
}

// ── 10-Color Palette (matches frontend/src/utils/iconPalette.ts) ────────────

var uiIconColorPalette = map[string]color.NRGBA{
	"red":    uitheme.NRGBA(0xef4444),
	"orange": uitheme.NRGBA(0xf97316),
	"yellow": uitheme.NRGBA(0xeab308),
	"green":  uitheme.NRGBA(0x22c55e),
	"cyan":   uitheme.NRGBA(0x06b6d4),
	"blue":   uitheme.NRGBA(0x3b82f6),
	"purple": uitheme.NRGBA(0xa855f7),
	"pink":   uitheme.NRGBA(0xec4899),
	"brown":  uitheme.NRGBA(0xa16207),
	"gray":   uitheme.NRGBA(0x9ca3af),
}

func uiIconColorByKey(key string) (color.NRGBA, bool) {
	c, ok := uiIconColorPalette[strings.ToLower(strings.TrimSpace(key))]
	return c, ok
}

// ── OS / DB / Container / Shell Brand Mappings (1:1 with connectionTypes.ts) ─

var osBrandIconKey = map[string]string{
	// OS-level
	"windows":      "windows11",
	"macos":        "apple",
	"linux":        "linux",
	"freebsd":      "freebsd",
	"openbsd":      "openbsd",
	"netbsd":       "netbsd",
	"dragonflybsd": "dragonflybsd",
	"solaris":      "solaris",
	// Linux distributions
	"ubuntu":      "ubuntu",
	"debian":      "debian",
	"centos":      "centos",
	"rocky":       "rockylinux",
	"fedora":      "fedora",
	"arch":        "archlinux",
	"alpine":      "alpinelinux",
	"opensuse":    "opensuse",
	"redhat":      "redhat",
	"almalinux":   "almalinux",
	"oracle":      "oracle",
	"kali":        "kalilinux",
	"deepin":      "deepin",
	"openeuler":   "openeuler",
	"euleros":     "openeuler",
	"hce":         "openeuler",
	"alinux":      "alibabacloud",
	"amazon":      "linux",
	"kylin":       "kylinos",
	"neokylin":    "neokylin",
	"kylinsec":    "kylinsec",
	"opencloudos": "opencloudos",
	"tencentos":   "tencentos",
	"ctyunos":     "ctyunos",
	"clearlinux":  "clearlinux",
	"anolis":      "anolis",
	"uos":         "uos",
	"nfsdesktop":  "nfsdesktop",
	"redflag":     "redflag",
	"newstart":    "newstart",
	"linxos":      "linxos",
	"linuxmint":   "linuxmint",
	"popos":       "popos",
	"elementary":  "elementary",
	"manjaro":     "manjaro",
	"gentoo":      "gentoo",
	"nixos":       "nixos",
	"voidlinux":   "voidlinux",
	"slackware":   "slackware",
	"photon":      "photon",
	// Network-device vendors
	"cisco":    "cisco",
	"juniper":  "juniper",
	"huawei":   "huawei",
	"h3c":      "h3c",
	"hpe":      "hpe",
	"mikrotik": "mikrotik",
	"fortinet": "fortinet",
	"paloalto": "paloalto",
	"zyxel":    "zyxel",
	"ruijie":   "ruijie",
}

var osBrandColorKey = map[string]string{
	"windows":      "blue",
	"macos":        "gray",
	"linux":        "yellow",
	"freebsd":      "red",
	"openbsd":      "yellow",
	"netbsd":       "orange",
	"dragonflybsd": "orange",
	"solaris":      "orange",
	"ubuntu":       "orange",
	"debian":       "red",
	"centos":       "blue",
	"rocky":        "green",
	"fedora":       "blue",
	"arch":         "blue",
	"alpine":       "blue",
	"opensuse":     "green",
	"redhat":       "red",
	"almalinux":    "orange",
	"oracle":       "red",
	"kali":         "blue",
	"deepin":       "blue",
	"openeuler":    "blue",
	"euleros":      "blue",
	"hce":          "blue",
	"alinux":       "orange",
	"amazon":       "orange",
	"kylin":        "blue",
	"neokylin":     "blue",
	"kylinsec":     "blue",
	"opencloudos":  "blue",
	"tencentos":    "blue",
	"ctyunos":      "blue",
	"clearlinux":   "cyan",
	"anolis":       "green",
	"uos":          "blue",
	"nfsdesktop":   "blue",
	"redflag":      "red",
	"newstart":     "red",
	"linxos":       "blue",
	"linuxmint":    "green",
	"popos":        "cyan",
	"elementary":   "blue",
	"manjaro":      "green",
	"gentoo":       "purple",
	"nixos":        "blue",
	"voidlinux":    "green",
	"slackware":    "blue",
	"photon":       "pink",
	"cisco":        "cyan",
	"juniper":      "green",
	"huawei":       "red",
	"h3c":          "red",
	"hpe":          "green",
	"mikrotik":     "gray",
	"fortinet":     "red",
	"paloalto":     "orange",
	"zyxel":        "blue",
	"ruijie":       "red",
}

var dbBrandIconKey = map[string]string{
	"mysql":       "mysql",
	"postgres":    "postgresql",
	"postgresql":  "postgresql",
	"oracle":      "oracle",
	"sqlserver":   "sqlserver",
	"sqlite":      "sqlite",
	"rqlite":      "rqlite",
	"dm":          "dameng",
	"mariadb":     "mariadb",
	"tidb":        "tidb",
	"oceanbase":   "oceanbase",
	"doris":       "apachedoris",
	"starrocks":   "starrocks",
	"gbase":       "gbase",
	"gbase8a":     "gbase",
	"gbase8c":     "gbase",
	"gbase8s":     "gbase",
	"greenplum":   "greenplum",
	"kingbase":    "kingbase",
	"opengauss":   "opengauss",
	"cockroachdb": "cockroachdb",
	"yugabytedb":  "yugabytedb",
	"greatsql":    "greatsql",
	"goldendb":    "goldendb",
	"highgo":      "highgo",
	"vastbase":    "vastbase",
	"cloudberry":  "cloudberry",
	"clickhouse":  "clickhouse",
	"redshift":    "redshift",
	"hive":        "apachehive",
	"impala":      "apacheimpala",
	"derby":       "derby",
	"firebird":    "firebird",
	"h2":          "h2",
	"hsqldb":      "hsqldb",
	"db2":         "db2",
	"informix":    "informix",
	"presto":      "presto",
	"questdb":     "questdb",
	"sap":         "sap",
	"singlestore": "singlestore",
	"snowflake":   "snowflake",
	"spark":       "apachespark",
	"teradata":    "teradata",
	"timescaledb": "timescaledb",
	"trino":       "trino",
	"vertica":     "vertica",
	"yashandb":    "yashandb",
}

var dbBrandColorKey = map[string]string{
	"mysql":       "cyan",
	"postgres":    "blue",
	"postgresql":  "blue",
	"oracle":      "red",
	"sqlserver":   "red",
	"sqlite":      "blue",
	"rqlite":      "cyan",
	"dm":          "red",
	"mariadb":     "brown",
	"tidb":        "red",
	"oceanbase":   "blue",
	"doris":       "cyan",
	"starrocks":   "blue",
	"gbase":       "blue",
	"gbase8a":     "blue",
	"gbase8c":     "blue",
	"gbase8s":     "blue",
	"greenplum":   "green",
	"kingbase":    "red",
	"opengauss":   "orange",
	"cockroachdb": "purple",
	"yugabytedb":  "orange",
	"greatsql":    "green",
	"goldendb":    "yellow",
	"highgo":      "blue",
	"vastbase":    "blue",
	"cloudberry":  "orange",
	"clickhouse":  "yellow",
	"redshift":    "blue",
	"hive":        "yellow",
	"impala":      "cyan",
	"derby":       "blue",
	"firebird":    "red",
	"h2":          "blue",
	"hsqldb":      "cyan",
	"db2":         "blue",
	"informix":    "blue",
	"presto":      "pink",
	"questdb":     "orange",
	"sap":         "blue",
	"singlestore": "purple",
	"snowflake":   "cyan",
	"spark":       "orange",
	"teradata":    "orange",
	"timescaledb": "orange",
	"trino":       "purple",
	"vertica":     "purple",
	"yashandb":    "blue",
}

var containerBrandIconKey = map[string]string{
	"docker":  "docker",
	"podman":  "podman",
	"nerdctl": "containerd",
}

var containerBrandColorKey = map[string]string{
	"docker":  "blue",
	"podman":  "purple",
	"nerdctl": "gray",
}

var typeBrandIconKey = map[string]string{
	"redis":         "redis",
	"valkey":        "valkey",
	"mongodb":       "mongodb",
	"elasticsearch": "elasticsearch",
	"opensearch":    "opensearch",
	"k8s":           "kubernetes",
	"kubernetes":    "kubernetes",
	"docker":        "docker",
	"podman":        "podman",
}

var typeBrandColorKey = map[string]string{
	"redis":         "red",
	"valkey":        "blue",
	"mongodb":       "green",
	"elasticsearch": "yellow",
	"opensearch":    "blue",
	"k8s":           "blue",
	"kubernetes":    "blue",
	"docker":        "blue",
	"podman":        "purple",
}

var shellBrandColorKey = map[string]string{
	"powershell": "blue",
	"gitbash":    "orange",
	"bash":       "green",
	"zsh":        "blue",
	"fish":       "cyan",
}

// lucideCatalogMap maps "lucide:<name>" catalog keys to FluidUI Lucide glyphs.
var lucideCatalogMap = map[string]lucide.Icon{
	"square-terminal":     lucide.SquareTerminal,
	"terminal":            lucide.Terminal,
	"laptop":              lucide.Laptop,
	"laptop-minimal":      lucide.LaptopMinimal,
	"monitor":             lucide.Monitor,
	"monitor-smartphone":  lucide.MonitorSmartphone,
	"monitor-cog":         lucide.MonitorCog,
	"app-window":          lucide.AppWindow,
	"command":             lucide.Command,
	"code":                lucide.Code,
	"braces":              lucide.Braces,
	"square-code":         lucide.SquareCode,
	"file-code":           lucide.FileCode,
	"file-terminal":       lucide.FileTerminal,
	"binary":              lucide.Binary,
	"globe":               lucide.Globe,
	"earth":               lucide.Earth,
	"network":             lucide.Network,
	"wifi":                lucide.Wifi,
	"router":              lucide.Router,
	"cable":               lucide.Cable,
	"arrow-left-right":    lucide.ArrowLeftRight,
	"radio-tower":         lucide.RadioTower,
	"satellite":           lucide.Satellite,
	"radar":               lucide.Radar,
	"webhook":             lucide.Webhook,
	"plug":                lucide.Plug,
	"plug-zap":            lucide.PlugZap,
	"power":               lucide.Power,
	"folder":              lucide.Folder,
	"folder-open":         lucide.FolderOpen,
	"folders":             lucide.Folders,
	"folder-up":           lucide.FolderUp,
	"folder-tree":         lucide.FolderTree,
	"folder-kanban":       lucide.FolderKanban,
	"folder-cog":          lucide.FolderCog,
	"folder-search":       lucide.FolderSearch,
	"folder-lock":         lucide.FolderLock,
	"folder-key":          lucide.FolderKey,
	"file":                lucide.File,
	"files":               lucide.Files,
	"file-box":            lucide.FileBox,
	"file-up":             lucide.FileUp,
	"hard-drive":          lucide.HardDrive,
	"hard-drive-download": lucide.HardDriveDownload,
	"hard-drive-upload":   lucide.HardDriveUpload,
	"archive":             lucide.Archive,
	"download":            lucide.Download,
	"upload":              lucide.Upload,
	"share-2":             lucide.Share2,
	"link":                lucide.Link,
	"database":            lucide.Database,
	"database-zap":        lucide.DatabaseZap,
	"database-backup":     lucide.DatabaseBackup,
	"table":               lucide.Table,
	"table-2":             lucide.Table2,
	"layers":              lucide.Layers,
	"server":              lucide.Server,
	"server-cog":          lucide.ServerCog,
	"server-off":          lucide.ServerOff,
	"container":           lucide.Container,
	"box":                 lucide.Box,
	"boxes":               lucide.Boxes,
	"package":             lucide.Package,
	"rocket":              lucide.Rocket,
	"cloud":               lucide.Cloud,
	"cloud-cog":           lucide.CloudCog,
	"cloud-upload":        lucide.CloudUpload,
	"cloud-download":      lucide.CloudDownload,
	"cloud-off":           lucide.CloudOff,
	"cloud-lightning":     lucide.CloudLightning,
	"cpu":                 lucide.Cpu,
	"microchip":           lucide.Microchip,
	"memory-stick":        lucide.MemoryStick,
	"circuit-board":       lucide.CircuitBoard,
	"gauge":               lucide.Gauge,
	"activity":            lucide.Activity,
	"zap":                 lucide.Zap,
	"shield":              lucide.Shield,
	"shield-check":        lucide.ShieldCheck,
	"key-round":           lucide.KeyRound,
	"lock":                lucide.Lock,
	"git-branch":          lucide.GitBranch,
	"git-fork":            lucide.GitFork,
	"workflow":            lucide.Workflow,
	"bug":                 lucide.Bug,
	"wrench":              lucide.Wrench,
	"settings":            lucide.Settings,
	"refresh-cw":          lucide.RefreshCw,
	"filter":              lucide.Funnel,
	"star":                lucide.Star,
	"search":              lucide.Search,
	"layout-dashboard":    lucide.LayoutDashboard,
	"square-plus":         lucide.SquarePlus,
}

func localShellMarkID(shellPath, sessionType string) string {
	p := strings.ToLower(strings.TrimSpace(shellPath))
	if strings.HasPrefix(p, "wsl://") {
		distro := strings.TrimPrefix(p, "wsl://")
		if distro == "" {
			return "linux"
		}
		if _, ok := osBrandIconKey[distro]; ok {
			return distro
		}
		for _, sep := range []string{"-", "_", "."} {
			if idx := strings.Index(distro, sep); idx > 0 {
				base := distro[:idx]
				if _, ok := osBrandIconKey[base]; ok {
					return base
				}
			}
		}
		return "linux"
	}
	if strings.EqualFold(sessionType, "wsl") {
		return "linux"
	}
	if runtime.GOOS == "darwin" || runtime.GOOS == "linux" {
		if strings.Contains(p, "zsh") {
			return "zsh"
		}
		if strings.Contains(p, "pwsh") || strings.Contains(p, "powershell") {
			return "powershell"
		}
		if strings.Contains(p, "fish") {
			return "fish"
		}
		if strings.Contains(p, "bash") {
			return "bash"
		}
		return ""
	}
	inner := strings.TrimPrefix(p, "admin://")
	if strings.Contains(inner, "pwsh") || strings.Contains(inner, "powershell") {
		return "powershell"
	}
	if strings.Contains(inner, "zsh") {
		return "zsh"
	}
	if strings.Contains(inner, "fish") {
		return "fish"
	}
	if strings.Contains(inner, "bash") {
		if strings.Contains(inner, "/git/") || strings.Contains(inner, `\git\`) || strings.Contains(inner, "chocolatey") {
			return "gitbash"
		}
		return "bash"
	}
	return ""
}

// resolveConnectionColor returns the exact icon color for a connection
// (custom icon color > auto brand color > category color), matching connectionDisplayColor().
func connectionColor(p uitheme.Palette, cfg *session.ConnectionConfig, liveDistro string) color.NRGBA {
	if cfg == nil {
		return p.CatTerminal
	}
	if c, ok := uiIconColorByKey(cfg.CustomIconColor); ok {
		return c
	}
	t := strings.ToLower(cfg.Type)
	switch t {
	case "ssh":
		osID := strings.ToLower(strings.TrimSpace(liveDistro))
		if osID == "" {
			osID = strings.ToLower(strings.TrimSpace(cfg.DetectedOS))
		}
		if ck, ok := osBrandColorKey[osID]; ok {
			if c, ok := uiIconColorByKey(ck); ok {
				return c
			}
		}
	case "local", "wsl":
		mark := localShellMarkID(cfg.ShellPath, t)
		if mark != "" {
			if ck, ok := osBrandColorKey[mark]; ok {
				if c, ok := uiIconColorByKey(ck); ok {
					return c
				}
			}
			if ck, ok := shellBrandColorKey[mark]; ok {
				if c, ok := uiIconColorByKey(ck); ok {
					return c
				}
			}
		}
	case "database":
		if ck, ok := dbBrandColorKey[strings.ToLower(cfg.DBType)]; ok {
			if c, ok := uiIconColorByKey(ck); ok {
				return c
			}
		}
	case "container":
		if ck, ok := containerBrandColorKey[strings.ToLower(cfg.ContainerRuntime)]; ok {
			if c, ok := uiIconColorByKey(ck); ok {
				return c
			}
		}
	default:
		if ck, ok := typeBrandColorKey[t]; ok {
			if c, ok := uiIconColorByKey(ck); ok {
				return c
			}
		}
	}
	return p.CategoryColor(t)
}

// renderCatalogIcon renders a "brand:<key>" or "lucide:<key>" catalog icon if recognized.
func renderCatalogIcon(catalogKey string, size float64, col color.NRGBA) (fluidui.Element, bool) {
	k := strings.ToLower(strings.TrimSpace(catalogKey))
	if strings.HasPrefix(k, "brand:") {
		bKey := strings.TrimPrefix(k, "brand:")
		if bmp := Brand(bKey, col); bmp != nil {
			return fluidui.Image(bmp).Width(fluidui.Px(size)).Height(fluidui.Px(size)).NoShrink(), true
		}
	}
	if strings.HasPrefix(k, "lucide:") {
		lKey := strings.TrimPrefix(k, "lucide:")
		if glyph, ok := lucideCatalogMap[lKey]; ok {
			return fluidui.NewIcon(glyph, fluidui.IconOptions{Color: col}).Width(fluidui.Px(size)).Height(fluidui.Px(size)).NoShrink(), true
		}
	}
	return fluidui.Element{}, false
}

// connectionIconEl renders the 1:1 connection icon (custom catalog icon > live/detected OS brand >
// shell brand > database/container/NoSQL brand > default Lucide icon) at the given size.
func Connection(p uitheme.Palette, cfg *session.ConnectionConfig, liveDistro string, size float64) fluidui.Element {
	col := connectionColor(p, cfg, liveDistro)
	if cfg == nil {
		return fluidui.NewIcon(lucide.SquareTerminal, fluidui.IconOptions{Color: col}).Width(fluidui.Px(size)).Height(fluidui.Px(size)).NoShrink()
	}

	// 1. User custom icon overrides everything
	if cfg.CustomIcon != "" {
		if el, ok := renderCatalogIcon(cfg.CustomIcon, size, col); ok {
			return el
		}
	}

	t := strings.ToLower(cfg.Type)

	// 2. SSH live or persisted detected OS distro brand mark
	if t == "ssh" {
		osID := strings.ToLower(strings.TrimSpace(liveDistro))
		if osID == "" {
			osID = strings.ToLower(strings.TrimSpace(cfg.DetectedOS))
		}
		if bKey, ok := osBrandIconKey[osID]; ok {
			if bmp := Brand(bKey, col); bmp != nil {
				return fluidui.Image(bmp).Width(fluidui.Px(size)).Height(fluidui.Px(size)).NoShrink()
			}
		}
	}

	// 3. Local / WSL shell or distro brand mark
	if t == "local" || t == "wsl" {
		mark := localShellMarkID(cfg.ShellPath, t)
		if mark != "" {
			bKey := mark
			if mapped, ok := osBrandIconKey[mark]; ok {
				bKey = mapped
			}
			if bmp := Brand(bKey, col); bmp != nil {
				return fluidui.Image(bmp).Width(fluidui.Px(size)).Height(fluidui.Px(size)).NoShrink()
			}
		}
	}

	// 4. SQL database brand mark (mysql, postgres, oracle, clickhouse, dm, ...)
	if t == "database" && cfg.DBType != "" {
		if bKey, ok := dbBrandIconKey[strings.ToLower(cfg.DBType)]; ok {
			if bmp := Brand(bKey, col); bmp != nil {
				return fluidui.Image(bmp).Width(fluidui.Px(size)).Height(fluidui.Px(size)).NoShrink()
			}
		}
	}

	// 5. Container runtime brand mark (docker, podman, nerdctl)
	if t == "container" && cfg.ContainerRuntime != "" {
		if bKey, ok := containerBrandIconKey[strings.ToLower(cfg.ContainerRuntime)]; ok {
			if bmp := Brand(bKey, col); bmp != nil {
				return fluidui.Image(bmp).Width(fluidui.Px(size)).Height(fluidui.Px(size)).NoShrink()
			}
		}
	}

	// 6. Standalone brand types (redis, mongodb, elasticsearch, k8s, docker, podman)
	if bKey, ok := typeBrandIconKey[t]; ok {
		if bmp := Brand(bKey, col); bmp != nil {
			return fluidui.Image(bmp).Width(fluidui.Px(size)).Height(fluidui.Px(size)).NoShrink()
		}
	}

	// 7. Default protocol Lucide glyph (SquareTerminal for SSH, matching original)
	return fluidui.NewIcon(ForType(t), fluidui.IconOptions{Color: col}).Width(fluidui.Px(size)).Height(fluidui.Px(size)).NoShrink()
}

// groupIconEl renders the 1:1 group icon (custom icon > open/closed folder) with custom or CatGroup color.
func Group(p uitheme.Palette, g *session.ConnectionGroup, expanded bool, size float64) fluidui.Element {
	col := p.CatGroup
	if g != nil {
		if c, ok := uiIconColorByKey(g.Color); ok {
			col = c
		}
		if g.Icon != "" {
			if el, ok := renderCatalogIcon(g.Icon, size, col); ok {
				return el
			}
		}
	}
	glyph := lucide.Folder
	if expanded {
		glyph = lucide.FolderOpen
	}
	return fluidui.NewIcon(glyph, fluidui.IconOptions{Color: col}).Width(fluidui.Px(size)).Height(fluidui.Px(size)).NoShrink()
}

func ForType(connType string) lucide.Icon {
	switch strings.ToLower(connType) {
	case "start":
		return lucide.SquarePlus
	case "ssh":
		return lucide.SquareTerminal
	case "telnet":
		return lucide.Terminal
	case "winrm":
		return lucide.MonitorCog
	case "mosh":
		return lucide.Zap
	case "local":
		return lucide.Laptop
	case "wsl":
		return lucide.LaptopMinimal
	case "serial":
		return lucide.Cable
	case "tcp":
		return lucide.ArrowLeftRight
	case "workspace":
		return lucide.LayoutDashboard
	case "sftp":
		return lucide.Folders
	case "scp":
		return lucide.FileUp
	case "ftp":
		return lucide.FolderUp
	case "smb":
		return lucide.HardDrive
	case "s3":
		return lucide.Cloud
	case "webdav":
		return lucide.Globe
	case "local-file":
		return lucide.Folder
	case "database", "mysql", "postgres", "postgresql", "sqlite", "mssql", "oracle", "clickhouse":
		return lucide.Database
	case "redis", "valkey", "mongodb", "elasticsearch", "opensearch":
		return lucide.DatabaseZap
	case "container", "docker", "podman":
		return lucide.Box
	case "k8s", "kubernetes":
		return lucide.Boxes
	case "monitor":
		return lucide.Activity
	case "settings":
		return lucide.Settings
	case "tools":
		return lucide.Wrench
	case "rdp":
		return lucide.Monitor
	case "vnc":
		return lucide.MonitorSmartphone
	case "spice":
		return lucide.MonitorCloud
	case "x11-desktop":
		return lucide.AppWindow
	case "web":
		return lucide.Globe
	default:
		return lucide.Server
	}
}
