package session

import "bytes"

// translateNewlineInput converts outbound Enter / carriage-return bytes
// according to the connection's NewlineMode ("cr" | "crlf" | "lf").
func translateNewlineInput(mode string, data []byte) []byte {
	switch mode {
	case "crlf":
		if bytes.IndexByte(data, '\r') < 0 {
			return data
		}
		out := make([]byte, 0, len(data)+4)
		for i := 0; i < len(data); i++ {
			if data[i] == '\r' {
				out = append(out, '\r', '\n')
				// Avoid doubling LF when \r\n is pasted.
				if i+1 < len(data) && data[i+1] == '\n' {
					i++
				}
			} else {
				out = append(out, data[i])
			}
		}
		return out
	case "lf":
		if bytes.IndexByte(data, '\r') < 0 {
			return data
		}
		out := make([]byte, 0, len(data))
		for i := 0; i < len(data); i++ {
			if data[i] == '\r' {
				out = append(out, '\n')
				// Collapse pasted \r\n into a single \n.
				if i+1 < len(data) && data[i+1] == '\n' {
					i++
				}
			} else {
				out = append(out, data[i])
			}
		}
		return out
	default:
		return data
	}
}

// translateLocalEcho adapts locally echoed user input for display in xterm.js.
// In LF-only mode, xterm sends bare \r on Enter; echoing \r\n moves the cursor
// to the next line at column 0 instead of overwriting the current line.
func translateLocalEcho(mode string, data []byte) []byte {
	if mode != "lf" || bytes.IndexByte(data, '\r') < 0 {
		return data
	}
	return translateNewlineInput("crlf", data)
}

// lfOutputNormalizer converts bare LF (\n not preceded by \r) in inbound device
// output into \r\n so xterm.js renders LF-only streams (such as Segger RTT or
// embedded UART logs) without staircase misalignment. State is kept across
// read chunks so a \r\n split across two reads is never doubled into \r\r\n.
type lfOutputNormalizer struct {
	prevWasCR bool
}

func (n *lfOutputNormalizer) Normalize(data []byte) []byte {
	if len(data) == 0 {
		return data
	}
	if bytes.IndexByte(data, '\n') < 0 {
		n.prevWasCR = data[len(data)-1] == '\r'
		return data
	}
	out := make([]byte, 0, len(data)+16)
	prevCR := n.prevWasCR
	for _, b := range data {
		if b == '\n' && !prevCR {
			out = append(out, '\r', '\n')
		} else {
			out = append(out, b)
		}
		prevCR = b == '\r'
	}
	n.prevWasCR = prevCR
	return out
}
