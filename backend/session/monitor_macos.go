package session

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/ys-ll/uniterm/backend/log"
)

// probeRemoteOS decides the remote OS when the banner carries no
// "for_Windows" marker (early/standalone Windows OpenSSH builds omit it). It
// runs `uname -s`, which exists on POSIX hosts but fails on a Windows
// cmd/powershell shell, so an error implies Windows; a "Darwin" result
// identifies a macOS host.
func (s *MonitorSession) probeRemoteOS() string {
	session, err := s.client.NewSession()
	if err != nil {
		return remoteOSWindowsOpenSSH
	}
	defer session.Close()
	out, err := session.Output("uname -s")
	if err != nil {
		log.Writef("monitor %s probe uname failed (%v); treating remote as Windows", s.ID(), err)
		return remoteOSWindowsOpenSSH
	}
	name := strings.TrimSpace(string(out))
	if name == "" {
		return remoteOSWindowsOpenSSH
	}
	if strings.HasPrefix(strings.ToLower(name), "darwin") {
		return remoteOSDarwin
	}
	return "linux"
}

// collectDarwinSystemInfo gathers OS identity fields for a macOS (Darwin) host,
// mirroring the map shape produced by collectSystemInfo for Linux. Linux
// /proc-based commands do not exist on macOS, so this uses sw_vers/sysctl/df.
func (s *MonitorSession) collectDarwinSystemInfo() map[string]interface{} {
	script := `exec 2>/dev/null
p=$(sw_vers -productName 2>/dev/null); v=$(sw_vers -productVersion 2>/dev/null)
b=$(sw_vers -buildVersion 2>/dev/null)
echo "OS=$p"
echo "VERSION=$v ($b)"
echo "KERNEL=$(uname -r)"
echo "HOSTNAME=$(hostname)"
echo "TIMEZONE=$(date +%Z)"
echo "ARCH=$(uname -m)"
cm=$(sysctl -n machdep.cpu.brand_string 2>/dev/null)
if [ -z "$cm" ]; then cm=$(sysctl -n hw.model 2>/dev/null); fi
if [ -z "$cm" ]; then cm=$(uname -m 2>/dev/null); fi
echo "CPUMODEL=$cm"
echo "CORES=$(sysctl -n hw.logicalcpu 2>/dev/null)"
cf=$(sysctl -n hw.cpufrequency 2>/dev/null)
echo "CPUFREQ=$([ -n "$cf" ] 2>/dev/null && [ "$cf" -gt 0 ] 2>/dev/null && echo $(( cf / 1000000 )))"
mem=$(sysctl -n hw.memsize 2>/dev/null); [ -z "$mem" ] && mem=0
echo "MEMBYTES=$mem"
echo "DISKTOTAL=$(df -h / 2>/dev/null | awk 'NR==2{print $2}')"
ip=$(ipconfig getifaddr en0 2>/dev/null); [ -z "$ip" ] && ip=$(ipconfig getifaddr en1 2>/dev/null)
echo "LOCALIP=$ip"
bt=$(sysctl -n kern.boottime 2>/dev/null)
up=0
sec=$(echo "$bt" | awk '{for(i=1;i<=NF;i++) if($i=="sec"){gsub(/[^0-9]/,"",$(i+2)); print $(i+2); break}}')
if [ -n "$sec" ]; then now=$(date +%s); up=$(( now - sec )); fi
[ "$up" -lt 0 ] 2>/dev/null && up=0
echo "UPTIME=$up"
echo "USER=$(whoami)"
echo "EPOCH=$(date +%s)"`
	out, err := s.execDarwin(script)
	if err != nil {
		log.Writef("monitor %s darwin sysinfo failed: %v", s.ID(), err)
		return nil
	}
	return parseDarwinSystemInfoOutput(out)
}

// parseDarwinSystemInfoOutput converts the key=value output of the Darwin
// system info probe into the payload consumed by the frontend.
func parseDarwinSystemInfoOutput(out string) map[string]interface{} {
	kv := map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		idx := strings.Index(line, "=")
		if idx <= 0 {
			continue
		}
		kv[line[:idx]] = strings.TrimSpace(line[idx+1:])
	}
	cores, _ := strconv.Atoi(kv["CORES"])
	memBytes, _ := strconv.ParseFloat(kv["MEMBYTES"], 64)
	uptime, _ := strconv.ParseInt(kv["UPTIME"], 10, 64)
	epoch, _ := strconv.ParseInt(kv["EPOCH"], 10, 64)
	return map[string]interface{}{
		"os":        kv["OS"],
		"version":   kv["VERSION"],
		"kernel":    kv["KERNEL"],
		"hostname":  kv["HOSTNAME"],
		"timezone":  kv["TIMEZONE"],
		"arch":      kv["ARCH"],
		"cpuModel":  kv["CPUMODEL"],
		"cores":     cores,
		"cpuFreq":   kv["CPUFREQ"],
		"memTotal":  roundFloat(memBytes/1024/1024/1024, 2),
		"diskTotal": kv["DISKTOTAL"],
		"localIP":   kv["LOCALIP"],
		"uptimeSec": uptime,
		"user":      kv["USER"],
		"epochSec":  epoch,
	}
}

