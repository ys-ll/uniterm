//go:build fluidui && !server && !android

package terminal

import (
	"bytes"
	"testing"
)

func TestFluidUIReplay(t *testing.T) {
	var r Replay
	var want []byte
	for i, size := range []int{17, 65535, 65535, 1, 60000, ReplayCapacity + 87, 63, 1024} {
		b := bytes.Repeat([]byte{byte(i)}, size)
		r.Push(b)
		want = append(want, b...)
		if len(want) > ReplayCapacity {
			want = want[len(want)-ReplayCapacity:]
		}
		if !bytes.Equal(want, r.Bytes()) {
			t.Fatalf("wrap %d", i)
		}
	}
	b := make([]byte, 512)
	if a := testing.AllocsPerRun(1000, func() { r.Push(b) }); a != 0 {
		t.Fatalf("steady state: %v allocations", a)
	}
}

func BenchmarkFluidUIReplay(b *testing.B) {
	var r Replay
	r.Push(make([]byte, ReplayCapacity))
	data := make([]byte, 1024)
	b.ReportAllocs()
	b.SetBytes(1024)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		r.Push(data)
	}
}
