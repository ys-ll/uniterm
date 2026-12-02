package session

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"strings"
)

// This observer never rewrites or blocks protocol traffic. Stop retaining data
// after CredSSP, or when an oversized/malformed record exceeds diagnostic limits.
type credSSPTrace struct {
	pending []byte
	done    bool
	records int
	log     func(string)
}

func (t *credSSPTrace) feed(data []byte) {
	const limit = 64 * 1024
	if t.done || len(data) == 0 {
		return
	}
	if len(t.pending)+len(data) > limit {
		t.done, t.pending = true, nil
		t.log("diagnostics stopped: CredSSP buffer exceeds 64KiB")
		return
	}
	t.pending = append(t.pending, data...)
	for len(t.pending) > 0 {
		if t.pending[0] != 0x30 {
			t.done, t.pending = true, nil
			return
		}
		if len(t.pending) < 2 {
			return
		}
		length, header := int(t.pending[1]), 2
		if length&0x80 != 0 {
			count := length & 0x7f
			if count == 0 || count > 3 {
				t.done, t.pending = true, nil
				return
			}
			if len(t.pending) < 2+count {
				return
			}
			header, length = 2+count, 0
			for _, b := range t.pending[2:header] {
				length = length<<8 | int(b)
			}
		}
		if header+length > limit {
			t.done, t.pending = true, nil
			t.log("diagnostics stopped: CredSSP record exceeds 64KiB")
			return
		}
		if len(t.pending) < header+length {
			return
		}
		record := t.pending[:header+length]
		if t.records >= 16 {
			t.done, t.pending = true, nil
			t.log("diagnostics stopped: CredSSP record limit reached")
			return
		}
		if summary := credSSPSummary(record); summary != "" {
			t.records++
			t.log(fmt.Sprintf("%s (%dB)", summary, len(record)))
		} else {
			t.done, t.pending = true, nil
			return
		}
		t.pending = t.pending[header+length:]
	}
	t.pending = nil
}

// Only emit protocol metadata: never identities, challenges, response bytes,
// encrypted credentials, public-key bindings, nonces, or session keys.
func credSSPSummary(record []byte) string {
	stage := tsRequestStage(record)
	if stage == "" {
		return ""
	}
	parts := []string{stage}
	body := derTLVBody(record, 0)
	for off := 0; off < len(body); {
		tag, n, err := derTLV(body, off)
		if err != nil {
			break
		}
		wrapped := derTLVBody(body, off)
		var value []byte
		if _, _, err := derTLV(wrapped, 0); err == nil {
			value = derTLVBody(wrapped, 0)
		}
		switch tag {
		case 0xa0, 0xa4:
			if len(value) > 0 && len(value) <= 5 {
				var number uint64
				for _, b := range value {
					number = number<<8 | uint64(b)
				}
				if tag == 0xa0 {
					parts = append(parts, fmt.Sprintf("version=%d", number))
				} else {
					parts = append(parts, fmt.Sprintf("status=0x%08x", number))
				}
			}
		case 0xa1:
			if i := bytes.Index(wrapped, []byte("NTLMSSP\x00")); i >= 0 {
				parts = append(parts, ntlmSummary(wrapped[i:]))
			} else {
				parts = append(parts, "ntlm=absent")
			}
		case 0xa2:
			parts = append(parts, fmt.Sprintf("authInfoBytes=%d", len(value)))
		case 0xa3:
			parts = append(parts, fmt.Sprintf("pubKeyAuthBytes=%d", len(value)))
		case 0xa5:
			parts = append(parts, fmt.Sprintf("nonceBytes=%d", len(value)))
		}
		off += n
	}
	return strings.Join(parts, " ")
}

func ntlmSummary(token []byte) string {
	if len(token) < 12 {
		return "ntlm=truncated"
	}
	kind := binary.LittleEndian.Uint32(token[8:12])
	parts := []string{fmt.Sprintf("ntlmType=%d", kind)}
	flagsOffset := map[uint32]int{1: 12, 2: 20, 3: 60}[kind]
	if flagsOffset == 0 || len(token) < flagsOffset+4 {
		return strings.Join(append(parts, "header=truncated-or-unknown"), " ")
	}
	parts = append(parts, fmt.Sprintf("flags=0x%08x", binary.LittleEndian.Uint32(token[flagsOffset:])))
	// Security-buffer offsets are relative to NTLMSSP, even inside SPNEGO.
	buffer := func(off int) []byte {
		if off+8 > len(token) {
			return nil
		}
		size := uint64(binary.LittleEndian.Uint16(token[off:]))
		start := uint64(binary.LittleEndian.Uint32(token[off+4:]))
		if start+size > uint64(len(token)) {
			return nil
		}
		return token[start : start+size]
	}
	switch kind {
	case 2:
		parts = append(parts, "targetInfo="+ntlmAVSummary(buffer(40)))
	case 3:
		parts = append(parts, fmt.Sprintf("domainBytes=%d userBytes=%d workstationBytes=%d sessionKeyBytes=%d",
			len(buffer(28)), len(buffer(36)), len(buffer(44)), len(buffer(52))))
		response := buffer(20)
		parts = append(parts, fmt.Sprintf("lmResponseBytes=%d ntResponseBytes=%d", len(buffer(12)), len(response)))
		if len(response) >= 48 && response[16] == 1 && response[17] == 1 {
			parts = append(parts, "ntlmV2=true clientAV="+ntlmAVSummary(response[44:]))
		}
	}
	return strings.Join(parts, " ")
}

func ntlmAVSummary(data []byte) string {
	var fields []string
	for count := 0; len(data) >= 4 && count < 64; count++ {
		id, length := binary.LittleEndian.Uint16(data), int(binary.LittleEndian.Uint16(data[2:]))
		data = data[4:]
		if length > len(data) {
			return strings.Join(append(fields, "truncated"), ",")
		}
		if id == 0 {
			return strings.Join(fields, ",")
		}
		field := fmt.Sprintf("%d:%dB", id, length)
		// AV_FLAGS contains protocol flags, not a target name or credential.
		// Preserve repetitions so duplicate AV_FLAGS can be compared to FreeRDP.
		if id == 6 && length == 4 {
			field += fmt.Sprintf("(flags=0x%08x)", binary.LittleEndian.Uint32(data))
		}
		fields = append(fields, field)
		data = data[length:]
	}
	return strings.Join(append(fields, "unterminated"), ",")
}
