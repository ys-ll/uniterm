package session

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/ys-ll/uniterm/backend/log"
)

type dfEntry struct {
	Spec, FSType, Total, Used, Mount string
	Usage                            int
}

// parseDfOutput parses `df -hT` output (with a fallback to plain `df -h`
// when the Type column is absent). The mount point is the last field and
// never contains literal spaces: /etc/mtab escapes them as \040.
func parseDfOutput(out string) []dfEntry {
	rows := []dfEntry{}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "Filesystem") {
			continue
		}
		f := strings.Fields(line)
		var r dfEntry
		switch {
		case len(f) >= 7: // Filesystem Type Size Used Avail Use% Mount
			if !isSizeField(f[2]) {
				continue
			}
			r = dfEntry{Spec: f[0], FSType: f[1], Total: f[2], Used: f[3], Usage: atoiTrimPct(f[5]), Mount: f[6]}
		case len(f) >= 6: // Filesystem Size Used Avail Use% Mount
			if !isSizeField(f[1]) {
				continue
			}
			r = dfEntry{Spec: f[0], Total: f[1], Used: f[2], Usage: atoiTrimPct(f[4]), Mount: f[5]}
		default:
			continue
		}
		rows = append(rows, r)
	}
	return rows
}

func atoiTrimPct(s string) int {
	n, _ := strconv.Atoi(strings.TrimSuffix(s, "%"))
	return n
}

// isSizeField reports whether s looks like a df size cell ("40G", "0", "1.0T").
// Every real df row starts the size column with a digit, while localized header
// rows (e.g. the Chinese 文件系统 … 容量 … 挂载点) do not. Without this check a
// localized header is parsed as a data row and leaks into the disk list as a
// bogus "挂载点 / 已用 / 容量" entry.
func isSizeField(s string) bool {
	return s != "" && s[0] >= '0' && s[0] <= '9'
}

func safeIndex(arr []string, idx int) string {
	if idx < len(arr) {
		return arr[idx]
	}
	return ""
}

func (s *MonitorSession) collectProcessesPosix() {
	session, err := s.client.NewSession()
	if err != nil {
		return
	}
	defer session.Close()

	script := `exec 2>/dev/null
cpu_line=$(head -1 /proc/stat)
cpu_total=$(echo "$cpu_line" | awk '{print $2+$3+$4+$5+$6+$7+$8+$9}')
cpu_idle=$(echo "$cpu_line" | awk '{print $5}')
[ -z "$cpu_total" ] && cpu_total=0
[ -z "$cpu_idle" ] && cpu_idle=0
mem_total=$(awk '/MemTotal:/{print $2}' /proc/meminfo)
mem_avail=$(awk '/MemAvailable:/{print $2}' /proc/meminfo)
[ -z "$mem_avail" ] && mem_avail=$(awk '/MemFree:/{print $2}' /proc/meminfo)
mem_cached=$(awk '/^Cached:/{print $2}' /proc/meminfo)
[ -z "$mem_cached" ] && mem_cached=0
mem_buffers=$(awk '/^Buffers:/{print $2}' /proc/meminfo)
[ -z "$mem_buffers" ] && mem_buffers=0
[ -z "$mem_total" ] && mem_total=0
[ -z "$mem_avail" ] && mem_avail=0
loadavg=$(cat /proc/loadavg 2>/dev/null | awk '{print $1,$2,$3}')
[ -z "$loadavg" ] && loadavg="0 0 0"
proc_count=$(ps -e | wc -l)
[ -z "$proc_count" ] && proc_count=0
proc_count=$((proc_count > 0 ? proc_count - 1 : 0))
cores=$(nproc || echo 1)
[ -z "$cores" ] && cores=1
ps -eo pid,ppid,user,stat,pcpu,pmem,comm,args --sort=-pcpu | tail -n +2 || true
echo "---SUMMARY---"
printf '{"cpu_total":%s,"cpu_idle":%s,"cores":%s,"proc_count":%s,"mem_total":%s,"mem_avail":%s,"mem_cached":%s,"mem_buffers":%s,"load1":%s,"load5":%s,"load15":%s}\n' \
  "$cpu_total" "$cpu_idle" "$cores" "$proc_count" \
  "$mem_total" "$mem_avail" "$mem_cached" "$mem_buffers" \
  $loadavg`

	out, err := session.Output(script)
	if err != nil {
		return
	}

	output := string(out)
	parts := strings.Split(output, "---SUMMARY---\n")
	procPart := strings.TrimSpace(parts[0])

	// Parse summary
	summary := map[string]interface{}{}
	if len(parts) > 1 {
		summaryJSON := strings.TrimSpace(parts[1])
		var rawSummary struct {
			CpuTotal   uint64  `json:"cpu_total"`
			CpuIdle    uint64  `json:"cpu_idle"`
			Cores      int     `json:"cores"`
			ProcCount  int     `json:"proc_count"`
			MemTotal   uint64  `json:"mem_total"`
			MemAvail   uint64  `json:"mem_avail"`
			MemCached  uint64  `json:"mem_cached"`
			MemBuffers uint64  `json:"mem_buffers"`
			Load1      float64 `json:"load1"`
			Load5      float64 `json:"load5"`
			Load15     float64 `json:"load15"`
		}
		if err := json.Unmarshal([]byte(summaryJSON), &rawSummary); err == nil {
			// Use dedicated process-tab counters — never touch performance state.
			cpuUsage := 0.0
			if s.state.hasProcPrev {
				if totalDiff, ok := uintDelta(rawSummary.CpuTotal, s.state.lastProcCpuTotal); ok && totalDiff > 0 {
					if idleDiff, ok := uintDelta(rawSummary.CpuIdle, s.state.lastProcCpuIdle); ok {
						cpuUsage = clampPct((float64(totalDiff) - float64(idleDiff)) / float64(totalDiff) * 100)
					}
				}
			}

			memTotalGB := float64(rawSummary.MemTotal) / 1024 / 1024
			memUsedGB := float64(rawSummary.MemTotal-rawSummary.MemAvail) / 1024 / 1024
			memFreeGB := float64(rawSummary.MemAvail) / 1024 / 1024
			memUsage := 0.0
			if rawSummary.MemTotal > 0 {
				memUsage = float64(rawSummary.MemTotal-rawSummary.MemAvail) / float64(rawSummary.MemTotal) * 100
			}

			summary["cpu"] = map[string]interface{}{
				"usage":     roundFloat(cpuUsage, 1),
				"cores":     rawSummary.Cores,
				"processes": rawSummary.ProcCount,
				"load1":     roundFloat(rawSummary.Load1, 2),
				"load5":     roundFloat(rawSummary.Load5, 2),
				"load15":    roundFloat(rawSummary.Load15, 2),
			}
			summary["memory"] = map[string]interface{}{
				"total":   roundFloat(memTotalGB, 2),
				"used":    roundFloat(memUsedGB, 2),
				"free":    roundFloat(memFreeGB, 2),
				"usage":   roundFloat(memUsage, 1),
				"cached":  roundFloat(float64(rawSummary.MemCached)/1024/1024, 2),
				"buffers": roundFloat(float64(rawSummary.MemBuffers)/1024/1024, 2),
			}

			s.state.lastProcCpuTotal = rawSummary.CpuTotal
			s.state.lastProcCpuIdle = rawSummary.CpuIdle
			s.state.hasProcPrev = true
		} else {
			log.Writef("monitor %s process summary unmarshal failed: %v; summary: %.200s", s.ID(), err, summaryJSON)
		}
	}

	// Parse processes
	processes := parseProcessRows(procPart)

	payload := map[string]interface{}{
		"type":      "processes",
		"processes": processes,
	}
	if len(summary) > 0 {
		payload["summary"] = summary
	}

	jsonData, _ := json.Marshal(payload)
	s.emitData(jsonData)
}

// parseProcessRows parses the body of a `ps -eo pid,ppid,user,stat,pcpu,pmem,comm,args`
// listing (header already stripped) into the map shape used by the processes
// payload.
func parseProcessRows(out string) []map[string]interface{} {
	rows := []map[string]interface{}{}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		f := strings.Fields(line)
		if len(f) < 8 {
			continue
		}
		pid, _ := strconv.Atoi(f[0])
		ppid, _ := strconv.Atoi(f[1])
		cpu, _ := strconv.ParseFloat(f[4], 64)
		mem, _ := strconv.ParseFloat(f[5], 64)
		rows = append(rows, map[string]interface{}{
			"pid":   pid,
			"ppid":  ppid,
			"user":  f[2],
			"state": f[3],
			"cpu":   cpu,
			"mem":   mem,
			"name":  f[6],
			"cmd":   strings.Join(f[7:], " "),
		})
	}
	return rows
}

