package session

import (
	"encoding/json"
	"fmt"
	"math"
	"net"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ys-ll/uniterm/backend/log"
	"golang.org/x/crypto/ssh"
)

type cpuSample struct{ total, idle uint64 }

type netSample struct{ rx, tx uint64 }

// Monitor metrics poll interval in seconds. Network byte rates are computed
// from deltas over this window and divided by it to yield bytes/second.
const performancePollSec = 3

type monitorState struct {
	lastCpuTotal  uint64
	lastCpuIdle   uint64
	lastCpuUser   uint64
	lastCpuSystem uint64
	lastCpuIowait uint64
	lastNetRx     uint64
	lastNetTx     uint64
	hasPrev       bool

	// cpuAbsPct indicates the CPU section reports absolute percentages that
	// should be used directly (macOS: no cumulative tick source) instead of
	// the delta-between-samples calculation used on Linux.
	cpuAbsPct bool

	// Per-core and per-interface deltas for the expandable detail lists.
	lastPerCpu      map[int]cpuSample
	lastNetPerIface map[string]netSample

	// Separate counters for collectProcesses so overview mode
	// (performance + processes each tick) cannot corrupt deltas.
	lastProcCpuTotal uint64
	lastProcCpuIdle  uint64
	hasProcPrev      bool

	// Per-process cumulative CPU time (100ns) and sample timestamp for the
	// Windows process list, where CPU% is derived from deltas in Go.
	lastProcCpu   map[int]uint64
	lastProcCpuAt time.Time
	lastProcCores int
}

type PortInfo struct {
	Protocol  string `json:"protocol"`
	LocalAddr string `json:"localAddr"`
	State     string `json:"state"`
	Process   string `json:"process"`
}

type DiskInfo struct {
	Name       string `json:"name"`
	Type       string `json:"type"`
	Size       string `json:"size"`
	MountPoint string `json:"mountPoint"`
	Used       string `json:"used"`
	Total      string `json:"total"`
	Usage      int    `json:"usage"`
	Media      string `json:"media"`
	FSType     string `json:"fsType"`
	UUID       string `json:"uuid"`
	Vendor     string `json:"vendor"`
	Model      string `json:"model"`
}

type NetCardInfo struct {
	Name       string   `json:"name"`
	State      string   `json:"state"`
	MAC        string   `json:"mac"`
	Speed      string   `json:"speed"`
	Type       string   `json:"type"`
	BondMaster string   `json:"bondMaster"`
	BondSlaves []string `json:"bondSlaves"`
	IPAddrs    []string `json:"ipAddrs"`
}

// Monitor display sections. Disabled sections are skipped by the poll loop
// (their remote commands are not sent, reducing load on the node) and left
// out of the emitted payload. Unknown keys / an empty map mean enabled.
var monitorSections = []string{"cpu", "allCpu", "memory", "network", "allNet", "disk"}

type MonitorSession struct {
	baseSession
	client *ssh.Client
	config ConnectionConfig
	// isWindows is set once during Connect when the remote is Windows
	// OpenSSH (or a Windows shell answers the platform probe). All collectors
	// branch on it to run PowerShell instead of POSIX shell commands.
	isWindows bool
	// isDarwin is set once during Connect when a POSIX probe reports Darwin
	// (macOS has no /proc or Linux tools, so it uses its own collectors).
	isDarwin  bool
	ticker    *time.Ticker
	quit      chan struct{}
	quitOnce  sync.Once
	state     monitorState
	activeTab string
	paused    bool
	sections  map[string]bool
	mu        sync.RWMutex
}

func NewMonitorSession(id string) *MonitorSession {
	return &MonitorSession{
		baseSession: baseSession{
			id:          id,
			sessionType: "monitor",
			status:      StatusDisconnected,
		},
		quit:      make(chan struct{}),
		activeTab: "performance",
	}
}

func (s *MonitorSession) SetActiveTab(tab string) {
	s.mu.Lock()
	s.activeTab = tab
	s.mu.Unlock()
}

func (s *MonitorSession) SetPaused(paused bool) {
	s.mu.Lock()
	s.paused = paused
	s.mu.Unlock()
}

