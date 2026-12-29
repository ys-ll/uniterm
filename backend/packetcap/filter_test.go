package packetcap

import "testing"

func TestFilterBPF(t *testing.T) {
	cases := []struct {
		raw  string
		want string
	}{
		{"", ""},
		{"tcp", "tcp"},
		{"tcp udp", "(tcp or udp)"},
		{"ipv4", "ip"},
		{"ipv6 tcp", "(ip6 or tcp)"},
		{"port 443", "port 443"},
		{"sport 1234 dport 80", "src port 1234 and dst port 80"},
		{"host 10.0.0.1", "host 10.0.0.1"},
		{"host 10.0.0.2 10.0.0.1", "(host 10.0.0.1 or host 10.0.0.2)"},
		{"src 10.0.0.1 dst 10.0.0.2", "src host 10.0.0.1 and dst host 10.0.0.2"},
		{"tcp port 22 host 10.0.0.1", "tcp and port 22 and host 10.0.0.1"},
		{"host 10.0.0.1)", ""},
	}
	for _, tc := range cases {
		if got := ParseFilter(tc.raw).BPF(); got != tc.want {
			t.Errorf("ParseFilter(%q).BPF() = %q, want %q", tc.raw, got, tc.want)
		}
	}
}

func TestNilFilterBPF(t *testing.T) {
	var f *Filter
	if got := f.BPF(); got != "" {
		t.Fatalf("nil filter BPF() = %q, want empty", got)
	}
}
