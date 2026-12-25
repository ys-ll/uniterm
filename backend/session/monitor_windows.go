package session

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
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
// pushes) forever.
const psCommandTimeout = 15 * time.Second

// runPS builds the encoded command and feeds it through stdin rather than
// -EncodedCommand: under Win32-OpenSSH the command line passes through
// cmd.exe and is capped at 8191 characters once base64-encoded. stdin is read
// by -Command -, which mis-parses multi-line compound statements, so the
// stdin content is a single-line Invoke-Expression wrapper around a base64
// copy of the original script.
func (s *MonitorSession) runPS(script string, combined bool) ([]byte, error) {
	session, err := s.client.NewSession()
	if err != nil {
		return nil, err
	}
	defer session.Close()
	encoded := encodePSCommand(script)
	session.Stdin = strings.NewReader("$s=[Text.Encoding]::Unicode.GetString([Convert]::FromBase64String('" + encoded + "'));Invoke-Expression $s\nexit\n")
	cmd := "powershell.exe -NoProfile -NonInteractive -WindowStyle Hidden -ExecutionPolicy Bypass -Command -"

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
	return normalizeWindowsPSResult(out, err)
}

// normalizeWindowsPSResult strips a leading UTF-8 BOM and tolerates
// Win32-OpenSSH closing a channel without an exit status when the script
// already produced output; the captured output is still valid in that case.
func normalizeWindowsPSResult(out []byte, err error) ([]byte, error) {
	out = bytes.TrimPrefix(out, []byte{0xEF, 0xBB, 0xBF})
	if err != nil {
		var exitMissing *ssh.ExitMissingError
		if errors.As(err, &exitMissing) && len(out) > 0 {
			return out, nil
		}
	}
	return out, err
}

func normalizeCRLF(out []byte) string {
	return strings.ReplaceAll(string(out), "\r\n", "\n")
}

// --- System info ---

const windowsSystemInfoScript = `
$os = Get-WmiObject Win32_OperatingSystem
$cpus = @(Get-WmiObject Win32_Processor)
$tz = Get-WmiObject Win32_TimeZone
$cores = 0
$freq = 0
$model = ''
foreach ($c in $cpus) {
  $cores += [int]$c.NumberOfLogicalProcessors
  if ($c.CurrentClockSpeed) { $freq = [int]$c.CurrentClockSpeed } elseif ($c.MaxClockSpeed) { $freq = [int]$c.MaxClockSpeed }
  if ($model -eq '' -and $c.Name) { $model = ([string]$c.Name).Trim() }
}
$diskBytes = 0.0
foreach ($d in @(Get-WmiObject Win32_LogicalDisk -Filter "DriveType=3")) {
  if ($d.Size) { $diskBytes += [double]$d.Size }
}
$ip = ''
foreach ($n in @(Get-WmiObject Win32_NetworkAdapterConfiguration -Filter "IPEnabled=TRUE")) {
  $hasGw = $false
  if ($n.DefaultIPGateway -and $n.DefaultIPGateway.Count -gt 0) { $hasGw = $true }
  if (-not $hasGw) { continue }
  foreach ($a in @($n.IPAddress)) {
    if ($a -match '^\d+\.\d+\.\d+\.\d+$' -and $a -notlike '127.*' -and $a -notlike '169.254.*') { $ip = $a; break }
  }
  if ($ip -ne '') { break }
}
if ($ip -eq '') {
  foreach ($n in @(Get-WmiObject Win32_NetworkAdapterConfiguration -Filter "IPEnabled=TRUE")) {
    foreach ($a in @($n.IPAddress)) {
      if ($a -match '^\d+\.\d+\.\d+\.\d+$' -and $a -notlike '127.*' -and $a -notlike '169.254.*') { $ip = $a; break }
    }
    if ($ip -ne '') { break }
  }
}
$uptime = 0
if ($os.LastBootUpTime) {
  $boot = $os.ConvertToDateTime($os.LastBootUpTime)
  $uptime = [int64]((Get-Date) - $boot).TotalSeconds
}
$epoch = [int64][double]::Parse((Get-Date -UFormat %s))
$user = [string]$env:USERNAME
if ($env:USERDOMAIN) { $user = [string]$env:USERDOMAIN + '\' + $user }
Write-Output ('os=' + [string]$os.Caption)
Write-Output ('version=' + [string]$os.Version)
Write-Output ('build=' + [string]$os.BuildNumber)
Write-Output ('hostname=' + [string]$env:COMPUTERNAME)
Write-Output ('timezone=' + [string]$tz.Caption)
Write-Output ('arch=' + [string]$env:PROCESSOR_ARCHITECTURE)
Write-Output ('cpuModel=' + $model)
Write-Output ('cores=' + [string]$cores)
Write-Output ('cpuFreq=' + [string]$freq)
Write-Output ('memTotalKB=' + [string][int64]$os.TotalVisibleMemorySize)
Write-Output ('diskTotalBytes=' + [string][int64]$diskBytes)
Write-Output ('localIP=' + $ip)
Write-Output ('uptimeSec=' + [string]$uptime)
Write-Output ('user=' + $user)
Write-Output ('epochSec=' + [string]$epoch)
`