func (s *MonitorSession) GetProcessDetailPosix(pid int) (map[string]interface{}, error) {
	session, err := s.client.NewSession()
	if err != nil {
		return nil, err
	}
	defer session.Close()

	script := fmt.Sprintf(`exec 2>/dev/null
PID=%d

# Basic info from status
cat /proc/$PID/status 2>/dev/null | grep -E '^(Pid|PPid|Name|State|Threads|VmRSS|VmSize|VmPeak|VmData|VmStk|VmExe|VmLib|voluntary_ctxt_switches|nonvoluntary_ctxt_switches):' || true
echo "---EXE---"
readlink -f /proc/$PID/exe 2>/dev/null || echo '-'
echo "---CWD---"
readlink -f /proc/$PID/cwd 2>/dev/null || echo '-'
echo "---CMDLINE---"
cat /proc/$PID/cmdline 2>/dev/null | tr '\0' ' '
echo "---FD---"
total=0; files=0; sockets=0; pipes=0; anons=0; devs=0; others=0
for fd in /proc/$PID/fd/[0-9]*; do
    [ -L "$fd" ] || continue
    target=$(readlink "$fd" 2>/dev/null)
    total=$((total + 1))
    case "$target" in
        socket:*) sockets=$((sockets + 1)) ;;
        pipe:*) pipes=$((pipes + 1)) ;;
        anon_inode:*) anons=$((anons + 1)) ;;
        /dev/*) devs=$((devs + 1)) ;;
        /*) files=$((files + 1)) ;;
        *) others=$((others + 1)) ;;
    esac
done
printf '{"total":%%d,"files":%%d,"sockets":%%d,"pipes":%%d,"anons":%%d,"devs":%%d,"others":%%d}\n' $total $files $sockets $pipes $anons $devs $others
echo "---IO---"
cat /proc/$PID/io 2>/dev/null | grep -E '^(rchar|wchar|syscr|syscw|read_bytes|write_bytes):' || true
echo "---CPU---"
awk '{print $14+$15}' /proc/$PID/stat 2>/dev/null || echo '0'
echo "---STARTTIME---"
start_epoch=$(stat -c %%Y /proc/$PID 2>/dev/null)
date -d "@$start_epoch" "+%%Y-%%m-%%d %%H:%%M:%%S" 2>/dev/null || echo '-'`, pid)

	out, err := session.Output(script)
	if err != nil {
		return nil, fmt.Errorf("query process detail: %w", err)
	}

	output := string(out)
	sections := strings.Split(output, "---EXE---\n")
	statusPart := strings.TrimSpace(sections[0])
	rest := ""
	if len(sections) > 1 {
		rest = sections[1]
	}

	result := map[string]interface{}{
		"pid": pid,
	}

	// Parse status
	for _, line := range strings.Split(statusPart, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, ":", 2)
		if len(parts) != 2 {
			continue
		}
		key := strings.TrimSpace(parts[0])
		val := strings.TrimSpace(parts[1])
		switch key {
		case "Pid":
			result["pid"], _ = strconv.Atoi(val)
		case "PPid":
			result["ppid"], _ = strconv.Atoi(val)
		case "Name":
			result["name"] = val
		case "State":
			result["state"] = val
		case "Threads":
			result["threads"], _ = strconv.Atoi(val)
		case "VmRSS":
			result["vmRss"] = val
		case "VmSize":
			result["vmSize"] = val
		case "VmPeak":
			result["vmPeak"] = val
		case "VmData":
			result["vmData"] = val
		case "VmStk":
			result["vmStk"] = val
		case "VmExe":
			result["vmExe"] = val
		case "VmLib":
			result["vmLib"] = val
		case "voluntary_ctxt_switches":
			result["voluntaryCtxSwitches"], _ = strconv.Atoi(val)
		case "nonvoluntary_ctxt_switches":
			result["nonvoluntaryCtxSwitches"], _ = strconv.Atoi(val)
		}
	}

	// Parse rest sections
	if rest != "" {
		sections2 := strings.Split(rest, "---CWD---\n")
		result["exe"] = strings.TrimSpace(strings.Split(sections2[0], "---CMDLINE---")[0])

		if len(sections2) > 1 {
			sections3 := strings.Split(sections2[1], "---CMDLINE---\n")
			result["cwd"] = strings.TrimSpace(sections3[0])

			if len(sections3) > 1 {
				sections4 := strings.Split(sections3[1], "---FD---\n")
				result["cmdline"] = strings.TrimSpace(sections4[0])

				if len(sections4) > 1 {
					sections5 := strings.Split(sections4[1], "---IO---\n")
					fdJSON := strings.TrimSpace(sections5[0])
					var fdStats map[string]interface{}
					_ = json.Unmarshal([]byte(fdJSON), &fdStats)
					result["fd"] = fdStats

					if len(sections5) > 1 {
						sections6 := strings.Split(sections5[1], "---CPU---\n")
						ioPart := strings.TrimSpace(sections6[0])
						io := map[string]interface{}{}
						for _, line := range strings.Split(ioPart, "\n") {
							line = strings.TrimSpace(line)
							if line == "" {
								continue
							}
							parts := strings.SplitN(line, ":", 2)
							if len(parts) == 2 {
								io[strings.TrimSpace(parts[0])], _ = strconv.ParseUint(strings.TrimSpace(parts[1]), 10, 64)
							}
						}
						result["io"] = io

						if len(sections6) > 1 {
							sections7 := strings.Split(sections6[1], "---STARTTIME---\n")
							cpuTicksStr := strings.TrimSpace(sections7[0])
							result["cpuTicks"], _ = strconv.ParseUint(cpuTicksStr, 10, 64)

							if len(sections7) > 1 {
								result["startTime"] = strings.TrimSpace(sections7[1])
							}
						}
					}
				}
			}
		}
	}

	return result, nil
}

func (s *MonitorSession) KillProcessPosix(pid int, signal string) error {
	session, err := s.client.NewSession()
	if err != nil {
		return err
	}
	defer session.Close()

	var cmd string
	switch signal {
	case "KILL":
		cmd = fmt.Sprintf("kill -9 %d", pid)
	case "TERM":
		cmd = fmt.Sprintf("kill -15 %d", pid)
	case "HUP":
		cmd = fmt.Sprintf("kill -1 %d", pid)
	case "INT":
		cmd = fmt.Sprintf("kill -2 %d", pid)
	default:
		cmd = fmt.Sprintf("kill %d", pid)
	}

	return session.Run(cmd)
}

// parsePortProcess converts ss output like users:(("nginx",pid=1001,fd=6),("nginx",pid=1002,fd=6))
// into "1001/nginx, 1002/nginx"
func parsePortProcess(raw string) string {
	if raw == "" || raw == "-" {
		return "-"
	}
	// Match "name",pid=123
	re := regexp.MustCompile(`"([^"]+)",pid=(\d+)`)
	matches := re.FindAllStringSubmatch(raw, -1)
	if len(matches) == 0 {
		return raw
	}
	seen := map[string]bool{}
	var parts []string
	for _, m := range matches {
		if len(m) < 3 {
			continue
		}
		name := m[1]
		pid := m[2]
		key := pid + "/" + name
		if !seen[key] {
			seen[key] = true
			parts = append(parts, pid+"/"+name)
		}
	}
	if len(parts) == 0 {
		return raw
	}
	return strings.Join(parts, ", ")
}

// collectMounts recursively gathers all unique non-empty mountpoints from lsblk JSON devices.
func collectMounts(devs []map[string]interface{}) []string {
	seen := map[string]bool{}
	var mounts []string
	var walk func([]map[string]interface{})
	walk = func(ds []map[string]interface{}) {
		for _, dev := range ds {
			if mp, ok := dev["mountpoint"].(string); ok && mp != "" && !seen[mp] {
				seen[mp] = true
				mounts = append(mounts, mp)
			}
			if children, ok := dev["children"].([]interface{}); ok {
				childMaps := make([]map[string]interface{}, 0, len(children))
				for _, c := range children {
					if cm, ok := c.(map[string]interface{}); ok {
						childMaps = append(childMaps, cm)
					}
				}
				walk(childMaps)
			}
		}
	}
	walk(devs)
	return mounts
}

