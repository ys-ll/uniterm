package netscan

import (
	"net"
	"strconv"
	"strings"
)

// LocalSubnet describes the /24 subnet of the primary outbound interface.
type LocalSubnet struct {
	// Base is the first three octets joined by dots, e.g. "192.168.60".
	Base string `json:"base"`
	// LastOctet is this machine's own last octet within the subnet.
	LastOctet int `json:"lastOctet"`
}

// DetectLocalSubnet finds the /24 subnet to prefill in the scanner and splits
// it into the first three octets plus the machine's own last octet, so the UI
// can offer a Moba-style base + last-octet-range input.
//
// A broadcast-capable (Ethernet/Wi-Fi) interface is preferred over the default
// route: point-to-point links such as macOS ppp0 or utun VPN tunnels have no
// ARP table, so a scan of their /24 could never fill in MAC addresses. The UDP
// dial trick (no packet is sent) remains the fallback when no such interface
// has an IPv4 address.
func DetectLocalSubnet() (LocalSubnet, error) {
	if ip := broadcastIPv4(); ip != nil {
		return subnetOf(ip), nil
	}
	conn, err := net.Dial("udp", "8.8.8.8:80")
	if err != nil {
		return LocalSubnet{}, err
	}
	defer conn.Close()

	ip := conn.LocalAddr().(*net.UDPAddr).IP.To4()
	if ip == nil {
		return LocalSubnet{}, errNoIPv4
	}
	return subnetOf(ip), nil
}

// broadcastIPv4 returns the IPv4 address of the first up, non-loopback,
// non-point-to-point interface — i.e. one that actually has a link-layer
// (ARP) table.
func broadcastIPv4() net.IP {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 ||
			iface.Flags&net.FlagPointToPoint != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipnet, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			if ip := ipnet.IP.To4(); ip != nil && !ip.IsLinkLocalUnicast() {
				return ip
			}
		}
	}
	return nil
}

func subnetOf(ip net.IP) LocalSubnet {
	base := strings.Join([]string{
		strconv.Itoa(int(ip[0])),
		strconv.Itoa(int(ip[1])),
		strconv.Itoa(int(ip[2])),
	}, ".")
	return LocalSubnet{Base: base, LastOctet: int(ip[3])}
}

type localSubnetError string

func (e localSubnetError) Error() string { return string(e) }

const errNoIPv4 = localSubnetError("no IPv4 address on the outbound interface")
