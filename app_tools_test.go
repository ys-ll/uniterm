package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFormatJSONPretty(t *testing.T) {
	app := &App{}
	out, err := app.FormatJSON(`{"a":1,"b":[true,null,"x"]}`, "2")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "{\n  \"a\": 1,\n  \"b\": [\n    true,\n    null,\n    \"x\"\n  ]\n}"
	if out != want {
		t.Fatalf("got %q, want %q", out, want)
	}
	// Tab indent and 4-space indent.
	out, err = app.FormatJSON(`{"a":1}`, "tab")
	if err != nil || out != "{\n\t\"a\": 1\n}" {
		t.Fatalf("tab indent: out=%q err=%v", out, err)
	}
	out, err = app.FormatJSON(`{"a":1}`, "4")
	if err != nil || out != "{\n    \"a\": 1\n}" {
		t.Fatalf("4 indent: out=%q err=%v", out, err)
	}
}

func TestFormatJSONMinify(t *testing.T) {
	out, err := (&App{}).FormatJSON("{\n  \"a\": 1\n}", "min")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out != `{"a":1}` {
		t.Fatalf("got %q, want %q", out, `{"a":1}`)
	}
}

func TestFormatJSONSyntaxError(t *testing.T) {
	_, err := (&App{}).FormatJSON("{\n  \"a\": ,\n}", "2")
	if err == nil {
		t.Fatal("expected error for invalid JSON")
	}
	if !strings.Contains(err.Error(), "line 2") {
		t.Fatalf("expected line info in error, got: %v", err)
	}
}

func TestFormatJSONUnicode(t *testing.T) {
	out, err := (&App{}).FormatJSON(`{"名称":"值"}`, "2")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(out, "名称") {
		t.Fatalf("expected CJK characters preserved, got: %q", out)
	}
}

func TestHashString(t *testing.T) {
	hashes, err := (&App{}).HashString("abc")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	cases := map[string]string{
		"md5":    "900150983cd24fb0d6963f7d28e17f72",
		"sha1":   "a9993e364706816aba3e25717850c26c9cd0d89d",
		"sha256": "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad",
		"sha512": "ddaf35a193617abacc417349ae20413112e6fa4e89a97ea20a9eeee64b55d39a2192992a274fc1a836ba3c23a3feebbd454d4423643ce80e2a9ac94fa54ca49f",
		"crc32":  "352441c2",
	}
	for algo, want := range cases {
		if got := hashes[algo]; got != want {
			t.Errorf("%s = %q, want %q", algo, got, want)
		}
	}
}

func TestHashStringEmptyAndUnicode(t *testing.T) {
	hashes, err := (&App{}).HashString("")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if hashes["md5"] != "d41d8cd98f00b204e9800998ecf8427e" {
		t.Fatalf("empty md5 = %q", hashes["md5"])
	}
	hashes, err = (&App{}).HashString("中文")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// MD5 of UTF-8 bytes of "中文" (e4b8ad e69687).
	if hashes["md5"] != "a7bac2239fcdcb3a067903d8077c4a07" {
		t.Fatalf("unicode md5 = %q", hashes["md5"])
	}
}

