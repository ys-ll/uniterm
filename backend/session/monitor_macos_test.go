package session

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"
)

const sampleDarwinNetstatIB = `Name  Mtu   Network       Address            Ipkts Ierrs     Ibytes    Opkts Oerrs     Obytes  Coll
lo0   16384 <Link#1>                         100     0     999999      100     0     888888     0
lo0   16384 127           localhost            100     -     999999      100     -     888888     -
en0   1500  <Link#12>   aa:bb:cc:dd:ee:ff     1000     0       2000      900     0       3000     0
en0   1500  192.168.1.0 192.168.1.10          1000     -       2000      900     -       3000     -
en0   1500  fe80::1      fe80::2              1000     -       2000      900     -       3000     -
en1   1500  <Link#13>   aa:bb:cc:dd:ee:00       50     0        400       40     0        500     0
en1   1500  fe80::3      fe80::4                50     -        400       40     -        500     -
`

func TestParseDarwinNetstatIBDedupesInterfaces(t *testing.T) {
	stats := parseDarwinNetstatIB(strings.Split(sampleDarwinNetstatIB, "\n"))
	if len(stats) != 2 {
		t.Fatalf("got %d interfaces, want 2: %+v", len(stats), stats)
	}
	if got := stats["en0"]; got.rx != 2000 || got.tx != 3000 {
		t.Fatalf("en0 = %+v, want rx=2000 tx=3000", got)
	}
	if got := stats["en1"]; got.rx != 400 || got.tx != 500 {
		t.Fatalf("en1 = %+v, want rx=400 tx=500", got)
	}
	if _, ok := stats["lo0"]; ok {
		t.Fatal("loopback must be excluded")
	}
}

func TestDarwinNetSections(t *testing.T) {
	got := darwinNetSections(strings.Split(sampleDarwinNetstatIB, "\n"), true)
	want := "---S:NET---\nnet_rx=2400\nnet_tx=3500\n---NETCARDS---\nen0 2000 3000\nen1 400 500\n"
	if got != want {
		t.Fatalf("darwinNetSections = %q, want %q", got, want)
	}
	withoutPerNic := darwinNetSections(strings.Split(sampleDarwinNetstatIB, "\n"), false)
	if strings.Contains(withoutPerNic, "---NETCARDS---") {
		t.Fatalf("NETCARDS must be omitted when allNet is off: %q", withoutPerNic)
	}
}

func TestParseDarwinSwapUsageKB(t *testing.T) {
	cases := []struct {
		name                string
		raw                 string
		wantTotal, wantFree uint64
		wantOK              bool
	}{
		{
			name:      "megabytes",
			raw:       "total = 1024.00M  used = 0.00M  free = 1024.00M  (encrypted)",
			wantTotal: 1024 * 1024,
			wantFree:  1024 * 1024,
			wantOK:    true,
		},
		{
			name:      "zero swap",
			raw:       "total = 0.00M  used = 0.00M  free = 0.00M  (encrypted)",
			wantTotal: 0,
			wantFree:  0,
			wantOK:    true,
		},
		{
			name:      "gigabytes and reuse",
			raw:       "total = 1.50G  used = 512.00M  free = 1.00G",
			wantTotal: 1536 * 1024,
			wantFree:  1024 * 1024,
			wantOK:    true,
		},
		{
			name:   "malformed",
			raw:    "unavailable",
			wantOK: false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			total, free, ok := parseDarwinSwapUsageKB(tc.raw)
			if ok != tc.wantOK {
				t.Fatalf("ok = %v, want %v", ok, tc.wantOK)
			}
			if total != tc.wantTotal || free != tc.wantFree {
				t.Fatalf("got total=%d free=%d, want total=%d free=%d", total, free, tc.wantTotal, tc.wantFree)
			}
		})
	}
}