func (s *MonitorSession) IsPaused() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.paused
}

func (s *MonitorSession) ActiveTab() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.activeTab
}

// SetMonitorSections toggles which display sections the poll loop collects.
// Keys are section names ("cpu", "allCpu", ...); missing keys stay enabled.
func (s *MonitorSession) SetMonitorSections(sections map[string]bool) {
	cloned := make(map[string]bool, len(sections))
	for _, k := range monitorSections {
		if v, ok := sections[k]; ok {
			cloned[k] = v
		} else {
			cloned[k] = true
		}
	}
	s.mu.Lock()
	s.sections = cloned
	s.mu.Unlock()
}

func (s *MonitorSession) sectionEnabled(name string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if len(s.sections) == 0 {
		return true
	}
	return s.sections[name]
}

func (s *MonitorSession) Connect(config ConnectionConfig) error {
	return connectWithAppendedOTP(config, s.connect)
}

func (s *MonitorSession) connect(config ConnectionConfig) error {
	s.setStatus(StatusConnecting)
	s.config = config
	s.title = fmt.Sprintf("%s@%s", config.User, config.Host)

	authMethods, cleanup, err := buildAuthMethodsWithCleanup(config)
	if err != nil {
		s.setStatus(StatusError)
		return err
	}
	defer cleanup()

	algoSet, _, err := resolveSSHAlgorithms(config.SSHAlgorithms)
	if err != nil {
		return err
	}
	clientConfig := &ssh.ClientConfig{
		User:              config.User,
		Auth:              authMethods,
		Timeout:           30 * time.Second,
		HostKeyCallback:   HostKeyCallback(config.Host, strconv.Itoa(config.Port), s.id),
		Config:            algoSet.config(),
		HostKeyAlgorithms: algoSet.HostKeys,
	}

	addr := net.JoinHostPort(config.Host, strconv.Itoa(config.Port))
	client, err := dialSSHTCP(addr, clientConfig, config.Proxy)
	if err != nil {
		s.setStatus(StatusError)
		return fmt.Errorf("ssh dial: %w", err)
	}

	s.client = client
	s.isWindows = detectWindowsRemote(client)
	if !s.isWindows {
		s.isDarwin = detectDarwinRemote(client)
	}
	remoteOS := "linux"
	if s.isWindows {
		remoteOS = remoteOSWindowsOpenSSH
	} else if s.isDarwin {
		remoteOS = remoteOSDarwin
	}
	log.Writef("monitor %s remote detected: sv=%q remoteOS=%q", s.ID(), client.ServerVersion(), remoteOS)
	s.setStatus(StatusConnected)

	go s.pushSystemInfo()

	s.ticker = time.NewTicker(performancePollSec * time.Second)
	go s.pollLoop()

	return nil
}

func (s *MonitorSession) pushSystemInfo() {
	info := s.collectSystemInfo()
	if info != nil {
		data, _ := json.Marshal(map[string]interface{}{
			"type":   "system",
			"system": info,
		})
		s.emitData(data)
	}
}

func (s *MonitorSession) collectSystemInfo() map[string]interface{} {
	if s.isWindows {
		return s.collectWindowsSystemInfo()
	}
	if s.isDarwin {
		return s.collectDarwinSystemInfo()
	}
	return s.collectSystemInfoPosix()
}

func (s *MonitorSession) pollLoop() {
	sysTicks := 0
	for {
		select {
		case <-s.quit:
			return
		case <-s.ticker.C:
			s.mu.RLock()
			tab := s.activeTab
			paused := s.paused
			s.mu.RUnlock()

			switch tab {
			case "performance":
				if !paused {
					s.collectPerformance()
				}
			case "processes":
				if !paused {
					s.collectProcesses()
				}
			case "overview":
				// Compact sidebar only renders the perf gauges (CPU/memory/
				// network/disk) and the system info card. It never consumes
				// the "processes" payload — collecting it here opened a
				// second SSH channel every 3s to run a full `ps -eo` whose
				// output was discarded by the frontend. Performance alone
				// covers every card the sidebar actually shows.
				if !paused {
					s.collectPerformance()
				}
			}

			// System info is otherwise one-shot at connect; refresh it
			// periodically (every 30s) so uptime and the other identity fields
			// keep updating instead of freezing.
			sysTicks++
			if sysTicks%(30/performancePollSec) == 0 {
				s.pushSystemInfo()
			}
		}
	}
}