func TestEncodeStringBase64RoundTrip(t *testing.T) {
	app := &App{}
	enc, err := app.EncodeString("你好 hello", "base64", false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if enc != "5L2g5aW9IGhlbGxv" {
		t.Fatalf("base64 encode = %q", enc)
	}
	dec, err := app.EncodeString(enc, "base64", true)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if dec != "你好 hello" {
		t.Fatalf("base64 round-trip = %q", dec)
	}
}

func TestEncodeStringHexRoundTrip(t *testing.T) {
	app := &App{}
	enc, err := app.EncodeString("abc", "hex", false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if enc != "616263" {
		t.Fatalf("hex encode = %q", enc)
	}
	dec, err := app.EncodeString(enc, "hex", true)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if dec != "abc" {
		t.Fatalf("hex round-trip = %q", dec)
	}
}

func TestEncodeStringInvalidInput(t *testing.T) {
	app := &App{}
	if _, err := app.EncodeString("!!!not hex", "hex", true); err == nil {
		t.Fatal("expected error decoding invalid hex")
	}
	if _, err := app.EncodeString("x", "yaml", false); err == nil {
		t.Fatal("expected error for unsupported encoding")
	}
}

func TestEncodeStringTolerantDecode(t *testing.T) {
	app := &App{}
	// Whitespace inside the payload (e.g. line-wrapped base64).
	dec, err := app.EncodeString("5L2g5aW9\nIGhl\nbGxv", "base64", true)
	if err != nil || dec != "你好 hello" {
		t.Fatalf("wrapped base64: out=%q err=%v", dec, err)
	}
	// Missing padding (raw base64).
	dec, err = app.EncodeString("5L2g5aW9IGhlbGxv", "base64", true)
	if err != nil {
		// Padded form decodes via StdEncoding; this string is 16 chars, valid std.
		t.Fatalf("unexpected error: %v", err)
	}
	if dec != "你好 hello" {
		t.Fatalf("std decode = %q", dec)
	}
	dec, err = app.EncodeString("SGVsbG8", "base64", true)
	if err != nil || dec != "Hello" {
		t.Fatalf("raw (unpadded) decode: out=%q err=%v", dec, err)
	}
	// URL-safe variant with - and _.
	enc, err := app.EncodeString("subjects?_x", "base64", false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	dec, err = app.EncodeString(enc, "base64", true)
	if err != nil || dec != "subjects?_x" {
		t.Fatalf("url-safe round-trip: out=%q err=%v", dec, err)
	}
	// Hex with internal whitespace.
	dec, err = app.EncodeString("61 62\n63", "hex", true)
	if err != nil || dec != "abc" {
		t.Fatalf("hex with whitespace: out=%q err=%v", dec, err)
	}
}

func TestCronNextRuns(t *testing.T) {
	app := &App{}
	runs, err := app.CronNextRuns("*/5 * * * *", 3)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(runs) != 3 {
		t.Fatalf("want 3 runs, got %d", len(runs))
	}
	// Minutes must be multiples of 5.
	if !strings.HasSuffix(runs[0][:16], "0") && !strings.HasSuffix(runs[0][:16], "5") {
		t.Fatalf("unexpected minute in %q", runs[0])
	}
	if _, err := app.CronNextRuns("not a cron", 3); err == nil {
		t.Fatal("expected error for invalid cron")
	}
	// @-descriptor support.
	if _, err := app.CronNextRuns("@hourly", 1); err != nil {
		t.Fatalf("@hourly should parse: %v", err)
	}
}

func TestYamlToJson(t *testing.T) {
	app := &App{}
	out, err := app.YamlToJson("name: uni\nitems:\n  - 1\n  - two\nnested:\n  ok: true\n")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Map keys are sorted by json.Marshal, so compare parsed values.
	var got map[string]any
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("output is not valid JSON: %v", err)
	}
	if got["name"] != "uni" || got["nested"].(map[string]any)["ok"] != true {
		t.Fatalf("unexpected content: %v", got)
	}
	items, ok := got["items"].([]any)
	if !ok || len(items) != 2 || items[0] != float64(1) || items[1] != "two" {
		t.Fatalf("unexpected items: %v", got["items"])
	}
	if _, err := app.YamlToJson(":\n  - [bad"); err == nil {
		t.Fatal("expected error for invalid YAML")
	}
}

func TestJsonToYaml(t *testing.T) {
	app := &App{}
	out, err := app.JsonToYaml(`{"name":"uni","nested":{"ok":true,"n":3.5,"big":1234567890123}}`)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Note: yaml.v3 quotes the key "n" (a YAML 1.1 bool-like word).
	for _, want := range []string{"name: uni", "ok: true", `"n": 3.5`, "big: 1234567890123"} {
		if !strings.Contains(out, want) {
			t.Fatalf("want %q in output %q", want, out)
		}
	}
	if _, err := app.JsonToYaml("{bad json"); err == nil {
		t.Fatal("expected error for invalid JSON")
	}
}

func TestComputeFileHashes(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "abc.txt")
	if err := os.WriteFile(path, []byte("abc"), 0o644); err != nil {
		t.Fatal(err)
	}
	app := &App{}
	results, err := app.ComputeFileHashes("job-all", []string{path}, []string{"md5", "sha1", "sha256", "sha512", "crc32"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("got %d results, want 1", len(results))
	}
	res := results[0]
	if res.Error != "" || res.Cancelled {
		t.Fatalf("unexpected status: %+v", res)
	}
	if res.Name != "abc.txt" || res.Size != 3 {
		t.Fatalf("name=%q size=%d", res.Name, res.Size)
	}
	cases := map[string]string{
		"md5":    "900150983cd24fb0d6963f7d28e17f72",
		"sha1":   "a9993e364706816aba3e25717850c26c9cd0d89d",
		"sha256": "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad",
		"sha512": "ddaf35a193617abacc417349ae20413112e6fa4e89a97ea20a9eeee64b55d39a2192992a274fc1a836ba3c23a3feebbd454d4423643ce80e2a9ac94fa54ca49f",
		"crc32":  "352441c2",
	}
	for algo, want := range cases {
		if got := res.Hashes[algo]; got != want {
			t.Errorf("%s = %q, want %q", algo, got, want)
		}
	}

	// Only the requested algorithms are returned; duplicates are collapsed.
	results, err = app.ComputeFileHashes("job-subset", []string{path}, []string{"sha256", "sha256"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(results[0].Hashes) != 1 || results[0].Hashes["sha256"] != cases["sha256"] {
		t.Fatalf("unexpected hashes: %v", results[0].Hashes)
	}
}

func TestComputeFileHashesMixedResults(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "hello.bin")
	if err := os.WriteFile(good, []byte("hello world"), 0o644); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(dir, "missing.bin")
	app := &App{}
	results, err := app.ComputeFileHashes("job-mixed", []string{good, missing, dir}, []string{"md5"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(results) != 3 {
		t.Fatalf("got %d results, want 3", len(results))
	}
	if results[0].Error != "" || results[0].Hashes["md5"] != "5eb63bbbe01eeed093cb22bb8f5acdc3" || results[0].Size != 11 {
		t.Fatalf("unexpected good result: %+v", results[0])
	}
	if results[1].Error == "" || results[1].Cancelled {
		t.Fatalf("expected error for missing file, got: %+v", results[1])
	}
	if !strings.Contains(results[2].Error, "directory") {
		t.Fatalf("expected directory error, got: %+v", results[2])
	}
}

func TestComputeFileHashesInvalidArgs(t *testing.T) {
	app := &App{}
	if _, err := app.ComputeFileHashes("", []string{"x"}, []string{"md5"}); err == nil {
		t.Fatal("expected error for empty job id")
	}
	if _, err := app.ComputeFileHashes("job", []string{"x"}, nil); err == nil {
		t.Fatal("expected error for no algorithms")
	}
	if _, err := app.ComputeFileHashes("job", []string{"x"}, []string{"sha3"}); err == nil {
		t.Fatal("expected error for unsupported algorithm")
	}
}

func TestComputeFileHashesCancel(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "first.bin")
	second := filepath.Join(dir, "second.bin")
	if err := os.WriteFile(first, []byte("abc"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(second, []byte("def"), 0o644); err != nil {
		t.Fatal(err)
	}

	started := make(chan struct{})
	release := make(chan struct{})
	fileHashTestHook = func() {
		close(started)
		<-release
	}
	defer func() { fileHashTestHook = nil }()

	app := &App{}
	type outcome struct {
		results []FileHashResult
		err     error
	}
	done := make(chan outcome, 1)
	go func() {
		results, err := app.ComputeFileHashes("job-cancel", []string{first, second}, []string{"md5"})
		done <- outcome{results: results, err: err}
	}()

	<-started
	app.CancelFileHash("job-cancel")
	close(release)
	out := <-done
	if out.err != nil {
		t.Fatalf("unexpected error: %v", out.err)
	}
	if len(out.results) != 2 {
		t.Fatalf("got %d results, want 2", len(out.results))
	}
	for i, res := range out.results {
		if !res.Cancelled {
			t.Errorf("result[%d] not cancelled: %+v", i, res)
		}
		if res.Error != "" || len(res.Hashes) != 0 {
			t.Errorf("result[%d] should stay hashless: %+v", i, res)
		}
	}

	// Cancelling an unknown job is a no-op.
	app.CancelFileHash("no-such-job")
	if _, err := os.Stat(second); err != nil {
		t.Fatalf("second fixture missing: %v", err)
	}
}

func TestComputeFileEncodeInline(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "abc.txt")
	if err := os.WriteFile(path, []byte("abc"), 0o644); err != nil {
		t.Fatal(err)
	}
	app := &App{}

	results, err := app.ComputeFileEncode("enc-b64", []string{path}, "base64", false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	res := results[0]
	if res.Error != "" || res.Cancelled || res.TooLarge {
		t.Fatalf("unexpected status: %+v", res)
	}
	if res.Output != "YWJj" || res.OutputSize != 4 || res.Size != 3 || res.Name != "abc.txt" {
		t.Fatalf("unexpected result: %+v", res)
	}

	results, err = app.ComputeFileEncode("enc-hex", []string{path}, "hex", false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	res = results[0]
	if res.Output != "616263" || res.OutputSize != 6 {
		t.Fatalf("unexpected hex result: %+v", res)
	}
}

func TestComputeFileEncodeTooLarge(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "big.bin")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	const size = 4 * 1024 * 1024
	if err := f.Truncate(size); err != nil {
		f.Close()
		t.Fatal(err)
	}
	f.Close()

	results, err := (&App{}).ComputeFileEncode("enc-large", []string{path}, "base64", false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	res := results[0]
	if res.Error != "" || res.Cancelled {
		t.Fatalf("unexpected status: %+v", res)
	}
	want := ((int64(size) + 2) / 3) * 4
	if !res.TooLarge || res.Output != "" || res.OutputSize != want || res.Size != size {
		t.Fatalf("unexpected result: %+v (want output size %d)", res, want)
	}
}

func TestComputeFileEncodeDecodeValidation(t *testing.T) {
	dir := t.TempDir()
	// Base64 without padding, wrapped across lines.
	b64Path := filepath.Join(dir, "raw.b64")
	if err := os.WriteFile(b64Path, []byte("  aGVs\nbG8td29y\nbGQ  "), 0o644); err != nil {
		t.Fatal(err)
	}
	app := &App{}
	results, err := app.ComputeFileEncode("dec-b64", []string{b64Path}, "base64", true)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	res := results[0]
	if res.Error != "" || res.Cancelled || res.Output != "" {
		t.Fatalf("unexpected status: %+v", res)
	}
	if res.OutputSize != int64(len("hello-world")) {
		t.Fatalf("decoded size = %d, want %d", res.OutputSize, len("hello-world"))
	}

	// Uppercase hex with whitespace.
	hexPath := filepath.Join(dir, "data.hex")
	if err := os.WriteFile(hexPath, []byte("61 62\n63\t64"), 0o644); err != nil {
		t.Fatal(err)
	}
	results, err = app.ComputeFileEncode("dec-hex", []string{hexPath}, "hex", true)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	res = results[0]
	if res.Error != "" || res.Cancelled || res.OutputSize != 4 {
		t.Fatalf("unexpected hex decode result: %+v", res)
	}

	// URL-safe alphabet is mapped to the standard one.
	urlPath := filepath.Join(dir, "url.b64")
	if err := os.WriteFile(urlPath, []byte("u__-"), 0o644); err != nil {
		t.Fatal(err)
	}
	results, err = app.ComputeFileEncode("dec-url", []string{urlPath}, "base64", true)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if results[0].Error != "" || results[0].OutputSize != 3 {
		t.Fatalf("unexpected url-safe decode result: %+v", results[0])
	}
	decodedPath := filepath.Join(dir, "url.bin")
	if err := app.SaveFileEncode("save-url", urlPath, "base64", true, decodedPath); err != nil {
		t.Fatalf("url-safe save: %v", err)
	}
	urlBytes, err := os.ReadFile(decodedPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(urlBytes) != 3 || urlBytes[0] != 0xbb || urlBytes[1] != 0xff || urlBytes[2] != 0xfe {
		t.Fatalf("url-safe decoded = %x, want bbfffe", urlBytes)
	}

	// Invalid base64 must surface an error.
	badPath := filepath.Join(dir, "bad.b64")
	if err := os.WriteFile(badPath, []byte("!!!not-base64"), 0o644); err != nil {
		t.Fatal(err)
	}
	results, err = app.ComputeFileEncode("dec-bad", []string{badPath}, "base64", true)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if results[0].Error == "" {
		t.Fatalf("expected decode error, got: %+v", results[0])
	}

	// Missing file and directory are per-file errors.
	results, err = app.ComputeFileEncode("dec-mixed", []string{badPath, dir}, "base64", false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(results[1].Error, "directory") {
		t.Fatalf("expected directory error, got: %+v", results[1])
	}
}

func TestSaveFileEncodeRoundTrip(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src.bin")
	original := []byte("hello-world-123")
	if err := os.WriteFile(src, original, 0o644); err != nil {
		t.Fatal(err)
	}
	app := &App{}

	for _, kind := range []string{"base64", "hex"} {
		encoded := filepath.Join(dir, "out."+kind)
		if err := app.SaveFileEncode("save-"+kind, src, kind, false, encoded); err != nil {
			t.Fatalf("%s save: %v", kind, err)
		}
		data, err := os.ReadFile(encoded)
		if err != nil {
			t.Fatal(err)
		}
		want := "aGVsbG8td29ybGQtMTIz"
		if kind == "hex" {
			want = "68656c6c6f2d776f726c642d313233"
		}
		if string(data) != want {
			t.Fatalf("%s encoded = %q, want %q", kind, string(data), want)
		}

		decoded := filepath.Join(dir, "decoded."+kind)
		if err := app.SaveFileEncode("decode-"+kind, encoded, kind, true, decoded); err != nil {
			t.Fatalf("%s decode: %v", kind, err)
		}
		back, err := os.ReadFile(decoded)
		if err != nil {
			t.Fatal(err)
		}
		if string(back) != string(original) {
			t.Fatalf("%s round-trip = %q, want %q", kind, string(back), string(original))
		}
	}
}

func TestSaveFileEncodeErrorsAndCleanup(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "bad.b64")
	if err := os.WriteFile(src, []byte("!!!not-base64"), 0o644); err != nil {
		t.Fatal(err)
	}
	app := &App{}
	dest := filepath.Join(dir, "out.bin")
	if err := app.SaveFileEncode("save-bad", src, "base64", true, dest); err == nil {
		t.Fatal("expected decode error")
	}
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Fatalf("partial destination should be removed, stat err = %v", err)
	}

	if err := app.SaveFileEncode("", src, "base64", false, dest); err == nil {
		t.Fatal("expected error for empty job id")
	}
	if err := app.SaveFileEncode("j", src, "base64", false, ""); err == nil {
		t.Fatal("expected error for empty destination")
	}
	if err := app.SaveFileEncode("j", src, "yaml", false, dest); err == nil {
		t.Fatal("expected error for unsupported encoding")
	}
	if err := app.SaveFileEncode("j", src, "base64", false, src); err == nil {
		t.Fatal("expected error when source equals destination")
	}
	if _, err := app.ComputeFileEncode("j", []string{src}, "yaml", false); err == nil {
		t.Fatal("expected error for unsupported encoding")
	}
}

func TestPingRejectsInvalidTargetsBeforeDial(t *testing.T) {
	for _, tc := range []struct {
		location, base string
		first, last    int
	}{
		{"local", "172.22.1", 1, 33},
		{"", "172.22.1", 1, 1},
		{"ssh-id", "172.22.1", 0, 0},
		{"ssh-id", "172.22.1", 254, 255},
		{"ssh-id", "172.22.1", 3, 2},
		{"ssh-id", "172.22.1", 1, 33},
		{"ssh-id", "172.22.1.1", 1, 1},
		{"ssh-id", "172.22.1; id", 1, 1},
		{"ssh-id", "example.org", 1, 1},
		{"ssh-id", "0.0.0", 1, 1},
		{"ssh-id", "224.0.0", 1, 1},
	} {
		if _, err := (&App{}).Ping(context.Background(), tc.location, tc.base, tc.first, tc.last, "", ""); err == nil {
			t.Errorf("accepted %+v", tc)
		}
	}
}
