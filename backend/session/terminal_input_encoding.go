package session

import (
	"golang.org/x/text/encoding"
	"golang.org/x/text/transform"
	"unicode/utf8"
)

// Each write owns its output: another keystroke or paste may arrive before
// the previous slice reaches the transport. All supported codecs preserve ASCII.
func encodeTerminalInput(enc encoding.Encoding, data []byte) []byte {
	if enc == nil || !utf8.Valid(data) {
		return data
	}
	for i, c := range data {
		if c < utf8.RuneSelf {
			continue
		}
		encoder := enc.NewEncoder()
		out := make([]byte, len(data)+8)
		copy(out, data[:i])
		src, used := data[i:], i
		for len(src) > 0 {
			n, consumed, err := encoder.Transform(out[used:], src, true)
			used += n
			src = src[consumed:]
			if err == nil {
				break
			}
			if err == transform.ErrShortDst {
				larger := make([]byte, len(out)*2)
				copy(larger, out[:used])
				out = larger
				continue
			}
			// Never switch a whole paste to UTF-8 for one unsupported character.
			if len(src) == 0 {
				break
			}
			_, size := utf8.DecodeRune(src)
			src = src[size:]
			out = append(out[:used], '?')
			used++
			out = out[:cap(out)]
			encoder.Reset()
		}
		return out[:used]
	}
	return data
}
