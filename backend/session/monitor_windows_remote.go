package session

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf16"

	"github.com/ys-ll/uniterm/backend/log"
	"golang.org/x/crypto/ssh"
)

// Windows remote support for the monitor session. Scripts target PowerShell
// 2.0 (Windows 7) as well as 5.1 (Windows 10/Server): they avoid
// ConvertTo-Json (PS 3+) and Get-CimInstance (PS 3+), and emit plain
// key=value / tab-separated lines parsed on the Go side.

const psPreamble = `$ErrorActionPreference = 'SilentlyContinue'
try { [Console]::OutputEncoding = New-Object System.Text.UTF8Encoding -ArgumentList $false } catch {}
`

// detectWindowsRemote reports whether the remote is Windows. The Microsoft
// OpenSSH banner carries the "for_Windows" marker; other Windows SSH servers
// (and older Win32-OpenSSH builds) are caught by a cheap shell probe.
func detectWindowsRemote(client *ssh.Client) bool {
	if strings.Contains(string(client.ServerVersion()), windowsOpenSSHMarker) {
		return true
	}
	session, err := client.NewSession()
	if err != nil {
		return false
	}
	timer := time.AfterFunc(3*time.Second, func() { _ = session.Close() })
	out, _ := session.CombinedOutput("powershell.exe -NoProfile -NonInteractive -WindowStyle Hidden -Command \"Write-Output 'Microsoft Windows'\"")
	timer.Stop()
	_ = session.Close()
	text := string(out)
	return strings.Contains(text, "Microsoft Windows")
}

func encodePSCommand(script string) string {
	full := psPreamble + script
	u := utf16.Encode([]rune(full))
	b := make([]byte, len(u)*2)
	for i, v := range u {
		b[i*2] = byte(v)
		b[i*2+1] = byte(v >> 8)
	}
	return base64.StdEncoding.EncodeToString(b)
}

func (s *MonitorSession) runPSScript(script string) ([]byte, error) {
	return s.runPS(script, false)
}

func (s *MonitorSession) runPSScriptCombined(script string) ([]byte, error) {
	return s.runPS(script, true)
}

// psCommandTimeout bounds a single PowerShell channel: a hung remote command
// would otherwise block the monitor poll loop (including periodic system info
// pushes) forever. The value is kept generous because on older servers (e.g.
// Windows Server 2008) a single WMI/perf class enumeration can legitimately
// take many seconds before the counters are initialized — the earlier 15s bound
// killed those slow-but-healthy scripts mid-flight, which is exactly why the
// collector appeared to "hang forever and produce no data".
const psCommandTimeout = 120 * time.Second

// runPS delivers the script via -EncodedCommand (UTF-16LE, base64) on the
// command line rather than feeding stdin through -Command -. On hosts whose
// Win32-OpenSSH default shell is cmd.exe (e.g. Windows Server 2008), stdin
// handed to a non-PTY channel is not reliably forwarded to a child
// powershell.exe, so -Command - would receive no script and every collection
// would come back empty. Inlining the encoded script in the argv avoids that
// dependency entirely and matches earlier versions that verified working on
// those hosts. Scripts are kept small enough to stay under cmd's command-line
// length limit.
func (s *MonitorSession) runPS(script string, combined bool) ([]byte, error) {
	session, err := s.client.NewSession()
	if err != nil {
		return nil, err
	}
	defer session.Close()
	encoded := encodePSCommand(script)
	cmd := "powershell.exe -NoProfile -NonInteractive -WindowStyle Hidden -ExecutionPolicy Bypass -EncodedCommand " + encoded

	var timedOut atomic.Bool
	timer := time.AfterFunc(psCommandTimeout, func() {
		timedOut.Store(true)
		_ = session.Close()
	})
	defer timer.Stop()

	var out []byte
	if combined {
		out, err = session.CombinedOutput(cmd)
	} else {
		out, err = session.Output(cmd)
	}
	if timedOut.Load() {
		return nil, fmt.Errorf("powershell timed out after %s", psCommandTimeout)
	}
	if err != nil && len(out) == 0 {
		log.Writef("monitor %s runPS err=%v (sv=%q) outlen=%d cmdPrefix=%.40s", s.ID(), err, s.client.ServerVersion(), len(out), cmd)
	}
	return normalizeWindowsPSResult(out, err)
}

// normalizeWindowsPSResult strips a leading UTF-8 BOM and tolerates
// Win32-OpenSSH failing to report a clean exit status on a non-PTY channel
// (e.g. hosts whose default shell is cmd, such as Windows Server 2008). On
// those hosts powershell may exit with a non-ExitMissing error (or have the
// channel closed) despite having already produced valid output. As long as
// some output was captured, it is kept and treated as success; only when the
// remote produced no output at all does the error surface.
func normalizeWindowsPSResult(out []byte, err error) ([]byte, error) {
	out = bytes.TrimPrefix(out, []byte{0xEF, 0xBB, 0xBF})
	if err != nil && len(out) == 0 {
		return out, err
	}
	return out, nil
}

func normalizeCRLF(out []byte) string {
	return strings.ReplaceAll(string(out), "\r\n", "\n")
}

// --- System info ---

