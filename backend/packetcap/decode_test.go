package packetcap

import (
	"fmt"
	"testing"
)

func TestDecodeDHCPBounds(t *testing.T) {
	for _, size := range []int{24, 44, 108, 171, 172, 200, 235, 236, 240} {
		t.Run(fmt.Sprintf("len_%d", size), func(t *testing.T) {
			payload := make([]byte, size)
			payload[0] = 1
			payload[1] = 1
			payload[2] = 6
			if size >= 108 {
				copy(payload[44:108], "dhcp.example.test")
			}
			if size >= 236 {
				copy(payload[108:236], "pxelinux.0")
			}

			node := decodeDHCP(payload, 0)
			if node.Len != size {
				t.Fatalf("size=%d: got Len=%d, want %d", size, node.Len, size)
			}

			var gotHostLen, gotBootLen int
			var hasHost, hasBoot bool
			for _, child := range node.Children {
				switch child.Offset {
				case 44:
					hasHost = true
					gotHostLen = child.Len
				case 108:
					hasBoot = true
					gotBootLen = child.Len
				}
			}

			if size >= 108 {
				if !hasHost || gotHostLen != 64 {
					t.Fatalf("size=%d: got host=(%v, len=%d), want (true, len=64)", size, hasHost, gotHostLen)
				}
			} else if hasHost {
				t.Fatalf("size=%d: unexpected host field", size)
			}

			if size >= 236 {
				if !hasBoot || gotBootLen != 128 {
					t.Fatalf("size=%d: got boot=(%v, len=%d), want (true, len=128)", size, hasBoot, gotBootLen)
				}
			} else if hasBoot {
				t.Fatalf("size=%d: unexpected boot field", size)
			}
		})
	}
}