func (s *MonitorSession) collectSystemInfoWindows() map[string]interface{} {
	out, err := s.runPSScript(windowsSystemInfoScript)
	if err != nil {
		log.Writef("monitor %s windows system info failed: %v", s.ID(), err)
		return nil
	}
	kv := map[string]string{}
	for _, line := range strings.Split(normalizeCRLF(out), "\n") {
		line = strings.TrimRight(line, "\r")
		if line == "" {
			continue
		}
		if idx := strings.Index(line, "="); idx > 0 {
			kv[line[:idx]] = strings.TrimSpace(line[idx+1:])
		}
	}
	cores, _ := strconv.Atoi(kv["cores"])
	memTotalKB, _ := strconv.ParseFloat(kv["memTotalKB"], 64)
	diskBytes, _ := strconv.ParseUint(kv["diskTotalBytes"], 10, 64)
	uptimeSec, _ := strconv.ParseInt(kv["uptimeSec"], 10, 64)
	epochSec, _ := strconv.ParseInt(kv["epochSec"], 10, 64)

	osName := kv["os"]
	if osName == "" {
		osName = "Windows"
	}
	version := kv["version"]
	if kv["build"] != "" {
		version = version + "." + kv["build"]
	}
	return map[string]interface{}{
		"os":        osName,
		"version":   version,
		"kernel":    kv["build"],
		"hostname":  kv["hostname"],
		"timezone":  kv["timezone"],
		"arch":      kv["arch"],
		"cpuModel":  kv["cpuModel"],
		"cores":     cores,
		"cpuFreq":   kv["cpuFreq"],
		"memTotal":  roundFloat(memTotalKB/1024/1024, 2),
		"diskTotal": formatBytes(diskBytes),
		"localIP":   kv["localIP"],
		"uptimeSec": uptimeSec,
		"user":      kv["user"],
		"epochSec":  epochSec,
	}
}

// --- Performance ---

