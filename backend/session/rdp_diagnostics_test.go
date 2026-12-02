package session

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"
)

func diagnosticTSRequest(token []byte) []byte {
	return derEncodeTLV(0x30, concatBytes(
		derExplicit(0, 0x02, []byte{6}),
		derEncodeTLV(0xa1, derEncodeTLV(0x30, derEncodeTLV(0x30, derExplicit(0, 0x04, token)))),
	))
}

func diagnosticAV(id uint16, value []byte) []byte {
	header := make([]byte, 4)
	binary.LittleEndian.PutUint16(header, id)
	binary.LittleEndian.PutUint16(header[2:], uint16(len(value)))
	return append(header, value...)
}

func diagnosticNTLM(kind uint32, size int) []byte {
	token := make([]byte, size)
	copy(token, "NTLMSSP\x00")
	binary.LittleEndian.PutUint32(token[8:], kind)
	return token
}

func TestCredSSPTraceFragmentationAndStatus(t *testing.T) {
	status := derEncodeTLV(0x30, concatBytes(derExplicit(0, 0x02, []byte{6}),
		derExplicit(4, 0x02, derIntegerBytes(0xc000006d))))
	negotiate := diagnosticTSRequest(diagnosticNTLM(1, 32))
	input := concatBytes(negotiate, status, []byte{3, 0, 0, 11})
	for split := 0; split <= len(input); split++ {
		var lines []string
		trace := credSSPTrace{log: func(line string) { lines = append(lines, line) }}
		trace.feed(input[:split])
		trace.feed(input[split:])
		if len(lines) != 2 || !strings.Contains(lines[0], "ntlmType=1 flags=0x00000000") ||
			!strings.Contains(lines[1], "status=0xc000006d") {
			t.Fatalf("split=%d: %v", split, lines)
		}
		if !trace.done || trace.pending != nil {
			t.Fatal("diagnostic buffer retained after CredSSP")
		}
	}
}

func TestCredSSPSummaryAVMetadataWithoutSecrets(t *testing.T) {
	// Duplicated AV_FLAGS, SPN and CBT are relevant to #1651. Their positions,
	// lengths and flags are useful; target names and authentication bytes are not.
	secret := []byte("PRIVATE_TARGET_NAME")
	av := concatBytes(diagnosticAV(2, secret), diagnosticAV(6, []byte{1, 0, 0, 0}),
		diagnosticAV(6, []byte{2, 0, 0, 0}), diagnosticAV(9, secret), diagnosticAV(10, bytes.Repeat([]byte{0xaa}, 16)),
		diagnosticAV(0, nil))
	challenge := diagnosticNTLM(2, 48)
	binary.LittleEndian.PutUint32(challenge[20:], 0x00800001)
	binary.LittleEndian.PutUint16(challenge[40:], uint16(len(av)))
	binary.LittleEndian.PutUint32(challenge[44:], uint32(len(challenge)))
	challenge = append(challenge, av...)
	summary := credSSPSummary(diagnosticTSRequest(challenge))
	for _, expected := range []string{"version=6", "ntlmType=2", "flags=0x00800001", "6:4B(flags=0x00000001)", "6:4B(flags=0x00000002)", "9:19B", "10:16B"} {
		if !strings.Contains(summary, expected) {
			t.Fatalf("missing %q in %q", expected, summary)
		}
	}
	if strings.Contains(summary, string(secret)) || strings.Contains(summary, "aaaaaaaa") {
		t.Fatal("diagnostic exposed authentication data")
	}
	response := bytes.Repeat([]byte{0xbb}, 44)
	response[16], response[17] = 1, 1
	response = append(response, av...)
	auth := diagnosticNTLM(3, 64)
	binary.LittleEndian.PutUint16(auth[20:], uint16(len(response)))
	binary.LittleEndian.PutUint32(auth[24:], uint32(len(auth)))
	auth = append(auth, response...)
	summary = credSSPSummary(diagnosticTSRequest(auth))
	if !strings.Contains(summary, "ntlmV2=true clientAV=") || !strings.Contains(summary, "10:16B") ||
		strings.Contains(summary, string(secret)) || strings.Contains(summary, "bbbbbbbb") {
		t.Fatalf("invalid authenticate summary: %s", summary)
	}
}

func TestCredSSPDiagnosticsMalformedAndBounded(t *testing.T) {
	cases := [][]byte{
		{0x30, 0x80}, {0x30, 0x84, 0xff, 0xff, 0xff, 0xff},
		{0x30, 0x82, 0xff, 0xff},
		derEncodeTLV(0x30, []byte{0xa0, 0}),
		diagnosticTSRequest([]byte("NTLMSSP\x00")),
		make([]byte, 65537),
	}
	for _, input := range cases {
		original := bytes.Clone(input)
		trace := credSSPTrace{log: func(string) {}}
		trace.feed(input)
		if !bytes.Equal(input, original) || len(trace.pending) > 65536 {
			t.Fatal("diagnostics mutated input or retained too much data")
		}
	}
	var lines []string
	trace := credSSPTrace{log: func(line string) { lines = append(lines, line) }}
	for i := 0; i < 100; i++ {
		trace.feed(diagnosticTSRequest(diagnosticNTLM(1, 32)))
	}
	if !trace.done || trace.pending != nil || len(lines) != 17 {
		t.Fatalf("unbounded diagnostics: %d lines", len(lines))
	}
}