func TestAssemblePerformanceDarwinAbsoluteCPUAndSwap(t *testing.T) {
	s := NewMonitorSession("darwin-test")
	s.state.cpuAbsPct = true
	s.state.hasPrev = true
	s.state.lastNetRx = 1000
	s.state.lastNetTx = 2000
	var emitted []byte
	s.onDataCallback = func(data []byte) { emitted = append(emitted, data...) }

	out := `---S:CPU---
cpu_total=100
cpu_idle=70
cpu_user=0
cpu_system=0
cpu_iowait=0
cores=8
processes=120
handles=0
loadavg=1.50 1.20 0.90
---S:MEM---
mem_total=8388608
mem_avail=2097152
mem_cached=1048576
mem_buffers=0
swap_usage=total = 2048.00M  used = 512.00M  free = 1536.00M  (encrypted)
---S:DISK---
disk_total=1048576
disk_used=524288
disk_usage=50
---S:NET---
net_rx=7000
net_tx=5000
---NETCARDS---
en0 7000 5000
`
	// First poll with cpuAbsPct must report usage immediately, without a
	// previous sample, and swap free must come from the vm.swapusage label.
	s.assemblePerformance(out, true, true, true, true)

	var payload map[string]interface{}
	if err := json.Unmarshal(emitted, &payload); err != nil {
		t.Fatalf("unmarshal payload: %v (%s)", err, emitted)
	}
	cpu := payload["cpu"].(map[string]interface{})
	if cpu["usage"] != 30.0 || cpu["total"] != 240.0 || cpu["cores"] != 8.0 {
		t.Fatalf("cpu = %+v, want usage=30 total=240 cores=8", cpu)
	}
	mem := payload["memory"].(map[string]interface{})
	if mem["total"] != 8.0 || mem["used"] != 6.0 || mem["free"] != 2.0 {
		t.Fatalf("memory = %+v, want total=8 used=6 free=2", mem)
	}
	swap := payload["swap"].(map[string]interface{})
	if swap["total"] != 2.0 || swap["used"] != 0.5 || swap["usage"] != 25.0 {
		t.Fatalf("swap = %+v, want total=2 used=0.5 usage=25", swap)
	}
	disk := payload["disk"].(map[string]interface{})
	if disk["total"] != "1.0 GB" || disk["used"] != "512.0 MB" || disk["usage"] != 50.0 {
		t.Fatalf("disk = %+v", disk)
	}
	net := payload["network"].(map[string]interface{})
	if net["rx"] != 2000.0 || net["tx"] != 1000.0 || net["rxTotal"] != 7000.0 || net["txTotal"] != 5000.0 {
		t.Fatalf("network = %+v, want rx=2000 tx=1000 totals=7000/5000", net)
	}
}

const sampleDarwinDF = `Filesystem     1024-blocks      Used Available Capacity Mounted on
/dev/disk3s1s1   482797652  10485760 371000000      3% /
devfs                  200       200         0    100% /dev
/dev/disk3s5     482797652 284000000 188000000     61% /System/Volumes/Data
/dev/disk3s6     482797652   2097152 371000000      1% /System/Volumes/VM
/dev/disk3s2     482797652   5242880 371000000      2% /System/Volumes/Preboot
/dev/disk4s1     100000000  20000000  80000000     20% /Volumes/My Disk
`

func TestDarwinDiskSummaryUsesDataVolumeWithoutDoubleCounting(t *testing.T) {
	rows := parseDarwinDFRows(strings.Split(sampleDarwinDF, "\n"))
	if len(rows) != 5 {
		t.Fatalf("parsed %d rows, want 5: %+v", len(rows), rows)
	}
	if rows[4].mount != "/Volumes/My Disk" {
		t.Fatalf("mount with spaces = %q", rows[4].mount)
	}
	got := darwinDiskSummaryFromRows(rows)
	wantTotal := uint64(482797652 + 100000000)
	wantUsed := uint64(284000000 + 20000000)
	wantUsage := int(wantUsed * 100 / wantTotal)
	want := "---S:DISK---\ndisk_total=" + strconv.FormatUint(wantTotal, 10) +
		"\ndisk_used=" + strconv.FormatUint(wantUsed, 10) +
		"\ndisk_usage=" + strconv.Itoa(wantUsage) + "\n"
	if got != want {
		t.Fatalf("summary = %q, want %q", got, want)
	}

	// Classic HFS layout has no Data volume: sum every local filesystem.
	legacy := parseDarwinDFRows([]string{
		"Filesystem 1024-blocks Used Available Capacity Mounted on",
		"/dev/disk0s2 200000000 50000000 150000000 25% /",
		"/dev/disk1s1 100000000 10000000 90000000 10% /Volumes/Backup",
	})
	gotLegacy := darwinDiskSummaryFromRows(legacy)
	if !strings.Contains(gotLegacy, "disk_total=300000000") || !strings.Contains(gotLegacy, "disk_used=60000000") {
		t.Fatalf("legacy summary = %q", gotLegacy)
	}
}