// probePerformance runs the platform probe script for the enabled sections.
// POSIX hosts go through the /proc shell script; Windows hosts use a
// PowerShell script.
func (s *MonitorSession) probePerformance(cpuOn, memOn, diskOn, netOn, allCpu, allNet bool) ([]byte, error) {
	if s.isWindows {
		return s.runPSScript(buildWindowsPerformanceScript(cpuOn, memOn, diskOn, netOn, allCpu, allNet))
	}
	return s.probePerformancePosix(cpuOn, memOn, diskOn, netOn, allCpu, allNet)
}

func (s *MonitorSession) collectPerformance() {
	if s.isDarwin {
		s.collectDarwinPerformance()
		return
	}
	if s.isWindows {
		s.collectWindowsPerformance()
		return
	}
	cpuOn := s.sectionEnabled("cpu")
	memOn := s.sectionEnabled("memory")
	diskOn := s.sectionEnabled("disk")
	netOn := s.sectionEnabled("network")

	out, err := s.probePerformance(cpuOn, memOn, diskOn, netOn,
		s.sectionEnabled("allCpu") && cpuOn, s.sectionEnabled("allNet") && netOn)
	if err != nil {
		log.Writef("monitor %s performance poll failed: %v", s.ID(), err)
		return
	}
	s.assemblePerformance(string(out), cpuOn, memOn, diskOn, netOn)
}