// execDarwin runs a sh script on a macOS host (over a plain non-PTY session) and
// returns its output. Unlike Windows there is no encoding dance needed; the
// script is written in POSIX sh (macOS default shell) so it runs directly.
// Output is kept even when the remote omits an exit status.
func (s *MonitorSession) execDarwin(script string) (string, error) {
	session, err := s.client.NewSession()
	if err != nil {
		return "", err
	}
	defer session.Close()
	out, err := session.Output(script)
	if err != nil && len(out) == 0 {
		log.Writef("monitor %s execDarwin: err=%v out=%q", s.ID(), err, string(out))
		return "", err
	}
	return string(out), nil
}

// collectDarwinPerformance gathers CPU/memory/disk/network gauges for a macOS
// (Darwin) host. macOS has no /proc or vmstat-style fields, but sysctl
// kern.cp_time exposes cumulative CPU ticks (suitable for the same delta model),
// vm_stat gives page-based memory, netstat -ib gives per-interface bytes and
// df -kP gives disk. The script emits the identical "---S:*---" markers so the
// shared assemblePerformance builds the same "performance" payload as Linux.
// Per-core CPU counters have no cheap absolute-counter source on macOS, so the
// CORE section is omitted (the "all CPU" list simply stays empty).
func (s *MonitorSession) collectDarwinPerformance() {
	cpuOn := s.sectionEnabled("cpu")
	memOn := s.sectionEnabled("memory")
	diskOn := s.sectionEnabled("disk")
	netOn := s.sectionEnabled("network")
	allNet := s.sectionEnabled("allNet") && netOn

	script := "exec 2>/dev/null\n"
	if cpuOn {
		script += `usage=$(ps -A -o %cpu 2>/dev/null | awk '{s+=$1} END{print s+0}')
cores=$(sysctl -n hw.logicalcpu 2>/dev/null); [ -z "$cores" ] && cores=1
[ "$cores" -le 0 ] 2>/dev/null && cores=1
usage=$(awk -v u="$usage" -v c="$cores" 'BEGIN{x=u/c; if(x>100)x=100; if(x<0)x=0; printf "%d", x}')
[ -z "$usage" ] && usage=0
cpu_idle=$((100 - usage)); [ "$cpu_idle" -lt 0 ] 2>/dev/null && cpu_idle=0
cpu_user=0; cpu_sys=0
cpu_total=100
cores=$(sysctl -n hw.logicalcpu 2>/dev/null); [ -z "$cores" ] && cores=1
loadavg=$(sysctl -n vm.loadavg 2>/dev/null | awk '{print $2,$3,$4}')
[ -z "$loadavg" ] && loadavg="0 0 0"
proc_count=$(ps -e 2>/dev/null | wc -l | tr -d ' ')
[ -z "$proc_count" ] && proc_count=1
if [ "$proc_count" -gt 0 ] 2>/dev/null; then proc_count=$((proc_count - 1)); fi
echo "---S:CPU---"
echo "cpu_total=$cpu_total"
echo "cpu_idle=$cpu_idle"
echo "cpu_user=$cpu_user"
echo "cpu_system=$cpu_sys"
echo "cpu_iowait=0"
echo "cores=$cores"
echo "processes=$proc_count"
echo "handles=0"
echo "loadavg=$loadavg"
`
	}
	if memOn {
		script += `page_size=$(sysctl -n hw.pagesize 2>/dev/null); [ -z "$page_size" ] && page_size=4096
wired=$(vm_stat 2>/dev/null | awk '/Pages wired/{print $4}' | tr -dc '0-9')
active=$(vm_stat 2>/dev/null | awk '/Pages active/{print $3}' | tr -dc '0-9')
inactive=$(vm_stat 2>/dev/null | awk '/Pages inactive/{print $3}' | tr -dc '0-9')
spec=$(vm_stat 2>/dev/null | awk '/Pages speculative/{print $3}' | tr -dc '0-9')
free=$(vm_stat 2>/dev/null | awk '/Pages free/{print $3}' | tr -dc '0-9')
compressed=$(vm_stat 2>/dev/null | awk '/Pages occupied by compressor/{print $5}' | tr -dc '0-9')
[ -z "$wired" ] && wired=0; [ -z "$active" ] && active=0; [ -z "$inactive" ] && inactive=0
[ -z "$spec" ] && spec=0; [ -z "$free" ] && free=0; [ -z "$compressed" ] && compressed=0
pageKB=$(( page_size / 1024 )); [ "$pageKB" -eq 0 ] 2>/dev/null && pageKB=4
mem_total=$(sysctl -n hw.memsize 2>/dev/null); [ -z "$mem_total" ] && mem_total=0
mem_total=$(( mem_total / 1024 ))
if [ "$mem_total" -le 0 ] 2>/dev/null; then mem_total=$(( (wired+active+inactive+spec+free+compressed) * pageKB )); fi
mem_avail=$(( (free+inactive+spec) * pageKB ))
if [ "$mem_avail" -gt "$mem_total" ] 2>/dev/null; then mem_avail=$mem_total; fi
mem_cached=$(( (inactive+spec) * pageKB ))
sw=$(sysctl -n vm.swapusage 2>/dev/null)
echo "---S:MEM---"
echo "mem_total=$mem_total"
echo "mem_avail=$mem_avail"
echo "mem_cached=$mem_cached"
echo "mem_buffers=0"
echo "swap_usage=$sw"
`
	}
	if diskOn {
		script += "echo \"---DFRAW---\"\ndf -kP 2>/dev/null\n"
	}
	if netOn {
		script += "echo \"---NETRAW---\"\nnetstat -ib 2>/dev/null\n"
	}

	out, err := s.execDarwin(script)
	if err != nil {
		log.Writef("monitor %s darwin performance poll failed: %v", s.ID(), err)
		return
	}
	out = expandDarwinPerformanceRaw(out, allNet)
	// macOS has no cumulative CPU-tick source (kern.cp_time is unavailable),
	// so the CPU section already reports absolute percentages (cpu_total=100).
	s.state.cpuAbsPct = true
	s.assemblePerformance(out, cpuOn, memOn, diskOn, netOn)
}

