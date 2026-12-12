package container

import (
	"encoding/base64"
	"reflect"
	"strings"
	"testing"
)

func TestParseDaemonMirrors(t *testing.T) {
	got, err := parseDaemonMirrors(`{"registry-mirrors":["https://a.example","https://b.example"],"data-root":"/data"}`)
	if err != nil || !reflect.DeepEqual(got, []string{"https://a.example", "https://b.example"}) {
		t.Fatalf("parse: %v, %v", got, err)
	}
	for _, raw := range []string{`{}`, `{"registry-mirrors":null}`, ``, `{"registry-mirrors":[]}`} {
		got, err := parseDaemonMirrors(raw)
		if err != nil || got == nil || len(got) != 0 {
			t.Fatalf("empty case %q: %v, %v", raw, got, err)
		}
	}
	got, err = parseDaemonMirrors(`{"registry-mirrors":["https://a.example", 7, "", " " ]}`)
	if err != nil || !reflect.DeepEqual(got, []string{"https://a.example"}) {
		t.Fatalf("filter invalid entries: %v, %v", got, err)
	}
	if _, err := parseDaemonMirrors(`{"registry-mirrors":"not-an-array"}`); err == nil {
		t.Fatal("expected error for non-array registry-mirrors")
	}
	if _, err := parseDaemonMirrors(`{broken`); err == nil {
		t.Fatal("expected error for malformed JSON")
	}
}

func TestValidateMirrorURL(t *testing.T) {
	for _, u := range []string{"https://docker.1ms.run", "http://localhost:5000", " https://a.example "} {
		if err := validateMirrorURL(u); err != nil {
			t.Fatalf("valid URL %q rejected: %v", u, err)
		}
	}
	for _, u := range []string{"", "docker.1ms.run", "ftp://a.example", "javascript:alert(1)", "https://a.example/x;rm -rf /", "https://a.example/'x"} {
		if err := validateMirrorURL(u); err == nil {
			t.Fatalf("invalid URL %q accepted", u)
		}
	}
}

func TestMergeDaemonMirrors(t *testing.T) {
	raw := `{"data-root":"/data","log-driver":"json-file","max-download-attempts":5,"registry-mirrors":["https://old.example"]}`
	out, err := mergeDaemonMirrors(raw, []string{"https://new.example", "https://new.example", " https://two.example "})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "old.example") {
		t.Fatalf("old mirror survived:\n%s", out)
	}
	for _, want := range []string{`"data-root": "/data"`, `"log-driver": "json-file"`, `"max-download-attempts": 5`, `"https://new.example"`, `"https://two.example"`} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Count(out, "https://new.example") != 1 {
		t.Fatalf("duplicate not removed:\n%s", out)
	}
	// Empty list removes the key but keeps the rest of the daemon config.
	out, err = mergeDaemonMirrors(raw, nil)
	if err != nil || strings.Contains(out, "registry-mirrors") || !strings.Contains(out, `"data-root": "/data"`) {
		t.Fatalf("empty merge: %v\n%s", err, out)
	}
	if _, err := mergeDaemonMirrors(`{}`, []string{"ftp://bad.example"}); err == nil {
		t.Fatal("expected error for invalid URL")
	}
}

func TestParseEffectiveMirrors(t *testing.T) {
	info := `Client:
 Version: 27.5.1
Server:
 Registry Mirrors:
  https://docker.1ms.run/
  https://docker.m.daocloud.io/
 Live Restore Enabled: false
`
	got := parseEffectiveMirrors(info)
	want := []string{"https://docker.1ms.run/", "https://docker.m.daocloud.io/"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
	if got := parseEffectiveMirrors("Client:\n Version: 27.5.1\n"); len(got) != 0 {
		t.Fatalf("unexpected mirrors: %v", got)
	}
}

func TestDaemonMirrorsScript(t *testing.T) {
	content := "{\"registry-mirrors\":[\"https://a.example\"]}"
	argv := daemonMirrorsScript(content, 1234567890)
	if len(argv) != 3 || argv[0] != "sh" || argv[1] != "-c" {
		t.Fatalf("unexpected argv: %v", argv)
	}
	script := argv[2]
	encoded := base64.StdEncoding.EncodeToString([]byte(content))
	if !strings.Contains(script, encoded) {
		t.Fatalf("base64 payload missing: %s", script)
	}
	if strings.Contains(script, "https://a.example") {
		t.Fatalf("plaintext URL leaked into shell script: %s", script)
	}
	if !strings.Contains(script, daemonJSONPath+".bak.uniterm-1234567890") {
		t.Fatalf("timestamped backup missing: %s", script)
	}
	if !strings.Contains(script, "mv") || !strings.Contains(script, "sudo -n") {
		t.Fatalf("atomic move / sudo missing: %s", script)
	}
}