func buildWindowsPerformanceScript(cpuOn, memOn, diskOn, netOn, allCpu, allNet bool) string {
	var b strings.Builder
	b.WriteString("$os = Get-WmiObject Win32_OperatingSystem\n")
	b.WriteString("$cores = 0\n")
	b.WriteString("foreach ($c in @(Get-WmiObject Win32_Processor)) { $cores += [int]$c.NumberOfLogicalProcessors }\n")
	b.WriteString("if ($cores -lt 1) { $cores = 1 }\n")

	if cpuOn {
		b.WriteString(`
$cpus = @(Get-WmiObject Win32_PerfRawData_PerfOS_Processor)
$total = $null
foreach ($c in $cpus) { if ($c.Name -eq '_Total') { $total = $c } }
if ($null -eq $total -and $cpus.Count -gt 0) { $total = $cpus[0] }
$procs = @(Get-Process)
$handles = 0
foreach ($p in $procs) { $handles += [int64]$p.HandleCount }
Write-Output '---S:CPU---'
Write-Output ('cpu_total=' + [string][int64]($total.Timestamp_Sys100NS))
Write-Output ('cpu_idle=' + [string][int64]($total.PercentIdleTime))
Write-Output ('cpu_user=' + [string][int64]($total.PercentUserTime))
Write-Output ('cpu_system=' + [string][int64]($total.PercentPrivilegedTime))
Write-Output 'cpu_iowait=0'
Write-Output ('cores=' + [string]$cores)
Write-Output ('processes=' + [string]$procs.Count)
Write-Output ('handles=' + [string]$handles)
Write-Output 'loadavg=0 0 0'
`)
	}
	if allCpu && cpuOn {
		b.WriteString(`
Write-Output '---CORE---'
$ts = [double]$total.Timestamp_Sys100NS
foreach ($c in $cpus) {
  if ($c.Name -eq '_Total') { continue }
  $u = [double]$c.PercentUserTime
  $s = [double]$c.PercentPrivilegedTime
  $id = [double]$c.PercentIdleTime
  $other = $ts - $u - $s - $id
  if ($other -lt 0) { $other = 0 }
  Write-Output ('cpu' + $c.Name + ' ' + [string][int64]$u + ' 0 ' + [string][int64]$s + ' ' + [string][int64]$id + ' ' + [string][int64]$other + ' 0 0 0')
}
`)
	}
	if memOn {
		b.WriteString(`
$mem = Get-WmiObject Win32_PerfRawData_PerfOS_Memory
Write-Output '---S:MEM---'
Write-Output ('mem_total=' + [string][int64]$os.TotalVisibleMemorySize)
$avail = [int64]$mem.AvailableKBytes
if ($avail -le 0) { $avail = [int64]$os.FreePhysicalMemory }
Write-Output ('mem_avail=' + [string]$avail)
$cached = [int64](([double]$mem.StandbyCacheCoreBytes + [double]$mem.StandbyCacheNormalPriorityBytes + [double]$mem.StandbyCacheReserveBytes) / 1024)
Write-Output ('mem_cached=' + [string]$cached)
Write-Output 'mem_buffers=0'
$swapTotal = [double]$os.TotalVirtualMemorySize - [double]$os.TotalVisibleMemorySize
if ($swapTotal -lt 0) { $swapTotal = 0 }
$swapUsed = ([double]$os.TotalVirtualMemorySize - [double]$os.FreeVirtualMemory) - ([double]$os.TotalVisibleMemorySize - [double]$os.FreePhysicalMemory)
if ($swapUsed -lt 0) { $swapUsed = 0 }
if ($swapUsed -gt $swapTotal) { $swapUsed = $swapTotal }
Write-Output ('swap_total=' + [string][int64]$swapTotal)
Write-Output ('swap_free=' + [string][int64]($swapTotal - $swapUsed))
`)
	}
	if diskOn {
		b.WriteString(`
$diskTotal = 0.0
$diskFree = 0.0
foreach ($d in @(Get-WmiObject Win32_LogicalDisk -Filter "DriveType=3")) {
  if ($d.Size) { $diskTotal += [double]$d.Size; $diskFree += [double]$d.FreeSpace }
}
$diskUsage = 0
if ($diskTotal -gt 0) { $diskUsage = [int](($diskTotal - $diskFree) / $diskTotal * 100) }
Write-Output '---S:DISK---'
Write-Output ('disk_total=' + [string][int64]($diskTotal / 1024))
Write-Output ('disk_used=' + [string][int64](($diskTotal - $diskFree) / 1024))
Write-Output ('disk_usage=' + [string]$diskUsage)
`)
	}
	if netOn {
		b.WriteString(`
$rx = 0.0
$tx = 0.0
$netLines = @()
foreach ($n in @(Get-WmiObject Win32_PerfRawData_Tcpip_NetworkInterface)) {
  if ($n.Name -match '(?i)isatap|teredo|loopback|pseudo') { continue }
  $r = [double]$n.BytesReceivedPersec
  $t = [double]$n.BytesSentPersec
  $rx += $r
  $tx += $t
  $netLines += ($n.Name + [string][char]9 + [string][int64]$r + [string][char]9 + [string][int64]$t)
}
Write-Output '---S:NET---'
Write-Output ('net_rx=' + [string][int64]$rx)
Write-Output ('net_tx=' + [string][int64]$tx)
`)
	}
	if allNet && netOn {
		b.WriteString(`
Write-Output '---NETCARDS---'
foreach ($l in $netLines) { Write-Output $l }
`)
	}
	return b.String()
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