func isSectionMarker(line string) bool {
	t := strings.TrimSpace(line)
	return len(t) > 6 && strings.HasPrefix(t, "---") && strings.HasSuffix(t, "---")
}

// expandDarwinPerformanceRaw replaces the raw command output sections with the
// key=value sections assemblePerformance consumes.
func expandDarwinPerformanceRaw(out string, includePerNic bool) string {
	lines := strings.Split(out, "\n")
	var b strings.Builder
	for i := 0; i < len(lines); {
		marker := strings.TrimSpace(lines[i])
		if marker == "---DFRAW---" || marker == "---NETRAW---" {
			i++
			var raw []string
			for i < len(lines) && !isSectionMarker(lines[i]) {
				raw = append(raw, lines[i])
				i++
			}
			if marker == "---DFRAW---" {
				b.WriteString(darwinDiskSummaryFromRows(parseDarwinDFRows(raw)))
			} else {
				b.WriteString(darwinNetSections(raw, includePerNic))
			}
			continue
		}
		b.WriteString(lines[i])
		b.WriteString("\n")
		i++
	}
	return b.String()
}

// darwinNetSections dedupes `netstat -ib` rows per interface and emits the
// S:NET / NETCARDS sections. macOS prints one row per interface per address
// family with identical byte counters, so summing raw rows would double count.
func darwinNetSections(raw []string, includePerNic bool) string {
	stats := parseDarwinNetstatIB(raw)
	names := make([]string, 0, len(stats))
	var totalRx, totalTx uint64
	for name, st := range stats {
		names = append(names, name)
		totalRx += st.rx
		totalTx += st.tx
	}
	sort.Strings(names)
	var b strings.Builder
	fmt.Fprintf(&b, "---S:NET---\nnet_rx=%d\nnet_tx=%d\n", totalRx, totalTx)
	if includePerNic {
		b.WriteString("---NETCARDS---\n")
		for _, name := range names {
			st := stats[name]
			fmt.Fprintf(&b, "%s %d %d\n", name, st.rx, st.tx)
		}
	}
	return b.String()
}

type darwinNetIface struct{ rx, tx uint64 }

