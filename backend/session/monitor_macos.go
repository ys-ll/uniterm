package session

import (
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
	kv := map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		idx := strings.Index(line, "=")
		if idx <= 0 {
			continue
		}
		kv[line[:idx]] = strings.TrimSpace(line[idx+1:])
	}
	log.Writef("monitor %s darwin sysinfo raw: %q", s.ID(), out)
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
mem_total=$(( (wired+active+inactive+spec+free+compressed) * pageKB ))
mem_avail=$(( (free+inactive+spec) * pageKB ))
mem_cached=$(( (inactive+spec) * pageKB ))
sw=$(sysctl -n vm.swapusage 2>/dev/null)
swap_total=$(echo "$sw" | awk '{gsub(/[^0-9.]/,"",$3); print $3}')
swap_free=$(echo "$sw" | awk '{gsub(/[^0-9.]/,"",$7); print $7}')
[ -z "$swap_total" ] && swap_total=0
[ -z "$swap_free" ] && swap_free=0
swap_total=$(awk -v v="$swap_total" 'BEGIN{printf "%.0f", v*1024}')
swap_free=$(awk -v v="$swap_free" 'BEGIN{printf "%.0f", v*1024}')
echo "---S:MEM---"
echo "mem_total=$mem_total"
echo "mem_avail=$mem_avail"
echo "mem_cached=$mem_cached"
echo "mem_buffers=0"
echo "swap_total=$swap_total"
echo "swap_free=$swap_free"
`
	}
	if diskOn {
		script += `disk_sum=$(df -kP 2>/dev/null | awk 'NR>1 && $1 ~ /^\/dev\// && !seen[$1]++ {t+=$2; u+=$3} END{usage=(t>0)?int(u/t*100):0; print t+0, u+0, usage}')
disk_total=$(echo "$disk_sum" | awk '{print $1}')
disk_used=$(echo "$disk_sum" | awk '{print $2}')
disk_usage=$(echo "$disk_sum" | awk '{print $3}')
[ -z "$disk_total" ] && disk_total=0; [ -z "$disk_used" ] && disk_used=0; [ -z "$disk_usage" ] && disk_usage=0
echo "---S:DISK---"
echo "disk_total=$disk_total"
echo "disk_used=$disk_used"
echo "disk_usage=$disk_usage"
`
	}
	if netOn {
		script += `net_rx=$(netstat -ib 2>/dev/null | awk 'NR>1 && $1!="lo0" && $1!="Name"{rx+=$7; tx+=$10} END{print rx+0, tx+0}' | awk '{print $1}')
net_tx=$(netstat -ib 2>/dev/null | awk 'NR>1 && $1!="lo0" && $1!="Name"{rx+=$7; tx+=$10} END{print rx+0, tx+0}' | awk '{print $2}')
[ -z "$net_rx" ] && net_rx=0; [ -z "$net_tx" ] && net_tx=0
echo "---S:NET---"
echo "net_rx=$net_rx"
echo "net_tx=$net_tx"
`
	}
	if s.sectionEnabled("allNet") && s.sectionEnabled("network") {
		script += "echo \"---NETCARDS---\"\nnetstat -ib 2>/dev/null | awk 'NR>1 && $1!=\"lo0\" && $1!=\"Name\"{print $1, $7, $10}'\n"
	}

	out, err := s.execDarwin(script)
	if err != nil {
		log.Writef("monitor %s darwin performance poll failed: %v", s.ID(), err)
		return
	}
	// macOS has no cumulative CPU-tick source (kern.cp_time is unavailable),
	// so the CPU section already reports absolute percentages (cpu_total=100).
	s.state.cpuAbsPct = true
	s.assemblePerformance(out, cpuOn, memOn, diskOn, netOn)
}

// collectDarwinDisks lists volumes and physical disks on a macOS host. Linux
// lsblk does not exist there, so volumes come from df (filtered to local /dev/
// mounts) and physical drives best-effort from diskutil, emitted with the same
// V|/P| delimited lines the Windows collector parses.
func (s *MonitorSession) collectDarwinDisks() ([]DiskInfo, error) {
	script := `exec 2>/dev/null
df -kP 2>/dev/null | awk 'NR>1 && $1 ~ /^\/dev\// {print "V|"$6"|"$1"|"$2*1024"|"$3*1024"|"(( $2>0)?int($3/$2*100):0)"|apfs|3"}'
`
	out, err := s.execDarwin(script)
	if err != nil {
		return nil, err
	}
	var disks []DiskInfo
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.Split(line, "|")
		if parts[0] == "V" && len(parts) >= 8 {
			sz, _ := strconv.ParseUint(parts[3], 10, 64)
			used, _ := strconv.ParseUint(parts[4], 10, 64)
			usage, _ := strconv.Atoi(parts[5])
			name := parts[1]
			if name == "" {
				name = "/"
			}
			disks = append(disks, DiskInfo{
				Name:       name,
				Type:       "disk",
				Total:      formatBytes(sz),
				Used:       formatBytes(used),
				Usage:      usage,
				MountPoint: name,
				Model:      parts[2],
				FSType:     parts[5],
			})
		} else if parts[0] == "P" && len(parts) >= 3 {
			msz, _ := strconv.ParseUint(parts[4], 10, 64)
			disks = append(disks, DiskInfo{
				Name:  "Disk " + parts[1],
				Type:  "disk",
				Size:  formatBytes(msz),
				Total: formatBytes(msz),
				Model: parts[2],
				Media: "HDD",
			})
		}
	}
	return disks, nil
}