func (s *MonitorSession) GetPortsPosix() ([]PortInfo, error) {
	session, err := s.client.NewSession()
	if err != nil {
		return nil, err
	}
	defer session.Close()

	script := `exec 2>/dev/null
if command -v ss >/dev/null 2>&1; then
    ss -tulnp | tail -n +2
else
    netstat -tulnp 2>/dev/null | tail -n +2
fi`
	out, err := session.Output(script)
	if err != nil {
		return nil, err
	}

	var ports []PortInfo
	lines := strings.Split(string(out), "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 4 {
			continue
		}
		var protocol, localAddr, state, process string
		if fields[0] == "tcp" || fields[0] == "udp" || fields[0] == "tcp6" || fields[0] == "udp6" {
			protocol = fields[0]
			state = fields[1]
			if len(fields) >= 6 {
				localAddr = fields[4]
				if len(fields) >= 7 {
					process = parsePortProcess(fields[6])
				}
			}
		} else {
			state = fields[0]
			if len(fields) >= 4 {
				localAddr = fields[3]
			}
			if len(fields) >= 5 {
				processField := fields[len(fields)-1]
				if idx := strings.Index(processField, `"`); idx >= 0 {
					endIdx := strings.Index(processField[idx+1:], `"`)
					if endIdx >= 0 {
						process = processField[idx+1 : idx+1+endIdx]
					}
				} else {
					process = processField
				}
			}
			// Infer protocol from state and address
			isUDP := state == "UNCONN"
			if strings.Contains(localAddr, ":") && !strings.Contains(localAddr, ".") && !strings.HasPrefix(localAddr, "[::]") {
				if isUDP {
					protocol = "udp6"
				} else {
					protocol = "tcp6"
				}
			} else if strings.HasPrefix(localAddr, "[::]") {
				if isUDP {
					protocol = "udp6"
				} else {
					protocol = "tcp6"
				}
			} else {
				if isUDP {
					protocol = "udp"
				} else {
					protocol = "tcp"
				}
			}
		}
		if localAddr == "" {
			continue
		}
		ports = append(ports, PortInfo{
			Protocol:  protocol,
			LocalAddr: localAddr,
			State:     state,
			Process:   process,
		})
	}
	return ports, nil
}

// parseLsblkPairsDisks parses the flat KEY="value" output of `lsblk -P`, used
// on old lsblk releases that lack -J/--json (e.g. CentOS 7). Unlike the plain
// column view, every field keeps its key, so a multi-word MODEL or an empty
// MOUNTPOINT can no longer nudge a neighbouring token into the mount-point
// column (which previously surfaced "QEMU"/"1" as fake mounts for sr0/vda/vdc).
// Returns nil when the output is not in pairs form (ancient lsblk fell back to
// plain columns); the caller then retries with column parsing.
func parseLsblkPairsDisks(out string, mountUsage map[string]dfEntry) []DiskInfo {
	var disks []DiskInfo
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		matches := lsblkPairRe.FindAllStringSubmatch(line, -1)
		if len(matches) == 0 {
			return nil
		}
		col := make(map[string]string, len(matches))
		for _, m := range matches {
			if len(m) == 3 {
				// Trim the key: `[^=]+` also captures the space separating pairs,
				// so a later key like " TYPE" must be reduced to "TYPE".
				col[strings.TrimSpace(m[1])] = m[2]
			}
		}
		name := col["NAME"]
		if name == "" {
			continue
		}
		sizeBytes, _ := strconv.ParseUint(col["SIZE"], 10, 64)
		media := "-"
		switch col["TYPE"] {
		case "rom":
			media = "ROM"
		default:
			if col["ROTA"] == "1" {
				media = "HDD"
			} else if col["ROTA"] == "0" {
				media = "SSD"
			}
		}
		disk := DiskInfo{
			Name:       name,
			Type:       col["TYPE"],
			Size:       formatBytes(sizeBytes),
			Model:      strings.TrimSpace(col["MODEL"]),
			MountPoint: col["MOUNTPOINT"],
			Media:      media,
		}
		if mp := disk.MountPoint; mp != "" {
			if u, ok := mountUsage[mp]; ok {
				disk.Used = u.Used
				disk.Total = u.Total
				disk.Usage = u.Usage
			}
		}
		disks = append(disks, disk)
	}
	return disks
}

// lsblkPairRe matches one KEY="value" pair in lsblk -P output. The value may
// contain spaces (e.g. a multi-word MODEL) and escaped quotes, which is exactly
// the case -P exists to keep unambiguous.
var lsblkPairRe = regexp.MustCompile(`([^=]+)="((?:[^"\\]|\\.)*)"`)

// parseAddrText parses the legacy `ip addr show` text output (no -j) into an
// ifname -> [ip...] map, matching the shape of `ip -j addr show`. Interface
// headers start at column 0; inet/inet6 lines are indented, so indentation is
// used to attach each address to its interface. Used only when the JSON
// address output is unavailable.
func parseAddrText(out string) map[string][]string {
	addrMap := map[string][]string{}
	cur := ""
	for _, line := range strings.Split(out, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if !strings.HasPrefix(line, " ") && !strings.HasPrefix(line, "\t") {
			// Interface header, e.g. "2: eth0: <BROADCAST,MULTICAST,UP,...>"
			parts := strings.SplitN(trimmed, ":", 3)
			if len(parts) >= 2 {
				cur = strings.TrimSpace(parts[1])
			}
			continue
		}
		if cur == "" {
			continue
		}
		f := strings.Fields(trimmed)
		if len(f) >= 2 && (strings.HasPrefix(trimmed, "inet ") || strings.HasPrefix(trimmed, "inet6 ")) {
			// f[1] is "addr/prefix"; strip the prefix to match the JSON "local" field.
			ip := strings.SplitN(f[1], "/", 2)[0]
			addrMap[cur] = append(addrMap[cur], ip)
		}
	}
	return addrMap
}