// collectWindowsSystemInfo gathers OS identity fields for a Windows OpenSSH
// host, mirroring the map shape produced by collectSystemInfo for Linux. It
// relies only on safe CIM WMI classes (Win32_OperatingSystem / ComputerSystem /
// Processor / LogicalDisk / NetworkAdapterConfiguration) which are reliable on
// old servers such as Windows Server 2008, and avoids the raw-perf WMI classes
// that can hang collection there. This is the version verified working on
// Server 2008.
func (s *MonitorSession) collectWindowsSystemInfo() map[string]interface{} {
	script := `$ErrorActionPreference='SilentlyContinue'
$os = Get-WmiObject Win32_OperatingSystem
$cs = Get-WmiObject Win32_ComputerSystem
$cpu = Get-WmiObject Win32_Processor | Select-Object -First 1
$cores = ($cpu | Measure-Object -Property NumberOfLogicalProcessors -Sum).Sum
if(!$cores){$cores=1}
$disk = Get-WmiObject Win32_LogicalDisk -Filter "DriveType=3" | Measure-Object -Property Size -Sum
Write-Output ("OS=" + $os.Caption)
Write-Output ("VERSION=" + $os.Version)
Write-Output ("KERNEL=Windows " + $os.Version)
Write-Output ("HOSTNAME=" + $env:COMPUTERNAME)
$tz=[System.TimeZoneInfo]::Local.Id
Write-Output ("TIMEZONE=" + $tz)
Write-Output ("ARCH=" + $env:PROCESSOR_ARCHITECTURE)
Write-Output ("CPUMODEL=" + $cpu.Name)
Write-Output ("CORES=" + $cores)
Write-Output ("CPUFREQ=")
$memTotalKB=[long]$os.TotalVisibleMemorySize
$diskBytes=[long]$disk.Sum
$diskGB=[math]::Round($diskBytes/1GB,2)
Write-Output ("MEMTOTALKB=" + $memTotalKB)
Write-Output ("DISKTOTALGB=" + $diskGB)
$nip=Get-WmiObject Win32_NetworkAdapterConfiguration | Where-Object {$_.IPEnabled -and $_.IPAddress} | Select-Object -First 1
if($nip){$ip=$nip.IPAddress[0]}else{$ip=""}
Write-Output ("LOCALIP=" + $ip)
$bootRaw=$os.LastBootUpTime
if($bootRaw -is [System.DateTime]){$boot=$bootRaw}else{try{$boot=$os.ConvertToDateTime($bootRaw)}catch{$boot=$null}}
$up=0
if($boot){$up=[int]((Get-Date)-$boot).TotalSeconds}
Write-Output ("UPTIME=" + $up)
Write-Output ("USER=" + $env:USERNAME)
$epoch=[int]([DateTime]::Now.Subtract([DateTime](1970,1,1)).TotalSeconds)
Write-Output ("EPOCH=" + $epoch)`
	out, err := s.runPSScript(script)
	if err != nil {
		log.Writef("monitor %s windows system info failed: %v", s.ID(), err)
		return nil
	}
	kv := map[string]string{}
	for _, line := range strings.Split(normalizeCRLF(out), "\n") {
		line = strings.TrimRight(line, "\r")
		idx := strings.Index(line, "=")
		if idx <= 0 {
			continue
		}
		kv[line[:idx]] = strings.TrimSpace(line[idx+1:])
	}
	cores, _ := strconv.Atoi(kv["CORES"])
	memKB, _ := strconv.ParseFloat(kv["MEMTOTALKB"], 64)
	uptime, _ := strconv.ParseInt(kv["UPTIME"], 10, 64)
	epoch, _ := strconv.ParseInt(kv["EPOCH"], 10, 64)
	osName := kv["OS"]
	if osName == "" {
		osName = "Windows"
	}
	version := kv["VERSION"]
	return map[string]interface{}{
		"os":        osName,
		"version":   version,
		"kernel":    kv["KERNEL"],
		"hostname":  kv["HOSTNAME"],
		"timezone":  kv["TIMEZONE"],
		"arch":      kv["ARCH"],
		"cpuModel":  kv["CPUMODEL"],
		"cores":     cores,
		"cpuFreq":   kv["CPUFREQ"],
		"memTotal":  roundFloat(memKB/1024/1024, 2),
		"diskTotal": kv["DISKTOTALGB"] + "G",
		"localIP":   kv["LOCALIP"],
		"uptimeSec": uptime,
		"user":      kv["USER"],
		"epochSec":  epoch,
	}
}

// --- Performance ---