// parseDarwinNetstatIB parses `netstat -ib` output into one byte counter pair
// per non-loopback interface. Duplicate rows for the same interface are folded
// by keeping the largest counter pair seen for that interface.
func parseDarwinNetstatIB(lines []string) map[string]darwinNetIface {
	stats := map[string]darwinNetIface{}
	for _, line := range lines {
		f := strings.Fields(strings.TrimSpace(line))
		if len(f) < 10 {
			continue
		}
		name := f[0]
		if name == "Name" || name == "lo0" {
			continue
		}
		rx, errRx := strconv.ParseUint(f[6], 10, 64)
		tx, errTx := strconv.ParseUint(f[9], 10, 64)
		if errRx != nil || errTx != nil {
			continue
		}
		cur := stats[name]
		if rx > cur.rx {
			cur.rx = rx
		}
		if tx > cur.tx {
			cur.tx = tx
		}
		stats[name] = cur
	}
	return stats
}

// parseDarwinSwapUsageKB parses `sysctl -n vm.swapusage` output such as
// "total = 1024.00M  used = 0.00M  free = 1024.00M  (encrypted)" into KB.
func parseDarwinSwapUsageKB(raw string) (uint64, uint64, bool) {
	fields := strings.Fields(raw)
	var total, free uint64
	var gotTotal, gotFree bool
	for i := 0; i+2 < len(fields); i++ {
		label := fields[i]
		if label != "total" && label != "free" {
			continue
		}
		if fields[i+1] != "=" {
			continue
		}
		kb, ok := parseByteSizeKB(fields[i+2])
		if !ok {
			continue
		}
		if label == "total" {
			total, gotTotal = kb, true
		} else {
			free, gotFree = kb, true
		}
	}
	return total, free, gotTotal && gotFree
}

func parseByteSizeKB(value string) (uint64, bool) {
	value = strings.TrimSpace(value)
	i := 0
	for i < len(value) && ((value[i] >= '0' && value[i] <= '9') || value[i] == '.') {
		i++
	}
	if i == 0 {
		return 0, false
	}
	n, err := strconv.ParseFloat(value[:i], 64)
	if err != nil || n < 0 {
		return 0, false
	}
	unit := strings.ToUpper(strings.TrimSpace(value[i:]))
	var mult float64
	switch unit {
	case "B":
		mult = 1.0 / 1024
	case "K", "KB":
		mult = 1
	case "M", "MB":
		mult = 1024
	case "G", "GB":
		mult = 1024 * 1024
	case "T", "TB":
		mult = 1024 * 1024 * 1024
	default:
		return 0, false
	}
	return uint64(math.Round(n * mult)), true
}

type darwinDFRow struct {
	dev             string
	mount           string
	totalKB, usedKB uint64
}

// parseDarwinDFRows parses `df -kP` output, keeping local /dev/ filesystems.
func parseDarwinDFRows(lines []string) []darwinDFRow {
	var rows []darwinDFRow
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		f := strings.Fields(line)
		if len(f) < 6 || !strings.HasPrefix(f[0], "/dev/") {
			continue
		}
		total, errTotal := strconv.ParseUint(f[1], 10, 64)
		used, errUsed := strconv.ParseUint(f[2], 10, 64)
		if errTotal != nil || errUsed != nil {
			continue
		}
		rows = append(rows, darwinDFRow{
			dev:     f[0],
			mount:   strings.Join(f[5:], " "),
			totalKB: total,
			usedKB:  used,
		})
	}
	return rows
}

// darwinDiskSummaryFromRows builds the S:DISK summary section. Modern macOS
// exposes the system snapshot and the live Data volume as separate /dev entries
// with the same container capacity, so when /System/Volumes/Data is present it
// stands in for the root container and the other synthetic system volumes are
// skipped to avoid double counting.
func darwinDiskSummaryFromRows(rows []darwinDFRow) string {
	hasData := false
	for _, r := range rows {
		if r.mount == "/System/Volumes/Data" {
			hasData = true
			break
		}
	}
	seen := map[string]bool{}
	var total, used uint64
	for _, r := range rows {
		if hasData && (r.mount == "/" || (strings.HasPrefix(r.mount, "/System/Volumes/") && r.mount != "/System/Volumes/Data")) {
			continue
		}
		key := r.dev + "|" + r.mount
		if seen[key] {
			continue
		}
		seen[key] = true
		total += r.totalKB
		used += r.usedKB
	}
	usage := 0
	if total > 0 {
		usage = int(used * 100 / total)
		if usage > 100 {
			usage = 100
		}
	}
	return fmt.Sprintf("---S:DISK---\ndisk_total=%d\ndisk_used=%d\ndisk_usage=%d\n", total, used, usage)
}