func (s *MonitorSession) GetDisksPosix() ([]DiskInfo, error) {
	// Run lsblk and df in a single shell script to avoid extra SSH round-trips.
	// Both get a hard timeout so a stale NFS mount (where df blocks forever)
	// cannot wedge the whole call. df runs without args and therefore reports
	// every mounted filesystem, which is exactly what the full disk list wants.
	session, err := s.client.NewSession()
	if err != nil {
		return nil, err
	}
	script := `timeout 10 lsblk -J -b -o NAME,SIZE,TYPE,MOUNTPOINT,MODEL,ROTA,FSTYPE,UUID,VENDOR 2>/dev/null
echo "__SPLIT__"
timeout 10 df -hTP 2>/dev/null || timeout 10 df -hT 2>/dev/null || timeout 10 df -h 2>/dev/null || true`
	out, err := session.Output(script)
	session.Close()

	parts := strings.Split(string(out), "__SPLIT__")
	var jsonOut, dfOut []byte
	if len(parts) > 0 {
		jsonOut = []byte(strings.TrimSpace(parts[0]))
	}
	if len(parts) > 1 {
		dfOut = []byte(strings.TrimSpace(parts[1]))
	}

	dfRows := parseDfOutput(string(dfOut))
	mountUsage := map[string]dfEntry{}
	dfByDev := map[string]dfEntry{}
	for _, r := range dfRows {
		mountUsage[r.Mount] = r
		devName := r.Spec
		if idx := strings.LastIndex(devName, "/"); idx >= 0 {
			devName = devName[idx+1:]
		}
		dfByDev[devName] = r
	}

	var disks []DiskInfo

	// Parse JSON output
	var lsblkJSON struct {
		BlockDevices []map[string]interface{} `json:"blockdevices"`
	}
	if err == nil && json.Unmarshal(jsonOut, &lsblkJSON) == nil {
		var walk func(devs []map[string]interface{}, depth int)
		walk = func(devs []map[string]interface{}, depth int) {
			for _, dev := range devs {
				name, _ := dev["name"].(string)
				devType, _ := dev["type"].(string)

				var sizeBytes uint64
				switch s := dev["size"].(type) {
				case float64:
					sizeBytes = uint64(s)
				case string:
					sizeBytes, _ = strconv.ParseUint(s, 10, 64)
				}

				var mount string
				switch mp := dev["mountpoint"].(type) {
				case string:
					if mp != "" {
						mount = mp
					}
				}

				var model string
				switch m := dev["model"].(type) {
				case string:
					if m != "" {
						model = m
					}
				}

				media := "-"
				if devType == "rom" {
					media = "ROM"
				} else {
					switch r := dev["rota"].(type) {
					case bool:
						if r {
							media = "HDD"
						} else {
							media = "SSD"
						}
					case string:
						if r == "1" || r == "true" {
							media = "HDD"
						} else if r == "0" || r == "false" {
							media = "SSD"
						}
					case float64:
						if r != 0 {
							media = "HDD"
						} else {
							media = "SSD"
						}
					}
				}

				var fsType, uuid, vendor string
				if v, ok := dev["fstype"].(string); ok && v != "" {
					fsType = v
				}
				if v, ok := dev["uuid"].(string); ok && v != "" {
					uuid = v
				}
				if v, ok := dev["vendor"].(string); ok && v != "" {
					vendor = v
				}

				disk := DiskInfo{
					Name:   strings.Repeat("  ", depth) + name,
					Type:   devType,
					Size:   formatBytes(sizeBytes),
					Media:  media,
					FSType: fsType,
					UUID:   uuid,
					Vendor: vendor,
					Model:  model,
				}
				// Prefer df (authoritative) for mount point + usage: lsblk JSON can
				// leave mountpoint empty for filesystems mounted directly on a disk.
				if d, ok := dfByDev[name]; ok {
					disk.MountPoint = d.Mount
					disk.Used = d.Used
					disk.Total = d.Total
					disk.Usage = d.Usage
				} else if mount != "" {
					disk.MountPoint = mount
					disk.Used = mountUsage[mount].Used
					disk.Total = mountUsage[mount].Total
					disk.Usage = mountUsage[mount].Usage
				}
				disks = append(disks, disk)

				if children, ok := dev["children"].([]interface{}); ok {
					childMaps := make([]map[string]interface{}, 0, len(children))
					for _, c := range children {
						if cm, ok := c.(map[string]interface{}); ok {
							childMaps = append(childMaps, cm)
						}
					}
					walk(childMaps, depth+1)
				}
			}
		}
		walk(lsblkJSON.BlockDevices, 0)
		return appendDfOnlyDisks(disks, dfRows), nil
	}

	// Fallback to text parsing
	session2, err := s.client.NewSession()
	if err != nil {
		return nil, err
	}
	defer session2.Close()
	out2, err := session2.Output(`timeout 10 lsblk -P -b -o NAME,SIZE,TYPE,MOUNTPOINT,MODEL,ROTA 2>/dev/null || timeout 10 lsblk -P -o NAME,SIZE,TYPE,MOUNTPOINT,MODEL,ROTA 2>/dev/null || timeout 10 lsblk -b -o NAME,SIZE,TYPE,MOUNTPOINT,MODEL,ROTA 2>/dev/null || timeout 10 lsblk -o NAME,SIZE,TYPE,MOUNTPOINT,MODEL,ROTA 2>/dev/null`)
	if err != nil {
		return nil, err
	}

	// Old lsblk (<2.30) can't emit JSON, so prefer the stable -P pairs form.
	// The column loop below is only a last resort for pre-2.22 lsblk without -P.
	if flat := parseLsblkPairsDisks(string(out2), mountUsage); len(flat) > 0 {
		return appendDfOnlyDisks(flat, dfRows), nil
	}

	lines := strings.Split(string(out2), "\n")
	var headers []string
	for i, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if i == 0 {
			headers = fields
			continue
		}
		rawName := fields[0]
		depth := 0
		trimmedName := rawName
		for strings.HasPrefix(trimmedName, "|") || strings.HasPrefix(trimmedName, "-") || strings.HasPrefix(trimmedName, "\\") || strings.HasPrefix(trimmedName, " ") {
			if strings.HasPrefix(trimmedName, " ") {
				trimmedName = strings.TrimPrefix(trimmedName, " ")
			} else {
				trimmedName = trimmedName[1:]
				if strings.HasPrefix(trimmedName, "-") {
					trimmedName = trimmedName[1:]
				}
			}
			depth++
		}
		if len(fields) > 0 {
			fields[0] = trimmedName
		}
		colMap := map[string]string{}
		for j, h := range headers {
			if j < len(fields) {
				colMap[h] = fields[j]
			} else {
				colMap[h] = ""
			}
		}
		sizeBytes, _ := strconv.ParseUint(colMap["SIZE"], 10, 64)
		sizeStr := formatBytes(sizeBytes)
		media := "-"
		if colMap["TYPE"] == "rom" {
			media = "ROM"
		} else if colMap["ROTA"] == "1" {
			media = "HDD"
		} else if colMap["ROTA"] == "0" {
			media = "SSD"
		}
		mount := colMap["MOUNTPOINT"]
		usage := mountUsage[mount]
		disk := DiskInfo{
			Name:       strings.Repeat("  ", depth) + colMap["NAME"],
			Type:       colMap["TYPE"],
			Size:       sizeStr,
			Model:      colMap["MODEL"],
			MountPoint: mount,
			Media:      media,
		}
		if mount != "" {
			disk.Used = usage.Used
			disk.Total = usage.Total
			disk.Usage = usage.Usage
		}
		disks = append(disks, disk)
	}
	return appendDfOnlyDisks(disks, dfRows), nil
}

// appendDfOnlyDisks appends filesystems reported by df that no lsblk device
// row claimed (overlay roots in containers, NFS/CIFS mounts, tmpfs, bind
// mounts), so the disk list shows everything df sees. Rows whose mount point
// is already displayed on an lsblk node are skipped to avoid duplicates.
func appendDfOnlyDisks(disks []DiskInfo, rows []dfEntry) []DiskInfo {
	covered := map[string]bool{}
	for _, d := range disks {
		if d.MountPoint != "" {
			covered[d.MountPoint] = true
		}
	}
	for _, r := range rows {
		if r.Mount == "" || covered[r.Mount] {
			continue
		}
		covered[r.Mount] = true
		disks = append(disks, DiskInfo{
			Name:       r.Spec,
			Type:       r.FSType,
			Size:       r.Total,
			Total:      r.Total,
			Used:       r.Used,
			Usage:      r.Usage,
			MountPoint: r.Mount,
			FSType:     r.FSType,
		})
	}
	return disks
}