// buildWindowsPerformanceScript builds the PowerShell probe for Windows
// gauges. It deliberately uses the *formatted* perf counters
// (Win32_PerfFormattedData_PerfOS_Processor / _Tcpip_NetworkInterface) which
// report ready-to-use absolute percentages and bytes-per-second rates. The
// *raw* counter classes (Win32_PerfRawData_*) are avoided: on old servers such
// as Windows Server 2008 their first-sample enumeration can hang or error out,
// which previously caused the 15s timeout / exit-1 poll failures. This script
// matches the version verified working on Server 2008.
func buildWindowsPerformanceScript(cpuOn, memOn, diskOn, netOn, allCpu, allNet bool) string {
	var b strings.Builder
	b.WriteString("$ErrorActionPreference='SilentlyContinue'\n")
	if cpuOn {
		b.WriteString(`$cpu = Get-WmiObject Win32_PerfFormattedData_PerfOS_Processor -Filter "Name='_Total'" -ErrorAction SilentlyContinue
$cores = (Get-WmiObject Win32_Processor | Measure-Object -Property NumberOfLogicalProcessors -Sum).Sum
if(!$cores){$cores=1}
$procs = (Get-Process -ErrorAction SilentlyContinue).Count
if(!$procs){$procs=0}
$cpuPct = 0
if($cpu -and $cpu.PercentProcessorTime -ne $null){$cpuPct = $cpu.PercentProcessorTime}
Write-Output "---S:CPU---"
Write-Output ("usage=" + $cpuPct)
Write-Output ("cores=" + $cores)
Write-Output ("processes=" + $procs)
Write-Output "loadavg=0 0 0"
Write-Output "handles=0"
`)
	}
	if memOn {
		b.WriteString(`$os = Get-WmiObject Win32_OperatingSystem -ErrorAction SilentlyContinue
$mt = 0; $ma = 0
if($os){ if($os.TotalVisibleMemorySize){$mt=$os.TotalVisibleMemorySize}; if($os.FreePhysicalMemory){$ma=$os.FreePhysicalMemory} }
Write-Output "---S:MEM---"
Write-Output ("mem_total=" + $mt)
Write-Output ("mem_avail=" + $ma)
Write-Output "mem_cached=0"
Write-Output "mem_buffers=0"
Write-Output "swap_total=0"
Write-Output "swap_free=0"
`)
	}
	if diskOn {
		b.WriteString(`$ds = Get-WmiObject Win32_LogicalDisk -Filter "DriveType=3" -ErrorAction SilentlyContinue
$dt = ($ds | Measure-Object -Property Size -Sum).Sum
$df = ($ds | Measure-Object -Property FreeSpace -Sum).Sum
if(!$dt){$dt=0}; if(!$df){$df=0}
$du=0
if($dt -gt 0){$du=[int](($dt-$df)*100/$dt)}
Write-Output "---S:DISK---"
Write-Output ("disk_total=" + $dt)
Write-Output ("disk_used=" + ($dt-$df))
Write-Output ("disk_usage=" + $du)
`)
	}
	if netOn {
		b.WriteString(`$n = @(Get-WmiObject Win32_PerfFormattedData_Tcpip_NetworkInterface -ErrorAction SilentlyContinue)
$n = @($n | Where-Object {$_.BytesReceivedPersec -ge 0})
$rx = ($n | Measure-Object -Property BytesReceivedPersec -Sum).Sum
$tx = ($n | Measure-Object -Property BytesSentPersec -Sum).Sum
if(!$rx){$rx=0}; if(!$tx){$tx=0}
Write-Output "---S:NET---"
Write-Output ("net_rx=" + $rx)
Write-Output ("net_tx=" + $tx)
`)
	}
	if allCpu && cpuOn {
		b.WriteString(`Write-Output "---CORE---"
$ci = Get-WmiObject Win32_PerfFormattedData_PerfOS_Processor | Where-Object {$_.Name -ne '_Total'}
foreach($c in $ci){
  $coreNum = 0
  [int]::TryParse($c.Name,[ref]$coreNum) | Out-Null
  Write-Output ("core " + $coreNum + " " + $c.PercentProcessorTime)
}
`)
	}
	if allNet && netOn {
		b.WriteString(`Write-Output "---NETCARDS---"
foreach($ni in $n){
  $nn = $ni.Name
  $nrx = $ni.BytesReceivedPersec
  $ntx = $ni.BytesSentPersec
  if(!$nrx){$nrx=0}; if(!$ntx){$ntx=0}
  Write-Output ($nn + " " + $nrx + " " + $ntx)
}
`)
	}
	return b.String()
}

// collectWindowsPerformance gathers Windows CPU/memory/disk/network gauges and
// emits the "performance" payload, using the same sectioned format parsed by
// assemblePerformance. Windows counters are already final values (absolute %
// and bytes/sec), so no cross-sample deltas are computed in Go.
func (s *MonitorSession) collectWindowsPerformance() {
	cpuOn := s.sectionEnabled("cpu")
	memOn := s.sectionEnabled("memory")
	diskOn := s.sectionEnabled("disk")
	netOn := s.sectionEnabled("network")

	out, err := s.runPSScript(buildWindowsPerformanceScript(cpuOn, memOn, diskOn, netOn,
		s.sectionEnabled("allCpu") && cpuOn, s.sectionEnabled("allNet") && netOn))
	if err != nil {
		log.Writef("monitor %s windows perf poll failed: %v", s.ID(), err)
		return
	}

	kv := map[string]map[string]string{}
	rawDet := map[string][]string{}
	cur := ""
	for _, line := range strings.Split(normalizeCRLF(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "---") && strings.HasSuffix(line, "---") {
			cur = strings.Trim(line, "-")
			continue
		}
		if cur == "" {
			continue
		}
		if cur == "CORE" || cur == "NETCARDS" {
			rawDet[cur] = append(rawDet[cur], line)
			continue
		}
		idx := strings.Index(line, "=")
		if idx <= 0 {
			continue
		}
		if kv[cur] == nil {
			kv[cur] = map[string]string{}
		}
		kv[cur][line[:idx]] = strings.TrimSpace(line[idx+1:])
	}

	u64 := func(sec, key string) uint64 {
		v, _ := strconv.ParseUint(kv[sec][key], 10, 64)
		return v
	}

	payload := map[string]interface{}{"type": "performance"}

	if cpuOn {
		cores := 1
		if c := int(u64("S:CPU", "cores")); c > 0 {
			cores = c
		}
		usage := 0.0
		if v, err := strconv.ParseFloat(kv["S:CPU"]["usage"], 64); err == nil {
			usage = clampPct(v)
		}
		payload["cpu"] = map[string]interface{}{
			"usage":     roundFloat(usage, 1),
			"total":     roundFloat(usage*float64(cores), 1),
			"user":      roundFloat(0, 1),
			"system":    roundFloat(usage, 1),
			"iowait":    roundFloat(0, 1),
			"cores":     cores,
			"processes": int(u64("S:CPU", "processes")),
			"handles":   u64("S:CPU", "handles"),
			"load1":     0,
			"load5":     0,
			"load15":    0,
		}
	}
	if memOn {
		memTotal := u64("S:MEM", "mem_total")
		memAvail := u64("S:MEM", "mem_avail")
		memUsage := 0.0
		if memTotal > 0 {
			memUsage = float64(memTotal-memAvail) / float64(memTotal) * 100
		}
		payload["memory"] = map[string]interface{}{
			"total":   roundFloat(float64(memTotal)/1024/1024, 2),
			"used":    roundFloat(float64(memTotal-memAvail)/1024/1024, 2),
			"free":    roundFloat(float64(memAvail)/1024/1024, 2),
			"usage":   roundFloat(memUsage, 1),
			"cached":  0,
			"buffers": 0,
		}
		payload["swap"] = map[string]interface{}{
			"total": 0,
			"used":  0,
			"usage": 0,
		}
	}
	if diskOn {
		payload["disk"] = map[string]interface{}{
			"total": formatBytes(u64("S:DISK", "disk_total")),
			"used":  formatBytes(u64("S:DISK", "disk_used")),
			"usage": int(u64("S:DISK", "disk_usage")),
		}
	}
	if netOn {
		payload["network"] = map[string]interface{}{
			"rx":      u64("S:NET", "net_rx"),
			"tx":      u64("S:NET", "net_tx"),
			"rxTotal": 0,
			"txTotal": 0,
		}
	}

	if cpus := s.windowsPerCore(rawDet["CORE"]); len(cpus) > 0 {
		payload["cpus"] = cpus
	}
	if nets := s.windowsPerNic(rawDet["NETCARDS"]); len(nets) > 0 {
		payload["nets"] = nets
	}

	jsonData, _ := json.Marshal(payload)
	s.emitData(jsonData)
}

