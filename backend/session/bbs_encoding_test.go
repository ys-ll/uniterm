package session

import (
	"bytes"
	"testing"
)

type bbsCodec interface {
	SetEncoding(string)
	encodeInput([]byte) []byte
	decodeOutput([]byte) []byte
}

func TestBBSGBKInput(t *testing.T) {
	for name, s := range map[string]bbsCodec{"SSH": NewSSHSession("test"), "Telnet": NewTelnetSession("test")} {
		t.Run(name, func(t *testing.T) {
			s.SetEncoding("gbk")
			want := []byte{0xce, 0xd4, 0xb2, 0xdb}
			if got := s.encodeInput([]byte("卧槽")); !bytes.Equal(got, want) {
				t.Fatalf("sent %x, want %x; GBK echo: %s", got, want, s.decodeOutput(got))
			}
			if got := string(s.decodeOutput(want[:1])) + string(s.decodeOutput(want[1:])); got != "卧槽" {
				t.Fatal(got)
			}
			paste := bytes.Repeat([]byte("卧槽\r\n"), 8192)
			if got := s.decodeOutput(s.encodeInput(paste)); !bytes.Equal(got, paste) {
				t.Fatal("paste did not round trip")
			}
		})
	}
}

type bbsStdin struct{ bytes.Buffer }

func (*bbsStdin) Close() error { return nil }

func TestBBSWriteEncoding(t *testing.T) {
	s := NewSSHSession("test")
	sink := new(bbsStdin)
	s.stdin = sink
	for _, tc := range []struct{ send, text, want string }{
		{"", "卧槽", "\xce\xd4\xb2\xdb"},
		{"big5", "中文", "\xa4\xa4\xa4\xe5"},
		{"utf-8", "卧槽", "卧槽"},
		{"gbk", "\x1b[200~\u5367\U0001f642\u69fd\r\n\x1b[201~\x00", "\x1b[200~\xce\xd4?\xb2\xdb\r\n\x1b[201~\x00"},
	} {
		sink.Reset()
		s.SetTerminalEncodings("gbk", tc.send)
		if err := s.Write([]byte(tc.text)); err != nil {
			t.Fatal(err)
		}
		if sink.String() != tc.want {
			t.Errorf("%s: sent %x, want %x", tc.send, sink.Bytes(), tc.want)
		}
		if string(s.decodeOutput([]byte{0xce, 0xd4, 0xb2, 0xdb})) != "卧槽" {
			t.Fatal("send override changed receive codec")
		}
	}
	s.SetEncoding("gb18030")
	large := bytes.Repeat([]byte("㐀"), 10000)
	if !bytes.Equal(s.decodeOutput(s.encodeInput(large)), large) {
		t.Fatal("GB18030 expansion failed")
	}
}