func (s *MonitorSession) GetNetworkCardsPosix() ([]NetCardInfo, error) {
	session, err := s.client.NewSession()
	if err != nil {
		return nil, err
	}
	defer session.Close()

	script := `exec 2>/dev/null
if ip -j link show >/dev/null 2>&1; then
    echo "---LINKJSON---"
    ip -j link show
else
    echo "---LINKTEXT---"
    ip link show
fi
echo "---ADDRJSON---"
ip -j addr show 2>/dev/null || echo "[]"
echo "---ADDRTEXT---"
ip addr show
echo "---BOND---"
for f in /proc/net/bonding/*; do
    [ -f "$f" ] || continue
    echo "---BONDNAME---$(basename "$f")"
    cat "$f"
done
echo "---SPEED---"
for iface in $(ls /sys/class/net/ 2>/dev/null); do
    val=$(cat /sys/class/net/$iface/speed 2>/dev/null || echo -1)
    echo "$iface $val"
done
echo "---KIND---"
for d in /sys/class/net/*; do
    iface=$(basename "$d")
    [ "$iface" = "lo" ] && continue
    is_virt=0
    readlink -f "$d" | grep -q '/devices/virtual/net/' && is_virt=1
    has_dev=0; [ -L "$d/device" ] && has_dev=1
    if [ "$is_virt" -eq 0 ] && [ "$has_dev" -eq 1 ]; then
        kind=Physical
    elif [ "$is_virt" -eq 1 ] && [ -d "$d/bridge" ]; then
        kind=Bridge
    elif [ -f "$d/bonding/mode" ]; then
        kind=Bond
    else
        kind=Virtual
    fi
    echo "$iface $kind"
done`

	out, err := session.Output(script)
	if err != nil {
		return nil, err
	}

	output := string(out)
	sections := strings.Split(output, "---LINKJSON---\n")
	if len(sections) == 1 {
		sections = strings.Split(output, "---LINKTEXT---\n")
	}
	if len(sections) < 2 {
		return []NetCardInfo{}, nil
	}

	linkPart := strings.TrimSpace(sections[1])
	rest := ""
	if idx := strings.Index(linkPart, "---ADDRJSON---"); idx >= 0 {
		rest = linkPart[idx:]
		linkPart = strings.TrimSpace(linkPart[:idx])
	}

	// Parse bond info
	bondMasters := map[string][]string{}
	bondSlaves := map[string]string{}
	if rest != "" {
		bondSections := strings.Split(rest, "---BOND---\n")
		if len(bondSections) > 1 {
			for _, bs := range strings.Split(bondSections[1], "---BONDNAME---") {
				bs = strings.TrimSpace(bs)
				if bs == "" {
					continue
				}
				lines := strings.SplitN(bs, "\n", 2)
				bondName := strings.TrimSpace(lines[0])
				var slaves []string
				if len(lines) > 1 {
					for _, line := range strings.Split(lines[1], "\n") {
						line = strings.TrimSpace(line)
						if strings.HasPrefix(line, "Slave Interface:") {
							slave := strings.TrimSpace(strings.TrimPrefix(line, "Slave Interface:"))
							slaves = append(slaves, slave)
							bondSlaves[slave] = bondName
						}
					}
				}
				bondMasters[bondName] = slaves
			}
		}
	}

	// Parse addresses. The ADDRJSON section carries `ip -j addr show`; on hosts
	// whose ip lacks -j (e.g. CentOS 7) the script echoes "[]" there, so we also
	// collect the ADDRTEXT section (`ip addr show`) and fall back to it.
	var addrData []map[string]interface{}
	var addrTextPart string
	if rest != "" {
		addrSections := strings.Split(rest, "---ADDRJSON---\n")
		if len(addrSections) > 1 {
			addrPart := strings.TrimSpace(addrSections[1])
			if idx := strings.Index(addrPart, "---ADDRTEXT---"); idx >= 0 {
				addrTextPart = addrPart[idx+len("---ADDRTEXT---"):]
				if idx2 := strings.Index(addrTextPart, "---BOND---"); idx2 >= 0 {
					addrTextPart = strings.TrimSpace(addrTextPart[:idx2])
				}
				addrPart = strings.TrimSpace(addrPart[:idx])
			} else if idx := strings.Index(addrPart, "---BOND---"); idx >= 0 {
				addrPart = strings.TrimSpace(addrPart[:idx])
			}
			_ = json.Unmarshal([]byte(addrPart), &addrData)
		}
	}
	addrMap := map[string][]string{}
	for _, iface := range addrData {
		ifName, _ := iface["ifname"].(string)
		if ifName == "" {
			continue
		}
		addrs, _ := iface["addr_info"].([]interface{})
		for _, a := range addrs {
			ai, _ := a.(map[string]interface{})
			if ai == nil {
				continue
			}
			ip, _ := ai["local"].(string)
			if ip != "" {
				addrMap[ifName] = append(addrMap[ifName], ip)
			}
		}
	}
	if len(addrMap) == 0 && addrTextPart != "" {
		addrMap = parseAddrText(addrTextPart)
	}

	// Parse speed info
	speedMap := map[string]int{}
	if rest != "" {
		if idx := strings.Index(rest, "---SPEED---"); idx >= 0 {
			for _, line := range strings.Split(strings.TrimSpace(rest[idx+11:]), "\n") {
				fields := strings.Fields(line)
				if len(fields) == 2 {
					if val, err := strconv.Atoi(fields[1]); err == nil {
						speedMap[fields[0]] = val
					}
				}
			}
		}
	}

	// Parse kind info
	kindMap := map[string]string{}
	if rest != "" {
		if idx := strings.Index(rest, "---KIND---"); idx >= 0 {
			for _, line := range strings.Split(strings.TrimSpace(rest[idx+10:]), "\n") {
				fields := strings.Fields(line)
				if len(fields) == 2 {
					kindMap[fields[0]] = fields[1]
				}
			}
		}
	}

	// Parse link info
	var cards []NetCardInfo
	if strings.HasPrefix(linkPart, "[") {
		var linkData []map[string]interface{}
		if err := json.Unmarshal([]byte(linkPart), &linkData); err == nil {
			for _, iface := range linkData {
				name, _ := iface["ifname"].(string)
				if name == "" {
					continue
				}
				state, _ := iface["operstate"].(string)
				mac, _ := iface["address"].(string)
				linkType, _ := iface["link_type"].(string)
				speed := "-"
				if speedVal, ok := speedMap[name]; ok && speedVal > 0 {
					speed = fmt.Sprintf("%d Mbps", speedVal)
				}
				ifType := kindMap[name]
				if ifType == "" {
					if linkType == "loopback" {
						ifType = "Loopback"
					} else {
						ifType = "Virtual"
					}
				}
				card := NetCardInfo{
					Name:       name,
					State:      state,
					MAC:        mac,
					Speed:      speed,
					Type:       ifType,
					BondMaster: bondSlaves[name],
					BondSlaves: bondMasters[name],
					IPAddrs:    addrMap[name],
				}
				cards = append(cards, card)
			}
		}
	} else {
		// Text format fallback. Detail lines are indented, headers are not, so the
		// leading-whitespace test must run against the raw line BEFORE trimming;
		// otherwise an indented `link/ether`/`inet` detail line is trimmed flat and
		// misparsed as a brand-new interface header (producing junk cards on the
		// old `ip` output that CentOS 7 emits).
		var currentCard *NetCardInfo
		for _, line := range strings.Split(linkPart, "\n") {
			isDetail := strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t")
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			if !isDetail {
				if currentCard != nil {
					cards = append(cards, *currentCard)
				}
				parts := strings.SplitN(line, ":", 3)
				if len(parts) >= 2 {
					name := strings.TrimSpace(parts[1])
					ifType := kindMap[name]
					if ifType == "" {
						if strings.Contains(line, "loopback") {
							ifType = "Loopback"
						} else {
							ifType = "Virtual"
						}
					}
					currentCard = &NetCardInfo{
						Name:    name,
						State:   "UNKNOWN",
						Speed:   "-",
						Type:    ifType,
						IPAddrs: addrMap[name],
					}
					if len(parts) >= 3 && strings.Contains(parts[2], "UP") {
						currentCard.State = "UP"
					}
					currentCard.BondMaster = bondSlaves[name]
					currentCard.BondSlaves = bondMasters[name]
				}
			} else if currentCard != nil {
				if strings.Contains(line, "link/ether") {
					fields := strings.Fields(line)
					if len(fields) >= 2 {
						currentCard.MAC = fields[1]
					}
				}
				if strings.Contains(line, "state ") {
					stateIdx := strings.Index(line, "state ")
					if stateIdx >= 0 {
						stateVal := strings.Fields(line[stateIdx+6:])
						if len(stateVal) > 0 {
							currentCard.State = strings.ToUpper(stateVal[0])
						}
					}
				}
			}
		}
		if currentCard != nil {
			cards = append(cards, *currentCard)
		}
	}
	return cards, nil
}

// unitLineRe splits one `systemctl list-units --no-legend` row into
// UNIT LOAD ACTIVE SUB and a DESCRIPTION that may contain spaces or be empty.
var unitLineRe = regexp.MustCompile(`^(\S+)\s+(\S+)\s+(\S+)\s+(\S+)\s*(.*)$`)

// parseSystemctlUnits parses `systemctl list-units --type=service --all
// --no-legend --no-pager` output.
func parseSystemctlUnits(out string) []ServiceInfo {
	var services []ServiceInfo
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimRight(line, " \t\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		m := unitLineRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		services = append(services, ServiceInfo{
			Name:        m[1],
			Load:        m[2],
			Active:      m[3],
			Sub:         m[4],
			Description: m[5],
		})
	}
	return services
}

// parseSystemctlUnitFiles parses `systemctl list-unit-files --no-legend`
// output into a unit -> state map. The trailing VENDOR-PRESET column present
// on newer systemd is ignored.
func parseSystemctlUnitFiles(out string) map[string]string {
	states := map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) < 2 {
			continue
		}
		states[fields[0]] = fields[1]
	}
	return states
}

// parseLspciMm parses `lspci -mm` output:
// slot "class" "vendor" "device" [-rNN] ["subvendor" "subdevice"]
func parseLspciMm(out string) []DeviceInfo {
	var devices []DeviceInfo
	revRe := regexp.MustCompile(`-r(\S+)`)
	quotedRe := regexp.MustCompile(`"([^"]*)"`)
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimRight(line, " \t\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		slot := line
		if i := strings.IndexAny(slot, " \t"); i >= 0 {
			slot = slot[:i]
		}
		q := quotedRe.FindAllStringSubmatch(line, -1)
		if len(q) < 3 {
			continue
		}
		rev := ""
		if m := revRe.FindStringSubmatch(line); m != nil {
			rev = m[1]
		}
		devices = append(devices, DeviceInfo{
			Category: deviceCategory(q[0][1]),
			ID:       slot,
			Class:    q[0][1],
			Vendor:   q[1][1],
			Product:  q[2][1],
			Rev:      rev,
		})
	}
	return devices
}

// parseLspciText parses plain `lspci` output:
// slot Class: Vendor Device... (rev NN). Used when -mm is unavailable.
func parseLspciText(out string) []DeviceInfo {
	var devices []DeviceInfo
	revRe := regexp.MustCompile(`\(rev ([^)]+)\)`)
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimRight(line, " \t\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		slot := line
		if i := strings.IndexAny(slot, " \t"); i >= 0 {
			slot = slot[:i]
		}
		rest := strings.TrimSpace(strings.TrimPrefix(line, slot))
		head, tail, found := strings.Cut(rest, ": ")
		if !found {
			continue
		}
		rev := ""
		if m := revRe.FindStringSubmatch(tail); m != nil {
			rev = m[1]
		}
		tail = strings.TrimSpace(revRe.ReplaceAllString(tail, ""))
		vendor, device, _ := strings.Cut(tail, " ")
		devices = append(devices, DeviceInfo{
			Category: deviceCategory(strings.TrimSpace(head)),
			ID:       slot,
			Class:    strings.TrimSpace(head),
			Vendor:   vendor,
			Product:  strings.TrimSpace(device),
			Rev:      rev,
		})
	}
	return devices
}