func TestParseDarwinDisksOutput(t *testing.T) {
	out := sampleDarwinDF + "__MOUNT__\n" +
		"/dev/disk3s1s1 on / (apfs, local, journaled, noatime, nobrowse)\n" +
		"/dev/disk3s5 on /System/Volumes/Data (apfs, local, journaled, noatime, nobrowse)\n" +
		"/dev/disk3s2 on /System/Volumes/Preboot (apfs, local, journaled, nobrowse)\n" +
		"/dev/disk4s1 on /Volumes/My Disk (hfs, local, nodev, nosuid, journaled)\n"
	disks := parseDarwinDisksOutput(out)
	if len(disks) != 3 {
		t.Fatalf("got %d disks, want 3: %+v", len(disks), disks)
	}
	byMount := map[string]DiskInfo{}
	for _, d := range disks {
		byMount[d.MountPoint] = d
	}
	root, ok := byMount["/"]
	if !ok {
		t.Fatal("missing root volume")
	}
	if root.Name != "/dev/disk3s1s1" || root.FSType != "apfs" || root.Type != "part" {
		t.Fatalf("root = %+v", root)
	}
	if root.Usage != 2 {
		t.Fatalf("root usage = %d, want 2", root.Usage)
	}
	data, ok := byMount["/System/Volumes/Data"]
	if !ok || data.FSType != "apfs" {
		t.Fatalf("data = %+v, ok=%v", data, ok)
	}
	backup, ok := byMount["/Volumes/My Disk"]
	if !ok {
		t.Fatalf("mount point with spaces missing: %+v", disks)
	}
	if backup.FSType != "hfs" || backup.Usage != 20 {
		t.Fatalf("backup = %+v, want hfs usage=20", backup)
	}
	if _, ok := byMount["/System/Volumes/Preboot"]; ok {
		t.Fatal("internal system volume should be filtered from the disk list")
	}
}

func TestParseDarwinSystemInfoOutput(t *testing.T) {
	out := `OS=macOS
VERSION=14.1 (23B74)
KERNEL=23.1.0
HOSTNAME=mac-mini
TIMEZONE=CST
ARCH=arm64
CPUMODEL=Apple M1
CORES=8
CPUFREQ=3200
MEMBYTES=17179869184
DISKTOTAL=460Gi
LOCALIP=192.168.1.10
UPTIME=7200
USER=dev
EPOCH=1700000000
`
	info := parseDarwinSystemInfoOutput(out)
	if info["os"] != "macOS" || info["version"] != "14.1 (23B74)" || info["hostname"] != "mac-mini" {
		t.Fatalf("identity fields = %+v", info)
	}
	if info["cores"] != 8 || info["memTotal"] != 16.0 {
		t.Fatalf("cores/memTotal = %+v", info)
	}
	if info["uptimeSec"] != int64(7200) || info["epochSec"] != int64(1700000000) {
		t.Fatalf("uptime/epoch = %+v", info)
	}
}

func TestParseDarwinIfconfig(t *testing.T) {
	out := `lo0: flags=8049<UP,LOOPBACK,RUNNING,MULTICAST> mtu 16384
	inet 127.0.0.1 netmask 0xff000000
en0: flags=8863<UP,BROADCAST,SMART,RUNNING,SIMPLEX,MULTICAST> mtu 1500
	ether aa:bb:cc:dd:ee:ff
	inet6 fe80::1%en0 prefixlen 64 secured scopeid 0x4
	inet 192.168.1.10 netmask 0xffffff00 broadcast 192.168.1.255
	status: active
utun0: flags=8051<UP,POINTOPOINT,RUNNING,MULTICAST> mtu 1380
	inet6 fe80::2%utun0 prefixlen 64 scopeid 0x5
	status: inactive
`
	cards := parseDarwinIfconfig(out)
	if len(cards) != 2 {
		t.Fatalf("got %d cards, want 2: %+v", len(cards), cards)
	}
	en0 := cards[0]
	if en0.Name != "en0" || en0.State != "UP" || en0.MAC != "aa:bb:cc:dd:ee:ff" || en0.Type != "Physical" {
		t.Fatalf("en0 = %+v", en0)
	}
	if len(en0.IPAddrs) != 2 || en0.IPAddrs[0] != "fe80::1" || en0.IPAddrs[1] != "192.168.1.10" {
		t.Fatalf("en0 ips = %+v", en0.IPAddrs)
	}
	utun := cards[1]
	if utun.Name != "utun0" || utun.State != "DOWN" || utun.Type != "Virtual" {
		t.Fatalf("utun0 = %+v", utun)
	}
}