// assemblePerformance parses the sectioned remote-script output (the same
// "---S:*---" / "---CORE---" / "---NETCARDS---" layout emitted by both the
// Linux and Darwin collectors) and emits the "performance" payload. Holding
// this in one place lets the Darwin collector reuse the identical gauges.
func (s *MonitorSession) assemblePerformance(out string, cpuOn, memOn, diskOn, netOn bool) {
	// Split the marker sections: "S:*" sections hold key=value lines, the
	// detail sections keep raw lines for their parsers.
	kv := map[string]map[string]string{}
	raw := map[string][]string{}
	cur := ""
	for _, line := range strings.Split(out, "\n") {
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
		if strings.HasPrefix(cur, "S:") {
			idx := strings.Index(line, "=")
			if idx <= 0 {
				continue
			}
			if kv[cur] == nil {
				kv[cur] = map[string]string{}
			}
			kv[cur][line[:idx]] = line[idx+1:]
		} else {
			raw[cur] = append(raw[cur], line)
		}
	}

	getU64 := func(sec, key string) uint64 {
		v, _ := strconv.ParseUint(strings.TrimSpace(kv[sec][key]), 10, 64)
		return v
	}
	getS := func(sec, key string) string {
		return strings.TrimSpace(kv[sec][key])
	}

	payload := map[string]interface{}{
		"type": "performance",
	}

	if cpuOn {
		cpuTotal := getU64("S:CPU", "cpu_total")
		cpuIdle := getU64("S:CPU", "cpu_idle")
		cpuUser := getU64("S:CPU", "cpu_user")
		cpuSystem := getU64("S:CPU", "cpu_system")
		cpuIowait := getU64("S:CPU", "cpu_iowait")
		cores := int(getU64("S:CPU", "cores"))

		// CPU usage: need delta between two samples (guard against uint64 underflow)
		cpuUsage := 0.0
		cpuUserPct := 0.0
		cpuSystemPct := 0.0
		cpuIowaitPct := 0.0
		if s.state.cpuAbsPct {
			// macOS reports absolute percentages already (cpu_total=100).
			cpuUsage = clampPct(100 - float64(cpuIdle))
			cpuUserPct = clampPct(float64(cpuUser))
			cpuSystemPct = clampPct(float64(cpuSystem))
		} else if s.state.hasPrev {
			if totalDiff, ok := uintDelta(cpuTotal, s.state.lastCpuTotal); ok && totalDiff > 0 {
				if idleDiff, ok := uintDelta(cpuIdle, s.state.lastCpuIdle); ok {
					cpuUsage = clampPct((float64(totalDiff) - float64(idleDiff)) / float64(totalDiff) * 100)
				}
				if userDiff, ok := uintDelta(cpuUser, s.state.lastCpuUser); ok {
					cpuUserPct = clampPct(float64(userDiff) / float64(totalDiff) * 100)
				}
				if sysDiff, ok := uintDelta(cpuSystem, s.state.lastCpuSystem); ok {
					cpuSystemPct = clampPct(float64(sysDiff) / float64(totalDiff) * 100)
				}
				if ioDiff, ok := uintDelta(cpuIowait, s.state.lastCpuIowait); ok {
					cpuIowaitPct = clampPct(float64(ioDiff) / float64(totalDiff) * 100)
				}
			}
		}

		// "Total CPU" style metric: usage x cores (as HexHub shows)
		cpuTotalPct := cpuUsage
		if cores > 0 {
			cpuTotalPct = cpuUsage * float64(cores)
		}

		load1, load5, load15 := 0.0, 0.0, 0.0
		if parts := strings.Fields(getS("S:CPU", "loadavg")); len(parts) >= 3 {
			load1, _ = strconv.ParseFloat(parts[0], 64)
			load5, _ = strconv.ParseFloat(parts[1], 64)
			load15, _ = strconv.ParseFloat(parts[2], 64)
		}

		payload["cpu"] = map[string]interface{}{
			"usage":     roundFloat(cpuUsage, 1),
			"total":     roundFloat(cpuTotalPct, 1),
			"user":      roundFloat(cpuUserPct, 1),
			"system":    roundFloat(cpuSystemPct, 1),
			"iowait":    roundFloat(cpuIowaitPct, 1),
			"cores":     cores,
			"processes": int(getU64("S:CPU", "processes")),
			"handles":   getU64("S:CPU", "handles"),
			"load1":     roundFloat(load1, 2),
			"load5":     roundFloat(load5, 2),
			"load15":    roundFloat(load15, 2),
		}

		s.state.lastCpuTotal = cpuTotal
		s.state.lastCpuIdle = cpuIdle
		s.state.lastCpuUser = cpuUser
		s.state.lastCpuSystem = cpuSystem
		s.state.lastCpuIowait = cpuIowait
	}

	if memOn {
		memTotal := getU64("S:MEM", "mem_total")
		memAvail := getU64("S:MEM", "mem_avail")
		memUsage := 0.0
		if memTotal > 0 {
			memUsage = float64(memTotal-memAvail) / float64(memTotal) * 100
		}
		swapTotal := getU64("S:MEM", "swap_total")
		swapFree := getU64("S:MEM", "swap_free")
		if raw := getS("S:MEM", "swap_usage"); raw != "" {
			if total, free, ok := parseDarwinSwapUsageKB(raw); ok {
				swapTotal, swapFree = total, free
			}
		}
		swapUsage := 0.0
		if swapTotal > 0 {
			swapUsage = float64(swapTotal-swapFree) / float64(swapTotal) * 100
		}
		payload["memory"] = map[string]interface{}{
			"total":   roundFloat(float64(memTotal)/1024/1024, 2),
			"used":    roundFloat(float64(memTotal-memAvail)/1024/1024, 2),
			"free":    roundFloat(float64(memAvail)/1024/1024, 2),
			"usage":   roundFloat(memUsage, 1),
			"cached":  roundFloat(float64(getU64("S:MEM", "mem_cached"))/1024/1024, 2),
			"buffers": roundFloat(float64(getU64("S:MEM", "mem_buffers"))/1024/1024, 2),
		}
		payload["swap"] = map[string]interface{}{
			"total": roundFloat(float64(swapTotal)/1024/1024, 2),
			"used":  roundFloat(float64(swapTotal-swapFree)/1024/1024, 2),
			"usage": roundFloat(swapUsage, 1),
		}
	}

	if diskOn {
		// The probe script reports KB figures summed over every unique /dev
		// filesystem; convert them to bytes for the human formatting.
		diskTotalKB := getU64("S:DISK", "disk_total")
		diskUsedKB := getU64("S:DISK", "disk_used")
		payload["disk"] = map[string]interface{}{
			"total": formatBytes(diskTotalKB * 1024),
			"used":  formatBytes(diskUsedKB * 1024),
			"usage": int(getU64("S:DISK", "disk_usage")),
		}
	}

	if netOn {
		netRx := getU64("S:NET", "net_rx")
		netTx := getU64("S:NET", "net_tx")
		netRxRate := uint64(0)
		netTxRate := uint64(0)
		if s.state.hasPrev {
			if netRx >= s.state.lastNetRx {
				netRxRate = uint64(math.Round(float64(netRx-s.state.lastNetRx) / performancePollSec))
			}
			if netTx >= s.state.lastNetTx {
				netTxRate = uint64(math.Round(float64(netTx-s.state.lastNetTx) / performancePollSec))
			}
		}
		payload["network"] = map[string]interface{}{
			"rx":      netRxRate,
			"tx":      netTxRate,
			"rxTotal": netRx,
			"txTotal": netTx,
		}
		s.state.lastNetRx = netRx
		s.state.lastNetTx = netTx
	}

	if s.sectionEnabled("allCpu") && s.sectionEnabled("cpu") {
		if cpus := s.computePerCore(strings.Join(raw["CORE"], "\n")); len(cpus) > 0 {
			payload["cpus"] = cpus
		}
	}
	if s.sectionEnabled("allNet") && s.sectionEnabled("network") {
		if nets := s.computePerNic(strings.Join(raw["NETCARDS"], "\n")); len(nets) > 0 {
			payload["nets"] = nets
		}
	}

	jsonData, _ := json.Marshal(payload)
	s.emitData(jsonData)

	s.state.hasPrev = true
}