// deviceCategory maps a device class (lshw class or lspci class text) to a
// display grouping key. Keyword order matters: storage keywords are checked
// first so "Non-Volatile memory controller" lands in storage, not memory.
func deviceCategory(cls string) string {
	c := strings.ToLower(cls)
	switch {
	case strings.Contains(c, "disk"), strings.Contains(c, "storage"),
		strings.Contains(c, "volume"), strings.Contains(c, "tape"),
		strings.Contains(c, "sata"), strings.Contains(c, "nvme"),
		strings.Contains(c, "non-volatile"), strings.Contains(c, "sas"),
		strings.Contains(c, "scsi"), strings.Contains(c, "ide"):
		return "storage"
	case strings.Contains(c, "memory"), strings.Contains(c, "dimm"), strings.Contains(c, "ram"):
		return "memory"
	case strings.Contains(c, "network"), strings.Contains(c, "ethernet"),
		strings.Contains(c, "wireless"), strings.Contains(c, "wifi"),
		strings.Contains(c, "modem"), strings.Contains(c, "fibre"),
		strings.Contains(c, "communicat"):
		return "network"
	case strings.Contains(c, "display"), strings.Contains(c, "vga"),
		strings.Contains(c, "3d"), strings.Contains(c, "audio"),
		strings.Contains(c, "multimedia"), strings.Contains(c, "sound"):
		return "display"
	case strings.Contains(c, "processor"), strings.Contains(c, "cpu"):
		return "processor"
	case strings.Contains(c, "bridge"), strings.Contains(c, "bus"),
		strings.Contains(c, "usb"):
		return "bus"
	default:
		return "other"
	}
}

// parseLshwDevices flattens the full `lshw -json` hardware tree into one
// device table, in tree order, without filtering by bus type. Every node
// becomes a row: businfo (or logical name / id) as ID, description as class,
// plus vendor/product/driver/serial/capacity/revision when present. Capacity
// is only formatted as bytes for classes whose size is measured in bytes
// (disk/memory/volume); for other classes lshw "size" has other units (Hz
// for processors, and so on). Returns nil when the output is not valid JSON
// so the caller can fall back to lspci.
func parseLshwDevices(out string) []DeviceInfo {
	trimmed := strings.TrimSpace(out)
	if trimmed == "" || trimmed[0] != '{' {
		return nil
	}
	var root map[string]interface{}
	if err := json.Unmarshal([]byte(trimmed), &root); err != nil {
		return nil
	}
	var devices []DeviceInfo
	var walk func(node map[string]interface{})
	walk = func(node map[string]interface{}) {
		dev := DeviceInfo{}
		cls, _ := node["class"].(string)
		dev.Category = deviceCategory(cls)
		if cls == "disk" || cls == "volume" {
			// Disks read better by device name: nvme0n1, /dev/sda.
			if ln := lshwFirstLogical(node); ln != "" {
				dev.ID = ln
			} else if bi, ok := node["businfo"].(string); ok {
				dev.ID = bi
			}
		} else if bi, ok := node["businfo"].(string); ok && bi != "" {
			dev.ID = bi
		} else if ln := lshwFirstLogical(node); ln != "" {
			dev.ID = ln
		} else if id, ok := node["id"].(string); ok {
			dev.ID = id
		}
		if desc, ok := node["description"].(string); ok && desc != "" {
			dev.Class = desc
		} else if c, ok := node["class"].(string); ok {
			dev.Class = c
		}
		if v, ok := node["vendor"].(string); ok {
			dev.Vendor = v
		}
		if p, ok := node["product"].(string); ok {
			dev.Product = p
		}
		if s, ok := node["serial"].(string); ok {
			dev.Serial = s
		}
		if ver, ok := node["version"].(string); ok {
			dev.Rev = ver
		}
		if cfg, ok := node["configuration"].(map[string]interface{}); ok {
			if drv, ok := cfg["driver"].(string); ok {
				dev.Driver = drv
			}
		}
		if size, ok := node["size"].(float64); ok && size > 0 {
			switch node["class"] {
			case "disk", "memory", "volume":
				dev.Capacity = formatBytes(uint64(size))
			}
		}
		devices = append(devices, dev)
		if children, ok := node["children"].([]interface{}); ok {
			for _, c := range children {
				if cm, ok := c.(map[string]interface{}); ok {
					walk(cm)
				}
			}
		}
	}
	walk(root)
	return devices
}

// lshwFirstLogical returns the first logical name of a node (lshw emits
// "logicalname" as a string or an array of strings).
func lshwFirstLogical(node map[string]interface{}) string {
	switch ln := node["logicalname"].(type) {
	case string:
		return ln
	case []interface{}:
		if len(ln) > 0 {
			if s, ok := ln[0].(string); ok {
				return s
			}
		}
	}
	return ""
}

// parseIpmitoolSensors parses `ipmitool sensor list` output. Each line is
// pipe-separated: Name | Value | Units | Status | States | thresholds...
func parseIpmitoolSensors(out string) []SensorInfo {
	var sensors []SensorInfo
	for _, line := range strings.Split(out, "\n") {
		if strings.TrimSpace(line) == "" || !strings.Contains(line, "|") {
			continue
		}
		parts := strings.Split(line, "|")
		if len(parts) < 4 {
			continue
		}
		sensors = append(sensors, SensorInfo{
			Name:   strings.TrimSpace(parts[0]),
			Value:  strings.TrimSpace(parts[1]),
			Unit:   strings.TrimSpace(parts[2]),
			Status: strings.TrimSpace(parts[3]),
			Source: "ipmi",
		})
	}
	return sensors
}