// windowsPerCore turns the "---CORE---" lines ("core N usage") into per-core
// usage percentages (formatted counters already report absolute %).
func (s *MonitorSession) windowsPerCore(lines []string) []map[string]interface{} {
	type item struct{ name, usage string }
	items := map[int]item{}
	for _, line := range lines {
		f := strings.Fields(line)
		if len(f) < 3 {
			continue
		}
		idx, err := strconv.Atoi(f[1])
		if err != nil {
			continue
		}
		usage, _ := strconv.ParseFloat(f[2], 64)
		items[idx] = item{name: fmt.Sprintf("CPU%d", idx), usage: fmt.Sprintf("%.1f", clampPct(usage))}
	}
	keys := make([]int, 0, len(items))
	for k := range items {
		keys = append(keys, k)
	}
	sort.Ints(keys)
	result := make([]map[string]interface{}, 0, len(keys))
	for _, k := range keys {
		it := items[k]
		result = append(result, map[string]interface{}{"name": it.name, "usage": it.usage})
	}
	return result
}

// windowsPerNic turns the "---NETCARDS---" lines ("name rx tx") into per-NIC
// rate entries. Win32 perf counters are already bytes/sec, so rates equal the
// counters; totals are left unknown (0) as Windows perf classes do not expose
// cumulative byte counts per interface.
func (s *MonitorSession) windowsPerNic(lines []string) []map[string]interface{} {
	type stats struct {
		rx, tx uint64
	}
	items := map[string]stats{}
	for _, line := range lines {
		f := strings.Fields(line)
		if len(f) < 3 {
			continue
		}
		rx, _ := strconv.ParseUint(f[1], 10, 64)
		tx, _ := strconv.ParseUint(f[2], 10, 64)
		items[f[0]] = stats{rx: rx, tx: tx}
	}
	names := make([]string, 0, len(items))
	for n := range items {
		names = append(names, n)
	}
	sort.Strings(names)
	result := make([]map[string]interface{}, 0, len(names))
	for _, n := range names {
		st := items[n]
		result = append(result, map[string]interface{}{
			"name": n, "rx": st.rx, "tx": st.tx, "rxTotal": uint64(0), "txTotal": uint64(0),
		})
	}
	return result
}

// --- Processes ---

const windowsProcessesScript = `
$os = Get-WmiObject Win32_OperatingSystem
$mem = Get-WmiObject Win32_PerfRawData_PerfOS_Memory
$cpus = @(Get-WmiObject Win32_PerfRawData_PerfOS_Processor)
$total = $null
foreach ($c in $cpus) { if ($c.Name -eq '_Total') { $total = $c } }
if ($null -eq $total -and $cpus.Count -gt 0) { $total = $cpus[0] }
$cores = 0
foreach ($c in @(Get-WmiObject Win32_Processor)) { $cores += [int]$c.NumberOfLogicalProcessors }
if ($cores -lt 1) { $cores = 1 }
$procs = @(Get-WmiObject Win32_Process)
foreach ($p in $procs) {
  $cmd = [string]$p.CommandLine
  $cmd = $cmd.Replace([string][char]13, ' ').Replace([string][char]10, ' ').Replace([string][char]9, ' ')
  $ct = [int64]$p.KernelModeTime + [int64]$p.UserModeTime
  $ws = [int64]$p.WorkingSetSize
  Write-Output ([string]$p.ProcessId + [string][char]9 + [string]$p.ParentProcessId + [string][char]9 + [string]$ws + [string][char]9 + [string]$ct + [string][char]9 + [string]$p.ThreadCount + [string][char]9 + [string]$p.Name + [string][char]9 + $cmd)
}
$avail = [int64]$mem.AvailableKBytes
if ($avail -le 0) { $avail = [int64]$os.FreePhysicalMemory }
$cached = [int64](([double]$mem.StandbyCacheCoreBytes + [double]$mem.StandbyCacheNormalPriorityBytes + [double]$mem.StandbyCacheReserveBytes) / 1024)
Write-Output '---SUMMARY---'
$json = '{"cpu_total":' + [string][int64]($total.Timestamp_Sys100NS) + ',"cpu_idle":' + [string][int64]($total.PercentIdleTime) + ',"cores":' + [string]$cores + ',"proc_count":' + [string]$procs.Count + ',"mem_total":' + [string][int64]$os.TotalVisibleMemorySize + ',"mem_avail":' + [string]$avail + ',"mem_cached":' + [string]$cached + ',"mem_buffers":0,"load1":0,"load5":0,"load15":0}'
Write-Output $json
`