// computePerCore turns the "---CORE---" subsection (one /proc/stat cpuN line
// per core) into per-core usage percentages using delta-with-previous-sample.
func (s *MonitorSession) computePerCore(corePart string) []map[string]interface{} {
	if s.state.lastPerCpu == nil {
		s.state.lastPerCpu = map[int]cpuSample{}
	}
	next := map[int]cpuSample{}
	usage := map[int]float64{}
	for _, line := range strings.Split(corePart, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "cpu") {
			continue
		}
		f := strings.Fields(line)
		if len(f) < 9 {
			continue
		}
		core, err := strconv.Atoi(strings.TrimPrefix(f[0], "cpu"))
		if err != nil {
			continue
		}
		var total uint64
		for i := 1; i <= 8; i++ {
			n, _ := strconv.ParseUint(f[i], 10, 64)
			total += n
		}
		idle, _ := strconv.ParseUint(f[4], 10, 64)
		if prev, ok := s.state.lastPerCpu[core]; ok && total >= prev.total {
			if diff := total - prev.total; diff > 0 {
				idleDiff := uint64(0)
				if idle >= prev.idle {
					idleDiff = idle - prev.idle
				}
				if idleDiff > diff {
					idleDiff = diff
				}
				usage[core] = clampPct(float64(diff-idleDiff) / float64(diff) * 100)
			}
		}
		next[core] = cpuSample{total: total, idle: idle}
	}
	s.state.lastPerCpu = next

	keys := make([]int, 0, len(usage))
	for k := range usage {
		keys = append(keys, k)
	}
	sort.Ints(keys)
	result := make([]map[string]interface{}, 0, len(keys))
	for _, k := range keys {
		result = append(result, map[string]interface{}{"core": k, "usage": roundFloat(usage[k], 1)})
	}
	return result
}