// parseIpmiFru parses `ipmitool fru print` output key/value pairs, picking
// the product identity fields (falling back to the board fields). Returns
// nil when nothing matches.
func parseIpmiFru(out string) *FruInfo {
	var pProd, pMan, pSer, pPart, bProd, bMan, bSer, bPart string
	for _, line := range strings.Split(out, "\n") {
		key, value, found := strings.Cut(line, ":")
		if !found {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		switch key {
		case "Product Name":
			pProd = value
		case "Product Manufacturer":
			pMan = value
		case "Product Serial":
			pSer = value
		case "Product Part Number":
			pPart = value
		case "Board Product":
			bProd = value
		case "Board Manufacturer":
			bMan = value
		case "Board Serial":
			bSer = value
		case "Board Part Number":
			bPart = value
		}
	}
	fru := &FruInfo{
		Product:      pProd,
		Manufacturer: pMan,
		Serial:       pSer,
		PartNumber:   pPart,
	}
	if fru.Product == "" {
		fru.Product = bProd
	}
	if fru.Manufacturer == "" {
		fru.Manufacturer = bMan
	}
	if fru.Serial == "" {
		fru.Serial = bSer
	}
	if fru.PartNumber == "" {
		fru.PartNumber = bPart
	}
	if fru.Product == "" && fru.Manufacturer == "" && fru.Serial == "" && fru.PartNumber == "" {
		return nil
	}
	return fru
}

// parseIpmiLan parses `ipmitool lan print <channel>` output. Every line is
// "Key : Value"; continuation lines (empty key, as in the Auth Type block)
// and empty values are skipped. Field order is preserved for display.
func parseIpmiLan(out string) []LanField {
	var fields []LanField
	for _, line := range strings.Split(out, "\n") {
		key, value, found := strings.Cut(line, ":")
		if !found {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		if key == "" || value == "" {
			continue
		}
		fields = append(fields, LanField{Key: key, Value: value})
	}
	return fields
}

// standardLanKeys are the network fields shown on the hardware info card,
// in display order; everything else in `lan print` output is dropped.
var standardLanKeys = []string{
	"IP Address",
	"Subnet Mask",
	"MAC Address",
	"Default Gateway IP",
}

// standardLanFields filters parsed lan output down to the standard keys and
// reorders them for display. Missing keys are simply absent.
func standardLanFields(fields []LanField) []LanField {
	byKey := make(map[string]string, len(fields))
	for _, f := range fields {
		if _, seen := byKey[f.Key]; !seen {
			byKey[f.Key] = f.Value
		}
	}
	var out []LanField
	for _, key := range standardLanKeys {
		if v, ok := byKey[key]; ok {
			out = append(out, LanField{Key: key, Value: v})
		}
	}
	return out
}

// parseSystemctlShow parses `systemctl show <unit>` key=value lines.
func parseSystemctlShow(out string) map[string]string {
	props := map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		key, value, found := strings.Cut(line, "=")
		if !found {
			continue
		}
		props[key] = value
	}
	return props
}

// Service log viewer limits: the frontend picks a history size (100..2000)
// and the backend clamps it so a hostile/buggy value cannot request the
// whole journal.
const (
	defaultLogLines = 200
	maxLogLines     = 2000
)

// clampLogLines normalizes the requested history size for journalctl -n.
func clampLogLines(n int) int {
	if n <= 0 {
		return defaultLogLines
	}
	if n > maxLogLines {
		return maxLogLines
	}
	return n
}

// GetServiceLogs tails the last N lines of a unit's journal. journalctl is
// tried as the connected user first, then with `sudo -n` (same NOPASSWD
// convention as ServiceAction) because unprivileged users often cannot read
// system units' logs. Missing journalctl or both permission paths failing
// yields an empty string rather than an error.
func (s *MonitorSession) GetServiceLogsPosix(name string, lines int) (string, error) {
	if !validUnitName(name) {
		return "", fmt.Errorf("invalid unit name: %s", name)
	}
	n := clampLogLines(lines)
	session, err := s.client.NewSession()
	if err != nil {
		return "", err
	}
	defer session.Close()

	script := fmt.Sprintf(`exec 2>/dev/null
if command -v journalctl >/dev/null 2>&1; then
    out=$(journalctl -u %s -n %d --no-pager --no-host -o short-iso) || \
    out=$(sudo -n journalctl -u %s -n %d --no-pager --no-host -o short-iso) || true
    echo "$out"
fi
exit 0`, name, n, name, n)
	out, err := session.Output(script)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// GetServices lists systemd services with their unit-file enablement state.
// Both systemctl calls run in one SSH round-trip; `|| true` keeps the script
// exit status clean when systemctl is missing entirely (non-systemd hosts),
// which surfaces as an empty list.
func (s *MonitorSession) GetServicesPosix() ([]ServiceInfo, error) {
	session, err := s.client.NewSession()
	if err != nil {
		return nil, err
	}
	defer session.Close()

	script := `exec 2>/dev/null
systemctl list-units --type=service --all --no-legend --no-pager || true
echo "__SPLIT__"
systemctl list-unit-files --type=service --no-legend || true`
	out, err := session.Output(script)
	if err != nil {
		return nil, err
	}

	parts := strings.Split(string(out), "__SPLIT__")
	services := parseSystemctlUnits(safeIndex(parts, 0))
	states := parseSystemctlUnitFiles(safeIndex(parts, 1))
	for i := range services {
		if state, ok := states[services[i].Name]; ok {
			services[i].Enabled = state
		}
	}
	return services, nil
}

// GetServiceDetail returns the raw `systemctl show <unit>` properties.
func (s *MonitorSession) GetServiceDetailPosix(name string) (map[string]string, error) {
	if !validUnitName(name) {
		return nil, fmt.Errorf("invalid unit name: %s", name)
	}
	session, err := s.client.NewSession()
	if err != nil {
		return nil, err
	}
	defer session.Close()

	out, err := session.Output(fmt.Sprintf("systemctl show %s --no-pager 2>/dev/null || true", name))
	if err != nil {
		return nil, err
	}
	return parseSystemctlShow(string(out)), nil
}

// ServiceAction runs `sudo -n systemctl <action> <name>` on the remote host.
// The unit name and action are strictly validated; the combined output is
// returned as the error message so permission problems (sudo without a
// NOPASSWD rule, missing root) reach the frontend instead of being swallowed.
func (s *MonitorSession) ServiceActionPosix(name, action string) error {
	if !validUnitName(name) {
		return fmt.Errorf("invalid unit name: %s", name)
	}
	if !validServiceAction(action) {
		return fmt.Errorf("invalid action: %s", action)
	}
	session, err := s.client.NewSession()
	if err != nil {
		return err
	}
	defer session.Close()

	out, err := session.CombinedOutput(fmt.Sprintf("sudo -n systemctl %s %s", action, name))
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return fmt.Errorf("%s %s: %s", action, name, msg)
	}
	return nil
}

// GetDevices lists the full hardware device table. `lshw -json` is the
// primary source (one flattened row per tree node: PCI, USB, disks, memory,
// CPU, ...); `lspci` is the fallback (PCI only) for hosts without lshw. Both
// run in one SSH round-trip, separated by a __SPLIT__ marker.
func (s *MonitorSession) GetDevicesPosix() ([]DeviceInfo, error) {
	session, err := s.client.NewSession()
	if err != nil {
		return nil, err
	}
	defer session.Close()

	script := `exec 2>/dev/null
if command -v lshw >/dev/null 2>&1; then
    lshw -json 2>/dev/null
    echo "__SPLIT__"
fi
if command -v lspci >/dev/null 2>&1; then
    lspci -mm || lspci
fi
exit 0`
	out, err := session.Output(script)
	if err != nil {
		return nil, err
	}

	parts := strings.SplitN(string(out), "__SPLIT__", 2)
	lshwOut := ""
	lspciOut := ""
	if len(parts) == 2 {
		// lshw ran; lspci output (if any) is in the second part.
		lshwOut = parts[0]
		lspciOut = parts[1]
	} else {
		// lshw missing: the whole output is lspci.
		lspciOut = parts[0]
	}
	if devices := parseLshwDevices(lshwOut); len(devices) > 0 {
		return devices, nil
	}
	if devices := parseLspciMm(lspciOut); len(devices) > 0 {
		return devices, nil
	}
	return parseLspciText(lspciOut), nil
}

// GetHardwareFru collects the IPMI FRU product identity. A missing ipmitool
// leaves a nil result instead of failing the call. Scripts end with an
// explicit `exit 0` so "tool not found" degrades to empty data rather than
// an error (the trailing `command -v && echo` would otherwise exit 1).
func (s *MonitorSession) GetHardwareFruPosix() (*FruInfo, error) {
	session, err := s.client.NewSession()
	if err != nil {
		return nil, err
	}
	defer session.Close()

	script := `exec 2>/dev/null
if command -v ipmitool >/dev/null 2>&1; then
    ipmitool fru print || true
fi
exit 0`
	out, err := session.Output(script)
	if err != nil {
		return nil, err
	}
	return parseIpmiFru(string(out)), nil
}

// GetHardwareLan collects the standard BMC network fields from
// `ipmitool lan print` (IP address, MAC, gateway, ...). Non-standard fields
// are filtered out; a missing ipmitool leaves an empty result.
func (s *MonitorSession) GetHardwareLanPosix() ([]LanField, error) {
	session, err := s.client.NewSession()
	if err != nil {
		return nil, err
	}
	defer session.Close()

	script := `exec 2>/dev/null
if command -v ipmitool >/dev/null 2>&1; then
    ipmitool lan print 1 || ipmitool lan print || true
fi
exit 0`
	out, err := session.Output(script)
	if err != nil {
		return nil, err
	}
	return standardLanFields(parseIpmiLan(string(out))), nil
}

// GetHardwareSensors collects IPMI sensor readings via `ipmitool sensor
// list`. A missing ipmitool leaves an empty result (hasIpmi false) instead of
// failing the call.
func (s *MonitorSession) GetHardwareSensorsPosix() (*HardwareSensors, error) {
	session, err := s.client.NewSession()
	if err != nil {
		return nil, err
	}
	defer session.Close()

	script := `exec 2>/dev/null
if command -v ipmitool >/dev/null 2>&1; then
    echo "===HAS==="
    ipmitool sensor list || true
fi
exit 0`
	out, err := session.Output(script)
	if err != nil {
		return nil, err
	}

	text := string(out)
	res := &HardwareSensors{
		HasIpmi: strings.Contains(text, "===HAS==="),
	}
	if res.HasIpmi {
		res.Sensors = parseIpmitoolSensors(text[strings.Index(text, "===HAS===")+len("===HAS==="):])
	}
	return res, nil
}

func (s *MonitorSession) collectSystemInfoPosix() map[string]interface{} {
	session, err := s.client.NewSession()
	if err != nil {
		return nil
	}
	defer session.Close()

	script := `cat /etc/os-release 2>/dev/null | grep -E '^(PRETTY_NAME|VERSION_ID)=' || true; echo "---"; uname -r; echo "---"; hostname; echo "---"; readlink -f /etc/localtime 2>/dev/null | sed 's|/usr/share/zoneinfo/||' || date +%Z; echo "---"; uname -m; echo "---"; cat /proc/cpuinfo 2>/dev/null | grep 'model name' | head -1 || true; echo "---"; nproc; echo "---"; cat /proc/cpuinfo 2>/dev/null | grep 'cpu MHz' | head -1 || true; echo "---"; awk '/MemTotal:/{print $2}' /proc/meminfo; echo "---"; df -h / 2>/dev/null | awk 'NR==2{print $2}'; echo "---"; ip route get 1.1.1.1 2>/dev/null | grep -oP 'src \K\S+'; echo "---"; cat /proc/uptime 2>/dev/null | awk '{print int($1)}'; echo "---"; whoami 2>/dev/null || true; echo "---"; date +%s`
	out, err := session.CombinedOutput(script)
	if err != nil {
		return nil
	}

	parts := strings.Split(string(out), "---")
	osInfo := strings.TrimSpace(safeIndex(parts, 0))
	kernel := strings.TrimSpace(safeIndex(parts, 1))
	hostname := strings.TrimSpace(safeIndex(parts, 2))
	timezone := strings.TrimSpace(safeIndex(parts, 3))
	arch := strings.TrimSpace(safeIndex(parts, 4))
	cpuModel := strings.TrimSpace(safeIndex(parts, 5))
	cpuModel = strings.TrimPrefix(cpuModel, "model name\t:")
	cpuModel = strings.TrimSpace(cpuModel)
	coresStr := strings.TrimSpace(safeIndex(parts, 6))
	cores, _ := strconv.Atoi(coresStr)
	cpuFreq := strings.TrimSpace(safeIndex(parts, 7))
	cpuFreq = strings.TrimPrefix(cpuFreq, "cpu MHz\t:")
	cpuFreq = strings.TrimSpace(cpuFreq)
	memTotalKBStr := strings.TrimSpace(safeIndex(parts, 8))
	memTotalKB, _ := strconv.ParseFloat(memTotalKBStr, 64)
	diskTotal := strings.TrimSpace(safeIndex(parts, 9))
	localIP := strings.TrimSpace(safeIndex(parts, 10))
	uptimeSecStr := strings.TrimSpace(safeIndex(parts, 11))
	uptimeSec, _ := strconv.ParseInt(uptimeSecStr, 10, 64)
	loginUser := strings.TrimSpace(safeIndex(parts, 12))
	epochSecStr := strings.TrimSpace(safeIndex(parts, 13))
	epochSec, _ := strconv.ParseInt(epochSecStr, 10, 64)

	osName := "Linux"
	versionID := ""
	for _, line := range strings.Split(osInfo, "\n") {
		if strings.HasPrefix(line, "PRETTY_NAME=") {
			osName = strings.Trim(strings.TrimPrefix(line, "PRETTY_NAME="), `"`)
		}
		if strings.HasPrefix(line, "VERSION_ID=") {
			versionID = strings.Trim(strings.TrimPrefix(line, "VERSION_ID="), `"`)
		}
	}

	return map[string]interface{}{
		"os":        osName,
		"version":   versionID,
		"kernel":    kernel,
		"hostname":  hostname,
		"timezone":  timezone,
		"arch":      arch,
		"cpuModel":  cpuModel,
		"cores":     cores,
		"cpuFreq":   cpuFreq,
		"memTotal":  roundFloat(memTotalKB/1024/1024, 2),
		"diskTotal": diskTotal,
		"localIP":   localIP,
		"uptimeSec": uptimeSec,
		"user":      loginUser,
		"epochSec":  epochSec,
	}
}

// probePerformancePosix runs the POSIX shell probe. The script is assembled
// per enabled section: the remote commands of disabled sections are never
// sent, which is what reduces the load on the monitored node. Each summary
// section prints key=value lines under an "S:*" marker; the detail sections
// (---CORE--- / ---NETCARDS---) keep their raw line format for the existing
// parsers.
func (s *MonitorSession) probePerformancePosix(cpuOn, memOn, diskOn, netOn, allCpu, allNet bool) ([]byte, error) {
	session, err := s.client.NewSession()
	if err != nil {
		return nil, err
	}
	defer session.Close()

	var script strings.Builder
	script.WriteString("exec 2>/dev/null\n")
	if cpuOn {
		script.WriteString(`cpu_line=$(head -1 /proc/stat)
cpu_user=$(echo "$cpu_line" | awk '{print $2+$3}')
cpu_system=$(echo "$cpu_line" | awk '{print $4}')
cpu_idle=$(echo "$cpu_line" | awk '{print $5}')
cpu_iowait=$(echo "$cpu_line" | awk '{print $6}')
cpu_total=$(echo "$cpu_line" | awk '{print $2+$3+$4+$5+$6+$7+$8+$9}')
[ -z "$cpu_user" ] && cpu_user=0
[ -z "$cpu_system" ] && cpu_system=0
[ -z "$cpu_idle" ] && cpu_idle=0
[ -z "$cpu_iowait" ] && cpu_iowait=0
[ -z "$cpu_total" ] && cpu_total=0

cores=$(nproc || echo 1)
[ -z "$cores" ] && cores=1

loadavg=$(cat /proc/loadavg 2>/dev/null | awk '{print $1,$2,$3}')
[ -z "$loadavg" ] && loadavg="0 0 0"

handles=$(awk '{print $1}' /proc/sys/fs/file-nr)
[ -z "$handles" ] && handles=0

proc_count=$(ps -e | wc -l)
[ -z "$proc_count" ] && proc_count=0
proc_count=$((proc_count > 0 ? proc_count - 1 : 0))
`)
	}
	if memOn {
		script.WriteString(`mem_total=$(awk '/MemTotal:/{print $2}' /proc/meminfo)
mem_avail=$(awk '/MemAvailable:/{print $2}' /proc/meminfo)
[ -z "$mem_avail" ] && mem_avail=$(awk '/MemFree:/{print $2}' /proc/meminfo)
mem_cached=$(awk '/^Cached:/{print $2}' /proc/meminfo)
[ -z "$mem_cached" ] && mem_cached=0
mem_buffers=$(awk '/^Buffers:/{print $2}' /proc/meminfo)
[ -z "$mem_buffers" ] && mem_buffers=0
swap_total=$(awk '/SwapTotal:/{print $2}' /proc/meminfo)
swap_free=$(awk '/SwapFree:/{print $2}' /proc/meminfo)
[ -z "$swap_total" ] && swap_total=0
[ -z "$swap_free" ] && swap_free=0
[ -z "$mem_total" ] && mem_total=0
[ -z "$mem_avail" ] && mem_avail=0
`)
	}
	if diskOn {
		// One df invocation (with a hard timeout so a stale NFS mount cannot
		// wedge the poll loop) instead of three; the fields are split locally.
		// Sum every unique real block device (df -kP is POSIX, so it works on
		// busybox too) instead of only the root filesystem: the sidebar's disk
		// card is meant to show the machine's overall disk usage, which on a
		// host with a separate data disk is not what / reports. Deduping by
		// device keeps bind/subvolume mounts from being counted twice, and
		// filtering on the /dev/ prefix drops tmpfs/overlay/NFS rows plus any
		// localized header line.
		script.WriteString(`disk_sum=$(timeout 5 df -kP 2>/dev/null | awk 'NR>1 && $1 ~ /^\/dev\// && !seen[$1]++ {t+=$2; u+=$3} END{usage=(t>0)?int(u/t*100):0; print t+0, u+0, usage}')
disk_total=$(echo "$disk_sum" | awk '{print $1}')
disk_used=$(echo "$disk_sum" | awk '{print $2}')
disk_usage=$(echo "$disk_sum" | awk '{print $3}')
[ -z "$disk_total" ] && disk_total=0
[ -z "$disk_used" ] && disk_used=0
[ -z "$disk_usage" ] && disk_usage=0
`)
	}
	if netOn {
		// Sum all non-lo interfaces
		script.WriteString(`net_rx=$(awk '/^[ ]*[^ ]+:/ && !/lo:/{rx+=$2; tx+=$10} END{print rx+0}' /proc/net/dev)
net_tx=$(awk '/^[ ]*[^ ]+:/ && !/lo:/{tx+=$10} END{print tx+0}' /proc/net/dev)
[ -z "$net_rx" ] && net_rx=0
[ -z "$net_tx" ] && net_tx=0
`)
	}

	if cpuOn {
		script.WriteString(`echo "---S:CPU---"
echo "cpu_total=$cpu_total"
echo "cpu_idle=$cpu_idle"
echo "cpu_user=$cpu_user"
echo "cpu_system=$cpu_system"
echo "cpu_iowait=$cpu_iowait"
echo "cores=$cores"
echo "processes=$proc_count"
echo "handles=$handles"
echo "loadavg=$loadavg"
`)
	}
	if memOn {
		script.WriteString(`echo "---S:MEM---"
echo "mem_total=$mem_total"
echo "mem_avail=$mem_avail"
echo "mem_cached=$mem_cached"
echo "mem_buffers=$mem_buffers"
echo "swap_total=$swap_total"
echo "swap_free=$swap_free"
`)
	}
	if diskOn {
		script.WriteString(`echo "---S:DISK---"
echo "disk_total=$disk_total"
echo "disk_used=$disk_used"
echo "disk_usage=$disk_usage"
`)
	}
	if netOn {
		script.WriteString(`echo "---S:NET---"
echo "net_rx=$net_rx"
echo "net_tx=$net_tx"
`)
	}
	if allCpu {
		script.WriteString("echo \"---CORE---\"\ngrep '^cpu[0-9]' /proc/stat || true\n")
	}
	if allNet {
		script.WriteString("echo \"---NETCARDS---\"\nawk 'NR>2{split($1,a,\":\"); n=a[1]; if(n!=\"lo\") print n,$2,$10}' /proc/net/dev\n")
	}

	return session.Output(script.String())
}