// parseDarwinMountTypes maps device paths to filesystem types from `mount`.
func parseDarwinMountTypes(mountOut string) map[string]string {
	types := map[string]string{}
	for _, line := range strings.Split(mountOut, "\n") {
		line = strings.TrimSpace(line)
		idx := strings.Index(line, " on ")
		if idx <= 0 {
			continue
		}
		dev := strings.TrimSpace(line[:idx])
		rest := line[idx+len(" on "):]
		p := strings.LastIndex(rest, " (")
		if p < 0 {
			continue
		}
		opts := strings.TrimSuffix(strings.TrimSpace(rest[p+2:]), ")")
		fsType := strings.TrimSpace(strings.Split(opts, ",")[0])
		if fsType != "" {
			types[dev] = fsType
		}
	}
	return types
}

// collectDarwinDisks lists local macOS volumes from df -kP and resolves their
// filesystem type from mount; Linux lsblk does not exist there.
func (s *MonitorSession) collectDarwinDisks() ([]DiskInfo, error) {
	script := "df -kP 2>/dev/null\necho \"__MOUNT__\"\nmount 2>/dev/null\n"
	out, err := s.execDarwin(script)
	if err != nil {
		return nil, err
	}
	return parseDarwinDisksOutput(out), nil
}

func parseDarwinDisksOutput(out string) []DiskInfo {
	dfPart, mountPart, _ := strings.Cut(out, "__MOUNT__")
	fsTypes := parseDarwinMountTypes(mountPart)
	rows := parseDarwinDFRows(strings.Split(dfPart, "\n"))
	disks := make([]DiskInfo, 0, len(rows))
	for _, r := range rows {
		if strings.HasPrefix(r.mount, "/System/Volumes/") && r.mount != "/System/Volumes/Data" {
			continue
		}
		usage := 0
		if r.totalKB > 0 {
			usage = int(r.usedKB * 100 / r.totalKB)
			if usage > 100 {
				usage = 100
			}
		}
		total := formatBytes(r.totalKB * 1024)
		used := formatBytes(r.usedKB * 1024)
		disks = append(disks, DiskInfo{
			Name:       r.dev,
			Type:       "part",
			MountPoint: r.mount,
			Size:       total,
			Total:      total,
			Used:       used,
			Usage:      usage,
			Media:      "-",
			FSType:     fsTypes[r.dev],
		})
	}
	return disks
}

// getNetworkCardsDarwin lists macOS interfaces from `ifconfig -a`.
func (s *MonitorSession) getNetworkCardsDarwin() ([]NetCardInfo, error) {
	out, err := s.execDarwin("ifconfig -a 2>/dev/null")
	if err != nil {
		return nil, err
	}
	return parseDarwinIfconfig(out), nil
}

func parseDarwinIfconfig(out string) []NetCardInfo {
	cards := []NetCardInfo{}
	var cur *NetCardInfo
	for _, line := range strings.Split(out, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		if line[0] != ' ' && line[0] != '\t' {
			cur = nil
			idx := strings.Index(line, ":")
			if idx <= 0 {
				continue
			}
			name := line[:idx]
			if name == "lo0" {
				continue
			}
			state := "DOWN"
			if flags := line[idx+1:]; strings.Contains(flags, "<") && strings.Contains(flags, "UP") {
				state = "UP"
			}
			cardType := "Virtual"
			switch {
			case strings.HasPrefix(name, "en") || strings.HasPrefix(name, "eth") || strings.HasPrefix(name, "fw"):
				cardType = "Physical"
			case strings.HasPrefix(name, "bridge"):
				cardType = "Bridge"
			}
			cards = append(cards, NetCardInfo{
				Name:  name,
				State: state,
				Speed: "-",
				Type:  cardType,
			})
			cur = &cards[len(cards)-1]
			continue
		}
		if cur == nil {
			continue
		}
		f := strings.Fields(line)
		if len(f) < 2 {
			continue
		}
		switch f[0] {
		case "ether":
			cur.MAC = f[1]
		case "inet":
			cur.IPAddrs = append(cur.IPAddrs, f[1])
		case "inet6":
			ip := f[1]
			if p := strings.Index(ip, "%"); p >= 0 {
				ip = ip[:p]
			}
			cur.IPAddrs = append(cur.IPAddrs, ip)
		case "status:":
			switch f[1] {
			case "active":
				cur.State = "UP"
			case "inactive":
				cur.State = "DOWN"
			}
		}
	}
	return cards
}
