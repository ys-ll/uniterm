//go:build darwin

package main

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"
)

func TestDarwinClipboardFilesRoundTrip(t *testing.T) {
	dir := t.TempDir()
	// Resolve symlinks (macOS /var -> /private/var) so path comparisons match.
	if resolved, err := filepath.EvalSymlinks(dir); err == nil {
		dir = resolved
	}

	fileA := filepath.Join(dir, "hello world.txt")
	fileB := filepath.Join(dir, "中文测试.bin")
	subDir := filepath.Join(dir, "subdir")
	contentA := []byte("hello macOS RDP clipboard!")
	contentB := []byte{0x00, 0x01, 0x02, 0xff, 0xfe}

	if err := os.WriteFile(fileA, contentA, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fileB, contentB, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(subDir, 0700); err != nil {
		t.Fatal(err)
	}

	app := &App{}
	if err := app.setClipboardFiles([]string{fileA, subDir, fileB}); err != nil {
		t.Fatalf("setClipboardFiles failed: %v", err)
	}

	rawPaths, err := readClipboardFiles()
	if err != nil {
		t.Fatalf("readClipboardFiles failed: %v", err)
	}
	if len(rawPaths) != 3 {
		t.Fatalf("expected 3 raw clipboard paths, got %d: %v", len(rawPaths), rawPaths)
	}

	// ClipboardGetFiles skips directories and returns regular files with IDs.
	files := app.ClipboardGetFiles()
	if len(files) != 2 {
		t.Fatalf("expected 2 regular files, got %d: %+v", len(files), files)
	}
	if files[0].Name != "hello world.txt" || files[0].Size != int64(len(contentA)) || files[0].ID == "" {
		t.Fatalf("unexpected first file info: %+v", files[0])
	}
	if files[1].Name != "中文测试.bin" || files[1].Size != int64(len(contentB)) || files[1].ID == "" {
		t.Fatalf("unexpected second file info: %+v", files[1])
	}

	// Verify chunk reads by index and by ID.
	chunkA, err := app.ClipboardReadFileChunk(0, 6, 5)
	if err != nil {
		t.Fatalf("ClipboardReadFileChunk failed: %v", err)
	}
	decodedA, err := base64.StdEncoding.DecodeString(chunkA)
	if err != nil || string(decodedA) != "macOS" {
		t.Fatalf("unexpected chunkA: %q (err=%v)", decodedA, err)
	}

	chunkB, err := app.ClipboardReadFileChunkByID(files[1].ID, 0, 64)
	if err != nil {
		t.Fatalf("ClipboardReadFileChunkByID failed: %v", err)
	}
	decodedB, err := base64.StdEncoding.DecodeString(chunkB)
	if err != nil || string(decodedB) != string(contentB) {
		t.Fatalf("unexpected chunkB: %x (err=%v)", decodedB, err)
	}
}