// computePerNic turns the "---NET---" subsection ("name rx rx tx") into
// per-interface byte counters and rates, skipping loopback.
func (s *MonitorSession) computePerNic(netPart string) []map[string]interface{} {
	if s.state.lastNetPerIface == nil {
		s.state.lastNetPerIface = map[string]netSample{}
	}
	type netStats struct {
		rateRx, rateTx, rxTotal, txTotal uint64
	}
	items := map[string]netStats{}
	next := map[string]netSample{}
	for _, line := range strings.Split(netPart, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var f []string
		if strings.Contains(line, "\t") {
			// Windows adapter names contain spaces, so the tab-separated
			// format keeps name/rx/tx unambiguous.
			f = strings.Split(line, "\t")
		} else {
			f = strings.Fields(line)
		}
		if len(f) < 3 {
			continue
		}
		name := strings.TrimSpace(f[0])
		rx, _ := strconv.ParseUint(f[1], 10, 64)
		tx, _ := strconv.ParseUint(f[2], 10, 64)
		rateRx, rateTx := uint64(0), uint64(0)
		if prev, ok := s.state.lastNetPerIface[name]; ok {
			if rx >= prev.rx {
				rateRx = uint64(math.Round(float64(rx-prev.rx) / performancePollSec))
			}
			if tx >= prev.tx {
				rateTx = uint64(math.Round(float64(tx-prev.tx) / performancePollSec))
			}
		}
		next[name] = netSample{rx: rx, tx: tx}
		items[name] = netStats{rateRx: rateRx, rateTx: rateTx, rxTotal: rx, txTotal: tx}
	}
	s.state.lastNetPerIface = next

	// Stable order: sort NIC names alphabetically for the detail list.
	names := make([]string, 0, len(items))
	for n := range items {
		names = append(names, n)
	}
	sort.Strings(names)
	result := make([]map[string]interface{}, 0, len(names))
	for _, name := range names {
		st := items[name]
		result = append(result, map[string]interface{}{
			"name": name, "rx": st.rateRx, "tx": st.rateTx, "rxTotal": st.rxTotal, "txTotal": st.txTotal,
		})
	}
	return result
}

func (s *MonitorSession) collectProcesses() {
	if s.isWindows {
		s.collectProcessesWindows()
		return
	}
	s.collectProcessesPosix()
}

func (s *MonitorSession) GetProcessDetail(pid int) (map[string]interface{}, error) {
	if s.isWindows {
		return s.getProcessDetailWindows(pid)
	}
	return s.GetProcessDetailPosix(pid)
}

func (s *MonitorSession) KillProcess(pid int, signal string) error {
	if s.isWindows {
		return s.killProcessWindows(pid, signal)
	}
	return s.KillProcessPosix(pid, signal)
}

func (s *MonitorSession) GetPorts() ([]PortInfo, error) {
	if s.isWindows {
		return s.getPortsWindows()
	}
	return s.GetPortsPosix()
}

func (s *MonitorSession) GetDisks() ([]DiskInfo, error) {
	if s.isWindows {
		return s.getDisksWindows()
	}
	if s.isDarwin {
		return s.collectDarwinDisks()
	}
	return s.GetDisksPosix()
}

func (s *MonitorSession) GetNetworkCards() ([]NetCardInfo, error) {
	if s.isWindows {
		return s.getNetworkCardsWindows()
	}
	if s.isDarwin {
		return s.getNetworkCardsDarwin()
	}
	return s.GetNetworkCardsPosix()
}

func roundFloat(v float64, prec int) float64 {
	p := math.Pow(10, float64(prec))
	return math.Round(v*p) / p
}

// uintDelta returns cur-prev when counters moved forward; false on wrap/reset.
func uintDelta(cur, prev uint64) (uint64, bool) {
	if cur < prev {
		return 0, false
	}
	return cur - prev, true
}

func clampPct(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}

func formatBytes(bytes uint64) string {
	if bytes == 0 {
		return "0 B"
	}
	const k = 1024
	sizes := []string{"B", "KB", "MB", "GB", "TB"}
	i := 0
	f := float64(bytes)
	for f >= k && i < len(sizes)-1 {
		f /= k
		i++
	}
	return fmt.Sprintf("%.1f %s", f, sizes[i])
}

func (s *MonitorSession) Write(data []byte) error {
	return nil
}

func (s *MonitorSession) Disconnect() error {
	s.quitOnce.Do(func() {
		close(s.quit)
	})
	if s.ticker != nil {
		s.ticker.Stop()
	}
	if s.client != nil {
		s.client.Close()
	}
	s.setStatus(StatusDisconnected)
	return nil
}