func (s *MonitorSession) collectProcessesWindows() {
	out, err := s.runPSScript(windowsProcessesScript)
	if err != nil {
		log.Writef("monitor %s windows process poll failed: %v", s.ID(), err)
		return
	}
	text := normalizeCRLF(out)
	parts := strings.Split(text, "---SUMMARY---\n")
	procPart := strings.TrimSpace(parts[0])

	summary := map[string]interface{}{}
	memTotalKB := uint64(0)
	cores := 1
	if len(parts) > 1 {
		summaryJSON := strings.TrimSpace(parts[1])
		var rawSummary struct {
			CpuTotal   uint64 `json:"cpu_total"`
			CpuIdle    uint64 `json:"cpu_idle"`
			Cores      int    `json:"cores"`
			ProcCount  int    `json:"proc_count"`
			MemTotal   uint64 `json:"mem_total"`
			MemAvail   uint64 `json:"mem_avail"`
			MemCached  uint64 `json:"mem_cached"`
			MemBuffers uint64 `json:"mem_buffers"`
		}
		if err := json.Unmarshal([]byte(summaryJSON), &rawSummary); err == nil {
			memTotalKB = rawSummary.MemTotal
			if rawSummary.Cores > 0 {
				cores = rawSummary.Cores
			}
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
				"load1":     0.0,
				"load5":     0.0,
				"load15":    0.0,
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
			log.Writef("monitor %s windows process summary unmarshal failed: %v; summary: %.200s", s.ID(), err, summaryJSON)
		}
	}

	now := time.Now()
	elapsed := 0.0
	if !s.state.lastProcCpuAt.IsZero() {
		elapsed = now.Sub(s.state.lastProcCpuAt).Seconds()
	}
	if s.state.lastProcCpu == nil {
		s.state.lastProcCpu = map[int]uint64{}
	}
	next := map[int]uint64{}
	processes := make([]map[string]interface{}, 0)
	for _, line := range strings.Split(procPart, "\n") {
		line = strings.TrimRight(line, "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		f := strings.SplitN(line, "\t", 7)
		if len(f) < 6 {
			continue
		}
		pid, _ := strconv.Atoi(strings.TrimSpace(f[0]))
		ppid, _ := strconv.Atoi(strings.TrimSpace(f[1]))
		ws, _ := strconv.ParseUint(strings.TrimSpace(f[2]), 10, 64)
		ct, _ := strconv.ParseUint(strings.TrimSpace(f[3]), 10, 64)
		name := strings.TrimSpace(f[5])
		cmd := ""
		if len(f) > 6 {
			cmd = strings.TrimSpace(f[6])
		}
		cpuPct := 0.0
		// The System Idle Process (pid 0) reports idle time as CPU time; a
		// delta over it would show the machine's idle percentage as load.
		if pid != 0 && elapsed > 0.1 {
			if prev, ok := s.state.lastProcCpu[pid]; ok && ct >= prev {
				cpuPct = float64(ct-prev) / 1e7 / elapsed * 100
			}
		}
		memPct := 0.0
		if memTotalKB > 0 {
			memPct = float64(ws) / (float64(memTotalKB) * 1024) * 100
		}
		next[pid] = ct
		processes = append(processes, map[string]interface{}{
			"pid":   pid,
			"ppid":  ppid,
			"user":  "-",
			"state": "R",
			"cpu":   roundFloat(cpuPct, 1),
			"mem":   roundFloat(memPct, 1),
			"name":  name,
			"cmd":   cmd,
		})
	}
	s.state.lastProcCpu = next
	s.state.lastProcCpuAt = now
	s.state.lastProcCores = cores

	sort.Slice(processes, func(i, j int) bool {
		ci, _ := processes[i]["cpu"].(float64)
		cj, _ := processes[j]["cpu"].(float64)
		if ci != cj {
			return ci > cj
		}
		pi, _ := processes[i]["pid"].(int)
		pj, _ := processes[j]["pid"].(int)
		return pi < pj
	})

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

func (s *MonitorSession) getProcessDetailWindows(pid int) (map[string]interface{}, error) {
	script := fmt.Sprintf(`
$p = Get-WmiObject Win32_Process -Filter "ProcessId=%d"
if ($p) {
  $cmd = [string]$p.CommandLine
  $cmd = $cmd.Replace([string][char]13, ' ').Replace([string][char]10, ' ')
  $exe = [string]$p.ExecutablePath
  $start = ''
  if ($p.CreationDate) { $start = $p.ConvertToDateTime($p.CreationDate).ToString('yyyy-MM-dd HH:mm:ss') }
  Write-Output ('pid=' + [string]$p.ProcessId)
  Write-Output ('ppid=' + [string]$p.ParentProcessId)
  Write-Output ('name=' + [string]$p.Name)
  Write-Output 'state=Running'
  Write-Output ('threads=' + [string]$p.ThreadCount)
  Write-Output ('exe=' + $exe)
  Write-Output ('cmdline=' + $cmd)
  Write-Output ('vmRss=' + [string][int64]($p.WorkingSetSize / 1024) + ' kB')
  Write-Output ('vmSize=' + [string][int64]($p.VirtualSize / 1024) + ' kB')
  Write-Output ('cpuTicks=' + [string][int64](([int64]$p.KernelModeTime + [int64]$p.UserModeTime) / 10000))
  Write-Output ('startTime=' + $start)
  Write-Output ('rchar=' + [string][int64]$p.ReadTransferCount)
  Write-Output ('wchar=' + [string][int64]$p.WriteTransferCount)
}
`, pid)
	out, err := s.runPSScript(script)
	if err != nil {
		return nil, fmt.Errorf("query process detail: %w", err)
	}
	kv := map[string]string{}
	for _, line := range strings.Split(normalizeCRLF(out), "\n") {
		line = strings.TrimRight(line, "\r")
		if idx := strings.Index(line, "="); idx > 0 {
			kv[line[:idx]] = line[idx+1:]
		}
	}
	if kv["pid"] == "" {
		return nil, fmt.Errorf("process %d not found", pid)
	}
	result := map[string]interface{}{"pid": pid}
	if v, err := strconv.Atoi(kv["ppid"]); err == nil {
		result["ppid"] = v
	}
	if v := kv["name"]; v != "" {
		result["name"] = v
	}
	result["state"] = kv["state"]
	if v, err := strconv.Atoi(kv["threads"]); err == nil {
		result["threads"] = v
	}
	if v := kv["exe"]; v != "" {
		result["exe"] = v
	}
	result["cmdline"] = kv["cmdline"]
	if v := kv["vmRss"]; v != "" {
		result["vmRss"] = v
	}
	if v := kv["vmSize"]; v != "" {
		result["vmSize"] = v
	}
	if v, err := strconv.ParseUint(kv["cpuTicks"], 10, 64); err == nil {
		result["cpuTicks"] = v
	}
	if v := kv["startTime"]; v != "" {
		result["startTime"] = v
	}
	io := map[string]interface{}{}
	for _, key := range []string{"rchar", "wchar"} {
		if v, err := strconv.ParseUint(kv[key], 10, 64); err == nil {
			io[key] = v
		}
	}
	if v, ok := io["rchar"]; ok {
		io["read_bytes"] = v
	}
	if v, ok := io["wchar"]; ok {
		io["write_bytes"] = v
	}
	if len(io) > 0 {
		result["io"] = io
	}
	return result, nil
}

func (s *MonitorSession) killProcessWindows(pid int, signal string) error {
	session, err := s.client.NewSession()
	if err != nil {
		return err
	}
	defer session.Close()
	// Windows has no POSIX signals; terminate the process tree-less PID.
	_ = signal
	return session.Run(fmt.Sprintf("taskkill /F /PID %d", pid))
}

// --- Ports ---

func (s *MonitorSession) getPortsWindows() ([]PortInfo, error) {
	session, err := s.client.NewSession()
	if err != nil {
		return nil, err
	}
	defer session.Close()
	out, err := session.Output("netstat -ano & echo __SPLIT__ & tasklist /fo csv /nh")
	if err != nil && len(out) == 0 {
		return nil, err
	}
	text := normalizeCRLF(out)
	parts := strings.SplitN(text, "__SPLIT__", 2)
	names := map[string]string{}
	if len(parts) > 1 {
		for _, line := range strings.Split(parts[1], "\n") {
			line = strings.TrimSpace(line)
			if !strings.HasPrefix(line, `"`) {
				continue
			}
			f := strings.Split(line, `","`)
			if len(f) < 2 {
				continue
			}
			image := strings.Trim(f[0], `"`)
			pid := strings.Trim(f[1], `"`)
			if image != "" && pid != "" {
				names[pid] = image
			}
		}
	}
	var ports []PortInfo
	for _, line := range strings.Split(parts[0], "\n") {
		f := strings.Fields(strings.TrimSpace(line))
		if len(f) < 4 {
			continue
		}
		proto := strings.ToUpper(f[0])
		if proto != "TCP" && proto != "UDP" {
			continue
		}
		localAddr := f[1]
		var state, pid string
		if proto == "TCP" {
			if len(f) < 5 {
				continue
			}
			state = f[3]
			pid = f[4]
		} else {
			state = "UNCONN"
			pid = f[3]
		}
		p := strings.ToLower(proto)
		if isIPv6AddrPort(localAddr) {
			p += "6"
		}
		proc := pid
		if n, ok := names[pid]; ok {
			proc = pid + "/" + n
		}
		if localAddr == "" {
			continue
		}
		ports = append(ports, PortInfo{
			Protocol:  p,
			LocalAddr: localAddr,
			State:     state,
			Process:   proc,
		})
	}
	return ports, nil
}

func isIPv6AddrPort(addrPort string) bool {
	if strings.HasPrefix(addrPort, "[") {
		return true
	}
	if idx := strings.LastIndex(addrPort, ":"); idx > 0 {
		return strings.Contains(addrPort[:idx], ":")
	}
	return false
}

// --- Disks ---

const windowsDisksScript = `
foreach ($d in @(Get-WmiObject Win32_LogicalDisk)) {
  if (-not $d.Size) { continue }
  $mount = [string]$d.DeviceID + '\'
  $serial = [string]$d.VolumeSerialNumber
  $fs = [string]$d.FileSystem
  Write-Output ([string]$d.DeviceID + [string][char]9 + [string]$d.DriveType + [string][char]9 + $mount + [string][char]9 + [string][int64]$d.Size + [string][char]9 + [string][int64]$d.FreeSpace + [string][char]9 + $fs + [string][char]9 + $serial)
}
`

func (s *MonitorSession) getDisksWindows() ([]DiskInfo, error) {
	out, err := s.runPSScript(windowsDisksScript)
	if err != nil {
		return nil, err
	}
	disks := []DiskInfo{}
	for _, line := range strings.Split(normalizeCRLF(out), "\n") {
		line = strings.TrimRight(line, "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		f := strings.Split(line, "\t")
		if len(f) < 7 {
			continue
		}
		total, _ := strconv.ParseUint(strings.TrimSpace(f[3]), 10, 64)
		free, _ := strconv.ParseUint(strings.TrimSpace(f[4]), 10, 64)
		usage := 0
		if total > 0 {
			usage = int(float64(total-free) / float64(total) * 100)
		}
		diskType := "part"
		switch strings.TrimSpace(f[1]) {
		case "2":
			diskType = "removable"
		case "4":
			diskType = "network"
		case "5":
			diskType = "rom"
		}
		disks = append(disks, DiskInfo{
			Name:       strings.TrimSpace(f[0]),
			Type:       diskType,
			MountPoint: strings.TrimSpace(f[2]),
			Size:       formatBytes(total),
			Total:      formatBytes(total),
			Used:       formatBytes(total - free),
			Usage:      usage,
			FSType:     strings.TrimSpace(f[5]),
			UUID:       strings.TrimSpace(f[6]),
			Media:      "-",
		})
	}
	return disks, nil
}

// --- Network cards ---

const windowsNetworkCardsScript = `
$adapters = @(Get-WmiObject Win32_NetworkAdapter)
foreach ($cfg in @(Get-WmiObject Win32_NetworkAdapterConfiguration)) {
  if (-not $cfg.IPEnabled) { continue }
  $name = [string]$cfg.Description
  $state = 'DOWN'
  $speed = '-'
  $cardType = 'Virtual'
  foreach ($ad in $adapters) {
    if ($ad.Index -eq $cfg.Index) {
      if ($ad.NetConnectionID) { $name = [string]$ad.NetConnectionID }
      if ($ad.NetConnectionStatus -eq 2) { $state = 'UP' }
      if ($ad.Speed -gt 0) { $speed = [string][int]($ad.Speed / 1000000) + ' Mbps' }
      if ($ad.PhysicalAdapter) { $cardType = 'Physical' }
      break
    }
  }
  $ips = @($cfg.IPAddress | Where-Object { $_ -match '[:.]' })
  Write-Output ($name + [string][char]9 + $state + [string][char]9 + [string]$cfg.MACAddress + [string][char]9 + $speed + [string][char]9 + $cardType + [string][char]9 + ($ips -join ','))
}
`

func (s *MonitorSession) getNetworkCardsWindows() ([]NetCardInfo, error) {
	out, err := s.runPSScript(windowsNetworkCardsScript)
	if err != nil {
		return nil, err
	}
	cards := []NetCardInfo{}
	for _, line := range strings.Split(normalizeCRLF(out), "\n") {
		line = strings.TrimRight(line, "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		f := strings.Split(line, "\t")
		if len(f) < 6 {
			continue
		}
		var ips []string
		if strings.TrimSpace(f[5]) != "" {
			for _, ip := range strings.Split(f[5], ",") {
				if ip = strings.TrimSpace(ip); ip != "" {
					ips = append(ips, ip)
				}
			}
		}
		cards = append(cards, NetCardInfo{
			Name:    strings.TrimSpace(f[0]),
			State:   strings.TrimSpace(f[1]),
			MAC:     strings.TrimSpace(f[2]),
			Speed:   strings.TrimSpace(f[3]),
			Type:    strings.TrimSpace(f[4]),
			IPAddrs: ips,
		})
	}
	return cards, nil
}

// --- Services ---

const windowsServicesScript = `
foreach ($s in @(Get-WmiObject Win32_Service)) {
  $dn = [string]$s.DisplayName
  $dn = $dn.Replace([string][char]9, ' ').Replace([string][char]13, ' ').Replace([string][char]10, ' ')
  $desc = [string]$s.Description
  $desc = $desc.Replace([string][char]9, ' ').Replace([string][char]13, ' ').Replace([string][char]10, ' ')
  Write-Output ([string]$s.Name + [string][char]9 + [string]$s.State + [string][char]9 + [string]$s.StartMode + [string][char]9 + $dn + [string][char]9 + $desc + [string][char]9 + [string]$s.ProcessId)
}
`

func windowsServiceActive(state string) string {
	switch strings.ToLower(strings.ReplaceAll(strings.TrimSpace(state), " ", "")) {
	case "running":
		return "active"
	case "stopped":
		return "inactive"
	default:
		return strings.ToLower(strings.TrimSpace(state))
	}
}

func windowsServiceEnabled(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "auto":
		return "enabled"
	case "disabled":
		return "disabled"
	case "manual":
		return "manual"
	default:
		return strings.ToLower(strings.TrimSpace(mode))
	}
}

func (s *MonitorSession) getServicesWindows() ([]ServiceInfo, error) {
	out, err := s.runPSScript(windowsServicesScript)
	if err != nil {
		return nil, err
	}
	services := []ServiceInfo{}
	for _, line := range strings.Split(normalizeCRLF(out), "\n") {
		line = strings.TrimRight(line, "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		f := strings.Split(line, "\t")
		if len(f) < 5 {
			continue
		}
		services = append(services, ServiceInfo{
			Name:        strings.TrimSpace(f[0]),
			Load:        "loaded",
			Active:      windowsServiceActive(f[1]),
			Sub:         strings.TrimSpace(f[1]),
			Description: strings.TrimSpace(f[4]),
			Enabled:     windowsServiceEnabled(f[2]),
		})
	}
	return services, nil
}

func (s *MonitorSession) getServiceDetailWindows(name string) (map[string]string, error) {
	if !validUnitName(name) {
		return nil, fmt.Errorf("invalid unit name: %s", name)
	}
	script := fmt.Sprintf(`
$s = Get-WmiObject Win32_Service -Filter "Name='%s'"
if ($s) {
  $desc = [string]$s.Description
  $desc = $desc.Replace([string][char]13, ' ').Replace([string][char]10, ' ')
  Write-Output ('Description=' + $desc)
  Write-Output 'LoadState=loaded'
  Write-Output ('SubState=' + [string]$s.State)
  Write-Output ('StartMode=' + [string]$s.StartMode)
  Write-Output ('ExecMainPID=' + [string]$s.ProcessId)
}
`, name)
	out, err := s.runPSScript(script)
	if err != nil {
		return nil, err
	}
	props := map[string]string{}
	for _, line := range strings.Split(normalizeCRLF(out), "\n") {
		line = strings.TrimRight(line, "\r")
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		props[key] = value
	}
	if _, ok := props["SubState"]; !ok {
		return nil, fmt.Errorf("service not found: %s", name)
	}
	result := map[string]string{
		"Description":   props["Description"],
		"LoadState":     props["LoadState"],
		"ActiveState":   windowsServiceActive(props["SubState"]),
		"SubState":      props["SubState"],
		"UnitFileState": windowsServiceEnabled(props["StartMode"]),
	}
	if v := props["ExecMainPID"]; v != "" && v != "0" {
		result["ExecMainPID"] = v
	}
	return result, nil
}

func (s *MonitorSession) serviceActionWindows(name, action string) error {
	if !validUnitName(name) {
		return fmt.Errorf("invalid unit name: %s", name)
	}
	if !validServiceAction(action) {
		return fmt.Errorf("invalid action: %s", action)
	}
	var cmd string
	switch action {
	case "start":
		cmd = "Start-Service -Name '" + name + "' -ErrorAction Stop"
	case "stop":
		cmd = "Stop-Service -Name '" + name + "' -Force -ErrorAction Stop"
	case "restart":
		cmd = "Stop-Service -Name '" + name + "' -Force -ErrorAction Stop; Start-Service -Name '" + name + "' -ErrorAction Stop"
	case "enable":
		cmd = "Set-Service -Name '" + name + "' -StartupType Automatic -ErrorAction Stop"
	case "disable":
		cmd = "Set-Service -Name '" + name + "' -StartupType Disabled -ErrorAction Stop"
	}
	script := "try { " + cmd + " } catch { Write-Output $_.Exception.Message; exit 1 }"
	out, err := s.runPSScriptCombined(script)
	if err != nil {
		msg := strings.TrimSpace(normalizeCRLF(out))
		if msg == "" {
			msg = err.Error()
		}
		return fmt.Errorf("%s %s: %s", action, name, msg)
	}
	return nil
}

// --- Devices ---

const windowsDevicesScript = `
foreach ($d in @(Get-WmiObject Win32_PnPEntity)) {
  if (-not $d.PNPClass) { continue }
  $name = [string]$d.Name
  $name = $name.Replace([string][char]9, ' ').Replace([string][char]13, ' ').Replace([string][char]10, ' ')
  $vendor = [string]$d.Manufacturer
  $vendor = $vendor.Replace([string][char]9, ' ').Replace([string][char]13, ' ').Replace([string][char]10, ' ')
  $drv = [string]$d.Service
  Write-Output ([string]$d.DeviceID + [string][char]9 + [string]$d.PNPClass + [string][char]9 + $name + [string][char]9 + $vendor + [string][char]9 + $drv)
}
`

func windowsDeviceCategory(cls string) string {
	switch strings.ToLower(strings.TrimSpace(cls)) {
	case "net", "bluetooth":
		return "network"
	case "diskdrive", "volume", "scsiadapter", "hdc", "cdrom", "nvme":
		return "storage"
	case "display", "monitor", "media", "audioendpoint", "camera":
		return "display"
	case "processor":
		return "processor"
	case "memory", "ram":
		return "memory"
	case "usb", "pci", "system", "computer":
		return "bus"
	}
	return "other"
}

func (s *MonitorSession) getDevicesWindows() ([]DeviceInfo, error) {
	out, err := s.runPSScript(windowsDevicesScript)
	if err != nil {
		return nil, err
	}
	devices := []DeviceInfo{}
	for _, line := range strings.Split(normalizeCRLF(out), "\n") {
		line = strings.TrimRight(line, "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		f := strings.Split(line, "\t")
		if len(f) < 5 {
			continue
		}
		cls := strings.TrimSpace(f[1])
		devices = append(devices, DeviceInfo{
			Category: windowsDeviceCategory(cls),
			ID:       strings.TrimSpace(f[0]),
			Class:    cls,
			Vendor:   strings.TrimSpace(f[3]),
			Product:  strings.TrimSpace(f[2]),
			Driver:   strings.TrimSpace(f[4]),
		})
	}
	return devices, nil
}

// --- Hardware health ---

const windowsHardwareFruScript = `
$cs = Get-WmiObject Win32_ComputerSystem
$bios = Get-WmiObject Win32_BIOS
Write-Output ('product=' + [string]$cs.Model)
Write-Output ('manufacturer=' + [string]$cs.Manufacturer)
Write-Output ('serial=' + [string]$bios.SerialNumber)
Write-Output ('partNumber=' + [string]$cs.SystemFamily)
`

func (s *MonitorSession) getHardwareFruWindows() (*FruInfo, error) {
	out, err := s.runPSScript(windowsHardwareFruScript)
	if err != nil {
		return nil, err
	}
	kv := map[string]string{}
	for _, line := range strings.Split(normalizeCRLF(out), "\n") {
		line = strings.TrimRight(line, "\r")
		if idx := strings.Index(line, "="); idx > 0 {
			kv[line[:idx]] = strings.TrimSpace(line[idx+1:])
		}
	}
	return &FruInfo{
		Product:      kv["product"],
		Manufacturer: kv["manufacturer"],
		Serial:       kv["serial"],
		PartNumber:   kv["partNumber"],
	}, nil
}

const windowsHardwareLanScript = `
foreach ($n in @(Get-WmiObject Win32_NetworkAdapterConfiguration -Filter "IPEnabled=TRUE")) {
  if (-not $n.DefaultIPGateway -or $n.DefaultIPGateway.Count -eq 0) { continue }
  $ip = ''
  $mask = ''
  $addrs = @($n.IPAddress)
  $masks = @($n.IPSubnet)
  for ($i = 0; $i -lt $addrs.Count; $i++) {
    if ($addrs[$i] -match '^\d+\.\d+\.\d+\.\d+$') {
      $ip = [string]$addrs[$i]
      if ($i -lt $masks.Count) { $mask = [string]$masks[$i] }
      break
    }
  }
  Write-Output ('ip=' + $ip)
  Write-Output ('mask=' + $mask)
  Write-Output ('mac=' + [string]$n.MACAddress)
  Write-Output ('gateway=' + [string]$n.DefaultIPGateway[0])
  break
}
`

func (s *MonitorSession) getHardwareLanWindows() ([]LanField, error) {
	out, err := s.runPSScript(windowsHardwareLanScript)
	if err != nil {
		return nil, err
	}
	kv := map[string]string{}
	for _, line := range strings.Split(normalizeCRLF(out), "\n") {
		line = strings.TrimRight(line, "\r")
		if idx := strings.Index(line, "="); idx > 0 {
			kv[line[:idx]] = strings.TrimSpace(line[idx+1:])
		}
	}
	var fields []LanField
	if v := kv["ip"]; v != "" {
		fields = append(fields, LanField{Key: "IP Address", Value: v})
	}
	if v := kv["mask"]; v != "" {
		fields = append(fields, LanField{Key: "Subnet Mask", Value: v})
	}
	if v := kv["mac"]; v != "" {
		fields = append(fields, LanField{Key: "MAC Address", Value: v})
	}
	if v := kv["gateway"]; v != "" {
		fields = append(fields, LanField{Key: "Default Gateway IP", Value: v})
	}
	return fields, nil
}
