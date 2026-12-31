//go:build fluidui && !server && !android

package terminal

// Replay retains the newest bytes without copying the entire screen per read.
const ReplayCapacity = 128 << 10

type Replay struct {
	buf  []byte
	next int
}

func (r *Replay) Push(data []byte) {
	if len(data) >= ReplayCapacity {
		data = data[len(data)-ReplayCapacity:]
		r.next = 0
		r.buf = r.buf[:0]
	}
	if len(r.buf) < ReplayCapacity {
		n := min(ReplayCapacity-len(r.buf), len(data))
		r.buf = append(r.buf, data[:n]...)
		data = data[n:]
	}
	if len(data) > 0 {
		n := copy(r.buf[r.next:], data)
		copy(r.buf, data[n:])
		r.next = (r.next + len(data)) % ReplayCapacity
	}
}

func (r *Replay) Bytes() []byte {
	out := make([]byte, 0, len(r.buf))
	out = append(out, r.buf[r.next:]...)
	return append(out, r.buf[:r.next]...)
}