func (s *MonitorSession) Resize(cols, rows int) error {
	return nil
}

func (s *MonitorSession) IsConnected() bool {
	return s.Status() == StatusConnected
}

// --- Services / PCI devices / hardware health (systemctl, lspci, ipmitool, lm-sensors) ---

type ServiceInfo struct {
	Name        string `json:"name"`
	Load        string `json:"load"`
	Active      string `json:"active"`
	Sub         string `json:"sub"`
	Description string `json:"description"`
	Enabled     string `json:"enabled"`
}

// DeviceInfo is one row of the hardware devices tab. lshw is the primary
// source (PCI + USB + NVMe disks); lspci is the fallback (PCI only). Category
// is a display grouping key ("processor", "memory", "storage", "network",
// "display", "bus", "other") localized in the frontend.
type DeviceInfo struct {
	Category string `json:"category"`
	ID       string `json:"id"`
	Class    string `json:"class"`
	Vendor   string `json:"vendor"`
	Product  string `json:"product"`
	Driver   string `json:"driver"`
	Serial   string `json:"serial"`
	Capacity string `json:"capacity"`
	Rev      string `json:"rev"`
}

type SensorInfo struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Unit   string `json:"unit"`
	Status string `json:"status"`
	Source string `json:"source"`
}

type FruInfo struct {
	Product      string `json:"product"`
	Manufacturer string `json:"manufacturer"`
	Serial       string `json:"serial"`
	PartNumber   string `json:"partNumber"`
}

// HardwareSensors is the readings half: IPMI sensor list.
type HardwareSensors struct {
	Sensors []SensorInfo `json:"sensors"`
	HasIpmi bool         `json:"hasIpmi"`
}

// LanField is one ordered key/value row of `ipmitool lan print` output.
type LanField struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

var serviceActionWhitelist = map[string]bool{
	"start": true, "stop": true, "restart": true, "enable": true, "disable": true,
}

func validServiceAction(action string) bool {
	return serviceActionWhitelist[action]
}

// validUnitName rejects anything but the characters a systemd unit name may
// contain, so a hostile name cannot escape the shell command.
var unitNameRe = regexp.MustCompile(`^[A-Za-z0-9@._\-]+$`)

func validUnitName(name string) bool {
	return unitNameRe.MatchString(name)
}

func (s *MonitorSession) GetServiceLogs(name string, lines int) (string, error) {
	if s.isWindows {
		return "", nil
	}
	return s.GetServiceLogsPosix(name, lines)
}

func (s *MonitorSession) GetServices() ([]ServiceInfo, error) {
	if s.isWindows {
		return s.getServicesWindows()
	}
	return s.GetServicesPosix()
}

func (s *MonitorSession) GetServiceDetail(name string) (map[string]string, error) {
	if s.isWindows {
		return s.getServiceDetailWindows(name)
	}
	return s.GetServiceDetailPosix(name)
}

func (s *MonitorSession) ServiceAction(name, action string) error {
	if s.isWindows {
		return s.serviceActionWindows(name, action)
	}
	return s.ServiceActionPosix(name, action)
}

func (s *MonitorSession) GetDevices() ([]DeviceInfo, error) {
	if s.isWindows {
		return s.getDevicesWindows()
	}
	return s.GetDevicesPosix()
}

func (s *MonitorSession) GetHardwareFru() (*FruInfo, error) {
	if s.isWindows {
		return s.getHardwareFruWindows()
	}
	return s.GetHardwareFruPosix()
}

func (s *MonitorSession) GetHardwareLan() ([]LanField, error) {
	if s.isWindows {
		return s.getHardwareLanWindows()
	}
	return s.GetHardwareLanPosix()
}

func (s *MonitorSession) GetHardwareSensors() (*HardwareSensors, error) {
	if s.isWindows {
		return &HardwareSensors{Sensors: []SensorInfo{}, HasIpmi: false}, nil
	}
	return s.GetHardwareSensorsPosix()
}
