package main

import (
	"bytes"
	"context"
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"hash/crc32"
	"io"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/robfig/cron/v3"
	"github.com/ys-ll/uniterm/backend/firewall"
	"github.com/ys-ll/uniterm/backend/localsrv"
	"github.com/ys-ll/uniterm/backend/log"
	"github.com/ys-ll/uniterm/backend/netscan"
	"github.com/ys-ll/uniterm/backend/packetcap"
	"github.com/ys-ll/uniterm/backend/session"
	"gopkg.in/yaml.v3"
)

// FormatJSON validates and pretty-prints (or minifies) a JSON document.
// indent is one of "2" / "4" (spaces per level), "tab", or "min" (minify).
func (a *App) FormatJSON(input string, indent string) (string, error) {
	indentStr := "  "
	switch indent {
	case "min":
		indentStr = ""
	case "tab":
		indentStr = "\t"
	case "4":
		indentStr = "    "
	}
	if !json.Valid([]byte(input)) {
		var v any
		err := json.Unmarshal([]byte(input), &v)
		if syntax, ok := err.(*json.SyntaxError); ok {
			// Offset/LastIndex operate on byte offsets, which is fine for
			// locating the error; the column is byte-approximate for UTF-8.
			line := 1 + strings.Count(input[:syntax.Offset], "\n")
			col := int(syntax.Offset) - strings.LastIndexByte(input[:syntax.Offset], '\n')
			return "", fmt.Errorf("JSON syntax error at line %d, column %d: %s", line, col, syntax.Error())
		}
		if err != nil {
			return "", fmt.Errorf("invalid JSON: %w", err)
		}
		return "", fmt.Errorf("invalid JSON")
	}
	if indentStr == "" {
		var v any
		if err := json.Unmarshal([]byte(input), &v); err != nil {
			return "", err
		}
		out, err := json.Marshal(v)
		if err != nil {
			return "", err
		}
		return string(out), nil
	}
	var buf bytes.Buffer
	if err := json.Indent(&buf, []byte(input), "", indentStr); err != nil {
		return "", err
	}
	return buf.String(), nil
}

// HashString computes the common digest algorithms of the input string
// (UTF-8 bytes) and returns their lowercase hex representations.
func (a *App) HashString(input string) (map[string]string, error) {
	data := []byte(input)
	md5Sum := md5.Sum(data)
	sha1Sum := sha1.Sum(data)
	sha256Sum := sha256.Sum256(data)
	sha512Sum := sha512.Sum512(data)
	crc32Sum := crc32.ChecksumIEEE(data)
	return map[string]string{
		"md5":    hex.EncodeToString(md5Sum[:]),
		"sha1":   hex.EncodeToString(sha1Sum[:]),
		"sha256": hex.EncodeToString(sha256Sum[:]),
		"sha512": hex.EncodeToString(sha512Sum[:]),
		"crc32":  fmt.Sprintf("%08x", crc32Sum),
	}, nil
}

// FileHashResult is the per-file outcome of ComputeFileHashes.
type FileHashResult struct {
	Path      string            `json:"path"`
	Name      string            `json:"name"`
	Size      int64             `json:"size"`
	Hashes    map[string]string `json:"hashes"`
	Error     string            `json:"error"`
	Cancelled bool              `json:"cancelled"`
}

const fileHashChunkSize = 1024 * 1024

const fileHashProgressInterval = 200 * time.Millisecond

// fileHashTestHook, when set by tests, runs once a file has been opened and
// before any bytes are read.
var fileHashTestHook func()

func newFileHasher(algo string) hash.Hash {
	switch algo {
	case "md5":
		return md5.New()
	case "sha1":
		return sha1.New()
	case "sha256":
		return sha256.New()
	case "sha512":
		return sha512.New()
	case "crc32":
		return crc32.NewIEEE()
	}
	return nil
}

func normalizeFileHashAlgorithms(algorithms []string) ([]string, error) {
	seen := make(map[string]bool, len(algorithms))
	out := make([]string, 0, len(algorithms))
	for _, algo := range algorithms {
		algo = strings.ToLower(strings.TrimSpace(algo))
		if algo == "" {
			continue
		}
		if newFileHasher(algo) == nil {
			return nil, fmt.Errorf("unsupported hash algorithm: %q", algo)
		}
		if seen[algo] {
			continue
		}
		seen[algo] = true
		out = append(out, algo)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no hash algorithm selected")
	}
	return out, nil
}

func (a *App) registerFileHashJob(jobID string, cancel context.CancelFunc) {
	a.fileHashJobsMu.Lock()
	defer a.fileHashJobsMu.Unlock()
	if a.fileHashJobs == nil {
		a.fileHashJobs = make(map[string]context.CancelFunc)
	}
	if prev, ok := a.fileHashJobs[jobID]; ok {
		prev()
	}
	a.fileHashJobs[jobID] = cancel
}

func (a *App) clearFileHashJob(jobID string) {
	a.fileHashJobsMu.Lock()
	delete(a.fileHashJobs, jobID)
	a.fileHashJobsMu.Unlock()
}

// CancelFileHash cancels a running ComputeFileHashes job by id. It is a no-op
// for unknown or already finished jobs.
func (a *App) CancelFileHash(jobID string) {
	a.fileHashJobsMu.Lock()
	cancel := a.fileHashJobs[jobID]
	a.fileHashJobsMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// ComputeFileHashes hashes each file in paths with the selected algorithms.
// Each file is read once and every selected hasher receives the same bytes,
// so additional algorithms do not add IO. The job can be cancelled through
// CancelFileHash(jobID); unstarted files are returned with Cancelled set.
// Per-file failures are reported in FileHashResult.Error and never abort the
// remaining files. Progress is reported via tools:file-hash-progress events.
func (a *App) ComputeFileHashes(jobID string, paths []string, algorithms []string) ([]FileHashResult, error) {
	if strings.TrimSpace(jobID) == "" {
		return nil, fmt.Errorf("job id is required")
	}
	algos, err := normalizeFileHashAlgorithms(algorithms)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a.registerFileHashJob(jobID, cancel)
	defer a.clearFileHashJob(jobID)

	results := make([]FileHashResult, len(paths))
	buf := make([]byte, fileHashChunkSize)
	for i, path := range paths {
		res := FileHashResult{
			Path:   path,
			Name:   filepath.Base(path),
			Hashes: map[string]string{},
		}
		if ctx.Err() != nil {
			res.Cancelled = true
			results[i] = res
			continue
		}
		confined, err := a.confineLocalPath(path)
		if err != nil {
			res.Error = err.Error()
			results[i] = res
			continue
		}
		a.hashOneFile(ctx, jobID, i, path, confined, algos, buf, &res)
		results[i] = res
	}
	return results, nil
}

func (a *App) hashOneFile(ctx context.Context, jobID string, index int, path, confined string, algos []string, buf []byte, res *FileHashResult) {
	info, err := os.Stat(confined)
	if err != nil {
		res.Error = err.Error()
		return
	}
	if info.IsDir() {
		res.Error = "path is a directory"
		return
	}
	res.Size = info.Size()

	hashers := make([]hash.Hash, len(algos))
	writers := make([]io.Writer, len(algos))
	for i, algo := range algos {
		hashers[i] = newFileHasher(algo)
		writers[i] = hashers[i]
	}

	f, closeFile, err := openFileForJob(ctx, confined)
	if err != nil {
		res.Error = err.Error()
		return
	}
	defer closeFile()
	if fileHashTestHook != nil {
		fileHashTestHook()
	}

	multi := io.MultiWriter(writers...)
	var loaded int64
	lastEmit := time.Now()
	a.emitFileHashProgress(jobID, index, path, 0, res.Size)
	for {
		if ctx.Err() != nil {
			res.Cancelled = true
			break
		}
		n, readErr := f.Read(buf)
		if n > 0 {
			_, _ = multi.Write(buf[:n])
			loaded += int64(n)
			if now := time.Now(); now.Sub(lastEmit) >= fileHashProgressInterval {
				a.emitFileHashProgress(jobID, index, path, loaded, res.Size)
				lastEmit = now
			}
		}
		if readErr != nil {
			if readErr != io.EOF {
				if ctx.Err() != nil {
					res.Cancelled = true
				} else {
					res.Error = readErr.Error()
				}
			}
			break
		}
		if ctx.Err() != nil {
			res.Cancelled = true
			break
		}
	}
	if res.Cancelled || res.Error != "" {
		return
	}
	for i, algo := range algos {
		res.Hashes[algo] = hex.EncodeToString(hashers[i].Sum(nil))
	}
	a.emitFileHashProgress(jobID, index, path, loaded, res.Size)
}

func (a *App) emitFileHashProgress(jobID string, index int, path string, loaded, total int64) {
	a.emit("tools:file-hash-progress", map[string]any{
		"jobId":  jobID,
		"index":  index,
		"path":   path,
		"loaded": loaded,
		"total":  total,
	})
}

// openFileForJob opens path and returns a cleanup func. Closing the handle
// from a cancellation goroutine unblocks a pending Read on slow or network
// storage, where a per-chunk ctx check alone would wait.
func openFileForJob(ctx context.Context, path string) (*os.File, func(), error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	stopClose := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			_ = f.Close()
		case <-stopClose:
		}
	}()
	return f, func() {
		close(stopClose)
		_ = f.Close() // may already be closed by the cancel watcher
	}, nil
}

// fileEncodeInlineLimit is the largest encoded output (in bytes) returned to
// the frontend inline. Larger outputs must be written with SaveFileEncode so
// they never cross the IPC boundary as a single string.
const fileEncodeInlineLimit int64 = 5 * 1024 * 1024

// FileEncodeResult is the per-file outcome of ComputeFileEncode.
type FileEncodeResult struct {
	Path       string `json:"path"`
	Name       string `json:"name"`
	Size       int64  `json:"size"`
	OutputSize int64  `json:"outputSize"`
	Output     string `json:"output"`
	TooLarge   bool   `json:"tooLarge"`
	Error      string `json:"error"`
	Cancelled  bool   `json:"cancelled"`
}

func normalizeFileEncodeKind(encoding string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(encoding)) {
	case "base64":
		return "base64", nil
	case "hex":
		return "hex", nil
	default:
		return "", fmt.Errorf("unsupported encoding: %q", encoding)
	}
}

// encodedFileSize predicts the encoded length of an input of size bytes.
func encodedFileSize(kind string, size int64) int64 {
	if kind == "hex" {
		return size * 2
	}
	return ((size + 2) / 3) * 4
}

// ComputeFileEncode encodes or decodes each file with Base64 or Hex.
// Encode mode returns the output inline when it fits fileEncodeInlineLimit
// and reports TooLarge otherwise. Decode mode validates the input and reports
// the decoded OutputSize; the decoded bytes stay in the save step. The job
// can be cancelled through CancelFileEncode(jobID).
func (a *App) ComputeFileEncode(jobID string, paths []string, encoding string, decode bool) ([]FileEncodeResult, error) {
	if strings.TrimSpace(jobID) == "" {
		return nil, fmt.Errorf("job id is required")
	}
	kind, err := normalizeFileEncodeKind(encoding)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a.registerFileHashJob(jobID, cancel)
	defer a.clearFileHashJob(jobID)

	results := make([]FileEncodeResult, len(paths))
	for i, path := range paths {
		res := FileEncodeResult{Path: path, Name: filepath.Base(path)}
		if ctx.Err() != nil {
			res.Cancelled = true
			results[i] = res
			continue
		}
		confined, err := a.confineLocalPath(path)
		if err != nil {
			res.Error = err.Error()
			results[i] = res
			continue
		}
		a.encodeOneFile(ctx, jobID, i, path, confined, kind, decode, &res)
		results[i] = res
	}
	return results, nil
}

func (a *App) encodeOneFile(ctx context.Context, jobID string, index int, path, confined, kind string, decode bool, res *FileEncodeResult) {
	info, err := os.Stat(confined)
	if err != nil {
		res.Error = err.Error()
		return
	}
	if info.IsDir() {
		res.Error = "path is a directory"
		return
	}
	res.Size = info.Size()

	if !decode {
		res.OutputSize = encodedFileSize(kind, info.Size())
		if res.OutputSize > fileEncodeInlineLimit {
			// Verify the file is readable without loading its contents.
			_, closeFile, err := openFileForJob(ctx, confined)
			if err != nil {
				res.Error = err.Error()
				return
			}
			closeFile()
			res.TooLarge = true
			return
		}
	}

	f, closeFile, err := openFileForJob(ctx, confined)
	if err != nil {
		res.Error = err.Error()
		return
	}
	defer closeFile()

	lastEmit := time.Now()
	progress := &fileProgressReader{
		r:   f,
		ctx: ctx,
		onRead: func(loaded int64) {
			if now := time.Now(); now.Sub(lastEmit) >= fileHashProgressInterval {
				a.emitFileEncodeProgress(jobID, index, path, loaded, res.Size)
				lastEmit = now
			}
		},
	}
	a.emitFileEncodeProgress(jobID, index, path, 0, res.Size)

	if !decode {
		var out bytes.Buffer
		if _, err := io.CopyBuffer(&out, progress, make([]byte, fileHashChunkSize)); err != nil {
			if ctx.Err() != nil {
				res.Cancelled = true
			} else {
				res.Error = err.Error()
			}
			return
		}
		if kind == "base64" {
			res.Output = base64.StdEncoding.EncodeToString(out.Bytes())
		} else {
			res.Output = hex.EncodeToString(out.Bytes())
		}
		res.OutputSize = int64(len(res.Output))
		a.emitFileEncodeProgress(jobID, index, path, res.Size, res.Size)
		return
	}

	var reader io.Reader
	if kind == "base64" {
		reader = base64.NewDecoder(base64.StdEncoding, newCleanBase64Reader(progress))
	} else {
		reader = hex.NewDecoder(&whitespaceStripReader{src: progress})
	}
	written, err := io.CopyBuffer(io.Discard, reader, make([]byte, fileHashChunkSize))
	if err != nil {
		if ctx.Err() != nil {
			res.Cancelled = true
		} else {
			res.Error = err.Error()
		}
		return
	}
	res.OutputSize = written
	a.emitFileEncodeProgress(jobID, index, path, res.Size, res.Size)
}

// SaveFileEncode streams the encoded or decoded contents of srcPath into
// destPath without passing the output through the frontend. The job can be
// cancelled through CancelFileEncode(jobID); failed or cancelled writes remove
// the partial destination file.
func (a *App) SaveFileEncode(jobID, srcPath, encoding string, decode bool, destPath string) error {
	if strings.TrimSpace(jobID) == "" {
		return fmt.Errorf("job id is required")
	}
	if strings.TrimSpace(destPath) == "" {
		return fmt.Errorf("destination path is required")
	}
	kind, err := normalizeFileEncodeKind(encoding)
	if err != nil {
		return err
	}
	originalSrc := srcPath
	srcPath, err = a.confineLocalPath(srcPath)
	if err != nil {
		return err
	}
	destPath, err = a.confineLocalPath(destPath)
	if err != nil {
		return err
	}
	info, err := os.Stat(srcPath)
	if err != nil {
		return err
	}
	if info.IsDir() {
		return fmt.Errorf("path is a directory")
	}
	if destInfo, statErr := os.Stat(destPath); statErr == nil && os.SameFile(info, destInfo) {
		return fmt.Errorf("source and destination are the same file")
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a.registerFileHashJob(jobID, cancel)
	defer a.clearFileHashJob(jobID)

	src, closeSrc, err := openFileForJob(ctx, srcPath)
	if err != nil {
		return err
	}
	defer closeSrc()

	out, err := os.Create(destPath)
	if err != nil {
		return err
	}
	keepDest := false
	defer func() {
		_ = out.Close()
		if !keepDest {
			_ = os.Remove(destPath)
		}
	}()

	lastEmit := time.Now()
	progress := &fileProgressReader{
		r:   src,
		ctx: ctx,
		onRead: func(loaded int64) {
			if now := time.Now(); now.Sub(lastEmit) >= fileHashProgressInterval {
				a.emitFileEncodeProgress(jobID, 0, originalSrc, loaded, info.Size())
				lastEmit = now
			}
		},
	}
	a.emitFileEncodeProgress(jobID, 0, originalSrc, 0, info.Size())

	buf := make([]byte, fileHashChunkSize)
	if decode {
		var reader io.Reader
		if kind == "base64" {
			reader = base64.NewDecoder(base64.StdEncoding, newCleanBase64Reader(progress))
		} else {
			reader = hex.NewDecoder(&whitespaceStripReader{src: progress})
		}
		_, err = io.CopyBuffer(out, reader, buf)
	} else if kind == "base64" {
		enc := base64.NewEncoder(base64.StdEncoding, out)
		_, err = io.CopyBuffer(enc, progress, buf)
		if closeErr := enc.Close(); err == nil {
			err = closeErr
		}
	} else {
		enc := hex.NewEncoder(out)
		_, err = io.CopyBuffer(enc, progress, buf)
	}
	if err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("cancelled")
		}
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	keepDest = true
	a.emitFileEncodeProgress(jobID, 0, originalSrc, info.Size(), info.Size())
	return nil
}

// CancelFileEncode cancels a running ComputeFileEncode or SaveFileEncode job.
func (a *App) CancelFileEncode(jobID string) {
	a.CancelFileHash(jobID)
}

func (a *App) emitFileEncodeProgress(jobID string, index int, path string, loaded, total int64) {
	a.emit("tools:file-encode-progress", map[string]any{
		"jobId":  jobID,
		"index":  index,
		"path":   path,
		"loaded": loaded,
		"total":  total,
	})
}

// fileProgressReader checks ctx before each read and reports cumulative bytes.
type fileProgressReader struct {
	r      io.Reader
	ctx    context.Context
	onRead func(loaded int64)
	loaded int64
}

func (p *fileProgressReader) Read(b []byte) (int, error) {
	if err := p.ctx.Err(); err != nil {
		return 0, err
	}
	n, err := p.r.Read(b)
	if n > 0 {
		p.loaded += int64(n)
		if p.onRead != nil {
			p.onRead(p.loaded)
		}
	}
	return n, err
}

// whitespaceStripReader drops ASCII whitespace so line-wrapped Base64/Hex
// inputs decode the same as their single-line form.
type whitespaceStripReader struct {
	src     io.Reader
	raw     []byte
	pos     int
	pending error
	done    bool
}

func (r *whitespaceStripReader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	for {
		if r.pos >= len(r.raw) {
			if r.pending != nil {
				err := r.pending
				r.pending = nil
				return 0, err
			}
			if r.done {
				return 0, io.EOF
			}
			if r.raw == nil {
				r.raw = make([]byte, 32*1024)
			}
			n, err := r.src.Read(r.raw)
			r.raw = r.raw[:n]
			r.pos = 0
			if err != nil {
				r.pending = err
				r.done = true
			}
			if n == 0 {
				continue
			}
		}
		filled := 0
		for r.pos < len(r.raw) && filled < len(p) {
			b := r.raw[r.pos]
			r.pos++
			switch b {
			case ' ', '\t', '\r', '\n':
				continue
			}
			p[filled] = b
			filled++
		}
		if filled > 0 {
			return filled, nil
		}
	}
}

// cleanBase64Reader strips whitespace, maps the URL-safe alphabet to the
// standard one and appends missing padding so standard Base64 decoding can
// run as a stream.
type cleanBase64Reader struct {
	src   *whitespaceStripReader
	count int64
	pad   []byte
	done  bool
}

func newCleanBase64Reader(r io.Reader) *cleanBase64Reader {
	return &cleanBase64Reader{src: &whitespaceStripReader{src: r}}
}

func (c *cleanBase64Reader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if len(c.pad) > 0 {
		n := copy(p, c.pad)
		c.pad = c.pad[n:]
		return n, nil
	}
	if c.done {
		return 0, io.EOF
	}
	n, err := c.src.Read(p)
	for i := 0; i < n; i++ {
		switch p[i] {
		case '-':
			p[i] = '+'
		case '_':
			p[i] = '/'
		}
	}
	c.count += int64(n)
	if err == nil {
		return n, nil
	}
	if err != io.EOF {
		return n, err
	}
	c.done = true
	switch c.count % 4 {
	case 1:
		return n, fmt.Errorf("invalid base64 length")
	case 2:
		c.pad = []byte{'=', '='}
	case 3:
		c.pad = []byte{'='}
	}
	if n == 0 && len(c.pad) > 0 {
		m := copy(p, c.pad)
		c.pad = c.pad[m:]
		return m, nil
	}
	if n > 0 {
		return n, nil
	}
	return 0, io.EOF
}

// EncodeString encodes or decodes the input using the given encoding
// ("base64" or "hex"). decode=false encodes, decode=true decodes.
// Decoding is tolerant: all whitespace inside the input is stripped, and
// base64 tries the standard / raw / URL-safe variants in turn.
func (a *App) EncodeString(input string, encoding string, decode bool) (string, error) {
	if decode {
		cleaned := strings.Map(func(r rune) rune {
			switch r {
			case ' ', '\n', '\r', '\t':
				return -1
			}
			return r
		}, input)
		switch encoding {
		case "base64":
			var lastErr error
			for _, enc := range []*base64.Encoding{
				base64.StdEncoding, base64.RawStdEncoding,
				base64.URLEncoding, base64.RawURLEncoding,
			} {
				out, err := enc.DecodeString(cleaned)
				if err == nil {
					return string(out), nil
				}
				lastErr = err
			}
			return "", fmt.Errorf("base64 decode failed: %w", lastErr)
		case "hex":
			out, err := hex.DecodeString(cleaned)
			if err != nil {
				return "", fmt.Errorf("hex decode failed: %w", err)
			}
			return string(out), nil
		default:
			return "", fmt.Errorf("unsupported encoding: %q", encoding)
		}
	}
	switch encoding {
	case "base64":
		return base64.StdEncoding.EncodeToString([]byte(input)), nil
	case "hex":
		return hex.EncodeToString([]byte(input)), nil
	default:
		return "", fmt.Errorf("unsupported encoding: %q", encoding)
	}
}

// CronNextRuns parses a standard 5-field (or @-descriptor) cron expression
// and returns the next `count` fire times in local time (RFC3339 strings).
func (a *App) CronNextRuns(expr string, count int) ([]string, error) {
	if count <= 0 || count > 100 {
		count = 5
	}
	sched, err := cron.ParseStandard(strings.TrimSpace(expr))
	if err != nil {
		return nil, fmt.Errorf("invalid cron expression: %w", err)
	}
	out := make([]string, 0, count)
	next := time.Now()
	for i := 0; i < count; i++ {
		next = sched.Next(next)
		out = append(out, next.Format("2006-01-02 15:04:05 MST"))
	}
	return out, nil
}

// YamlToJson converts a YAML document to pretty-printed JSON (2 spaces).
func (a *App) YamlToJson(input string) (string, error) {
	var v any
	if err := yaml.Unmarshal([]byte(input), &v); err != nil {
		return "", fmt.Errorf("invalid YAML: %w", err)
	}
	out, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return "", err
	}
	return string(out), nil
}

// JsonToYaml converts a JSON document to YAML.
func (a *App) JsonToYaml(input string) (string, error) {
	var v any
	dec := json.NewDecoder(strings.NewReader(input))
	dec.UseNumber()
	if err := dec.Decode(&v); err != nil {
		return "", fmt.Errorf("invalid JSON: %w", err)
	}
	out, err := yaml.Marshal(convertJSONNumbers(v))
	if err != nil {
		return "", err
	}
	return string(out), nil
}

// convertJSONNumbers turns json.Number values into int64/float64 so
// yaml.Marshal renders them as numbers instead of quoted strings.
func convertJSONNumbers(v any) any {
	switch t := v.(type) {
	case map[string]any:
		for k, val := range t {
			t[k] = convertJSONNumbers(val)
		}
		return t
	case []any:
		for i, val := range t {
			t[i] = convertJSONNumbers(val)
		}
		return t
	case json.Number:
		if i, err := t.Int64(); err == nil {
			return i
		}
		if f, err := t.Float64(); err == nil {
			return f
		}
		return t.String()
	default:
		return v
	}
}

// StartHTTPServer starts an HTTP file server serving rootDir on port.
// When listDir is true, directory contents are listed. Returns the server id.
func (a *App) StartHTTPServer(rootDir string, port int, listDir bool, timeoutSeconds int) (string, error) {
	return a.localsrvManager.StartHTTPServer(localsrv.HTTPConfig{
		RootDir:        rootDir,
		Port:           port,
		ListDir:        listDir,
		TimeoutSeconds: timeoutSeconds,
	})
}

// StartTFTPServer starts a TFTP server serving rootDir on UDP port.
// blockSize overrides the default 512-byte block size. Returns the server id.
func (a *App) StartTFTPServer(rootDir string, port, blockSize int, timeoutSeconds int) (string, error) {
	return a.localsrvManager.StartTFTPServer(localsrv.TFTPConfig{
		RootDir:        rootDir,
		Port:           port,
		BlockSize:      blockSize,
		TimeoutSeconds: timeoutSeconds,
	})
}

// StartSSHServer starts an SSH server serving rootDir on port: an interactive
// local shell plus an SFTP subsystem restricted to rootDir. Authentication is
// by username/password; both are required. Returns the server id.
func (a *App) StartSSHServer(rootDir string, port int, username, password string, timeoutSeconds int) (string, error) {
	return a.localsrvManager.StartSSHServer(localsrv.SSHConfig{
		RootDir:        rootDir,
		Port:           port,
		Username:       username,
		Password:       password,
		TimeoutSeconds: timeoutSeconds,
	})
}

// StartFTPServer starts an FTP server serving rootDir on port.
// When anonymous is true, any login is accepted. Returns the server id.
func (a *App) StartFTPServer(rootDir string, port int, username, password string, anonymous, utf8 bool, timeoutSeconds int) (string, error) {
	return a.localsrvManager.StartFTPServer(localsrv.FTPConfig{
		RootDir:        rootDir,
		Port:           port,
		Username:       username,
		Password:       password,
		Anonymous:      anonymous,
		UTF8:           utf8,
		TimeoutSeconds: timeoutSeconds,
	})
}

// StopLocalServer stops a running local server by id. A no-op for unknown ids.
func (a *App) StopLocalServer(id string) {
	a.localsrvManager.Stop(id)
}

// StartTelnetServer starts a Telnet server on port. The password is required.
// Returns the server id.
func (a *App) StartTelnetServer(port int, password string, timeoutSeconds int) (string, error) {
	return a.localsrvManager.StartTelnetServer(localsrv.TelnetConfig{
		Port:           port,
		Password:       password,
		TimeoutSeconds: timeoutSeconds,
	})
}

// StartNFSServer starts the experimental NFSv4 server on port. The filesystem
// is in-memory (data lost on stop). Returns the server id.
func (a *App) StartNFSServer(port int, timeoutSeconds int) (string, error) {
	return a.localsrvManager.StartNFSServer(localsrv.NFSConfig{
		Port:           port,
		TimeoutSeconds: timeoutSeconds,
	})
}

// StartS3Server starts the experimental S3-compatible server exposing rootDir
// as an object store on port. Access/secret keys are accepted for client
// compatibility but not cryptographically verified. Returns the server id.
func (a *App) StartS3Server(rootDir string, port int, accessKey, secretKey string, timeoutSeconds int) (string, error) {
	return a.localsrvManager.StartS3Server(localsrv.S3Config{
		RootDir:        rootDir,
		Port:           port,
		AccessKey:      accessKey,
		SecretKey:      secretKey,
		TimeoutSeconds: timeoutSeconds,
	})
}

// StartWebDAVServer starts a WebDAV server serving rootDir on port, secured by
// HTTP Basic authentication (username/password). Returns the server id.
func (a *App) StartWebDAVServer(rootDir string, port int, username, password string, timeoutSeconds int) (string, error) {
	return a.localsrvManager.StartWebDAVServer(localsrv.WebDAVConfig{
		RootDir:        rootDir,
		Port:           port,
		Username:       username,
		Password:       password,
		TimeoutSeconds: timeoutSeconds,
	})
}

// ── Network Scanner tool (IP-range scan + per-host port scan) ──
// Scans run asynchronously; results stream back as "netscan:*" events
// carrying the scanId returned here.

// GetLocalSubnet returns the /24 subnet of the primary outbound interface
// (first three octets plus this machine's own last octet), so the frontend
// can prefill the IP-range inputs in Moba-style base + last-octet form.
func (a *App) GetLocalSubnet() (netscan.LocalSubnet, error) {
	return netscan.DetectLocalSubnet()
}

func (a *App) LocalPingRanges() ([]netscan.PingRange, error) {
	return netscan.LocalPingRanges()
}

// Ping uses the worker for "local" and a saved SSH connection for a remote
// batch. Both return results in address order.
func (a *App) Ping(ctx context.Context, connID, base string, first, last int, user, password string) ([]netscan.PingResult, error) {
	if connID == "local" {
		return netscan.PingLocal(ctx, base, first, last)
	}
	if connID == "" || first < 1 || last > 254 || first > last || last-first >= 32 {
		return nil, errors.New("select an SSH connection and 1-32 addresses")
	}
	prefix, err := netip.ParseAddr(base + ".0")
	if err != nil || !prefix.Is4() || !(prefix.IsGlobalUnicast() || prefix.IsLoopback()) {
		return nil, errors.New("expected an IPv4 prefix")
	}
	octets := prefix.As4()
	addrs := make([]netip.Addr, last-first+1)
	for i := range addrs {
		octets[3] = byte(first + i)
		addr := netip.AddrFrom4(octets)
		if !(addr.IsGlobalUnicast() || addr.IsLoopback()) {
			return nil, errors.New("expected an IPv4 prefix")
		}
		addrs[i] = addr
	}
	resolve, err := a.connResolver()
	if err != nil {
		return nil, err
	}
	cfg, ok := withRemoteCredOverride(resolve, connID, user, password)(connID)
	if !ok || cfg.Host == "" || cfg.User == "" {
		return nil, errors.New("SSH connection unavailable")
	}
	cfg, err = a.materializeProxy(cfg)
	if err != nil {
		return nil, err
	}
	hosts, err := session.PingSSHHosts(ctx, cfg, addrs)
	if err != nil {
		return nil, err
	}
	results := make([]netscan.PingResult, len(hosts))
	for i, host := range hosts {
		switch {
		case host.Err != nil:
			results[i] = netscan.PingResult{State: "error"}
		case !host.Replied:
			results[i] = netscan.PingResult{State: "silent"}
		default:
			results[i] = netscan.ParsePingReply(host.Out)
		}
	}
	return results, nil
}

// StartIPScan scans [startIP, endIP] for alive hosts (TCP liveness, service
// ports, MAC from the ARP cache, reverse-DNS hostname). Returns the scan id.
func (a *App) StartIPScan(startIP, endIP string) (string, error) {
	return a.netscanManager.StartIPScan(startIP, endIP)
}

// StopIPScan cancels a running IP scan. A no-op for unknown/finished ids.
func (a *App) StopIPScan(scanId string) {
	a.netscanManager.Stop(scanId)
}

// StartPortScan scans one host's ports: the known-ports list when commonOnly
// is true, otherwise the inclusive range [startPort, endPort] (1-65535).
// workers caps the concurrent probes (<=0 uses the backend default).
// Returns the scan id.
func (a *App) StartPortScan(host string, commonOnly bool, startPort, endPort, workers int) (string, error) {
	return a.netscanManager.StartPortScan(host, commonOnly, startPort, endPort, workers)
}

// StopPortScan cancels a running port scan. A no-op for unknown/finished ids.
func (a *App) StopPortScan(scanId string) {
	a.netscanManager.Stop(scanId)
}

// ListCaptureInterfaces returns the interfaces that can be captured on,
// ordered with the most likely-to-work (real, non-loopback, has an IP) first.
// On Windows this is available without elevation; starting a capture is where
// an elevated worker may be spawned.
func (a *App) ListCaptureInterfaces() []packetcap.Interface {
	return packetcap.ListInterfaces()
}

// StartCapture begins a live packet capture on the selected interface with the
// given filter. When uniTerm runs unelevated it transparently spawns an
// elevated worker (runas) that does the raw-socket capture and streams packets
// back; an admin-rights prompt may appear unless the system suppresses UAC
// prompts. Returns the capture id.
func (a *App) StartCapture(cfg packetcap.CaptureConfig) (string, error) {
	return a.packetcapManager.Start(cfg)
}

// StopCapture stops the capture with the given id. A no-op for unknown or
// already-finished ids.
func (a *App) StopCapture(captureId string) {
	log.Writef("pktcap StopCapture called id=%q", captureId)
	a.packetcapManager.Stop(captureId)
}

// ListRemoteInterfaces enumerates the network interfaces of a remote Linux /
// macOS host over SSH (tcpdump host). user/password are inline credentials
// resolved by the frontend's credential dialog for a connection with nothing
// saved; they only fill empty fields (same semantics as tunnels).
func (a *App) ListRemoteInterfaces(connID, user, password string) ([]packetcap.Interface, error) {
	r, err := a.resolveRemoteSSH(connID, user, password)
	if err != nil {
		return nil, err
	}
	return packetcap.ListRemoteInterfaces(r)
}

// StartRemoteCapture begins a remote packet capture: it connects to the SSH
// host referenced by cfg.RemoteConnID, runs tcpdump there and streams the
// resulting frames back through the same capture pipeline as local captures.
// user/password are inline credentials resolved by the frontend for a
// connection with nothing saved (fill empty fields only). Returns the capture
// id.
func (a *App) StartRemoteCapture(cfg packetcap.CaptureConfig, user, password string) (string, error) {
	// Remote captures must carry the resolved SSH target before the manager
	// will accept them; resolve from the saved connection now.
	r, err := a.resolveRemoteSSH(cfg.RemoteConnID, user, password)
	if err != nil {
		return "", err
	}
	cfg.Remote = true
	cfg.SSHConfig = r
	return a.packetcapManager.Start(cfg)
}

// resolveRemoteSSH resolves a saved connection id into a ResolvedSSH dial
// target, applying the same "inline credentials only fill empty fields" rule as
// tunnels (withExitCredOverride) so a connection without saved credentials can
// still be used with a one-time password from the UI.
func (a *App) resolveRemoteSSH(connID, user, password string) (*packetcap.ResolvedSSH, error) {
	resolve, err := a.connResolver()
	if err != nil {
		return nil, fmt.Errorf("connections unavailable: %w", err)
	}
	// 远程抓包必须优先采用前端本次输入的账密（用户显式重新输入，往往是为了
	// 纠正连接里已存的旧/错误密码）。若沿用隧道“只填空缺”的 withExitCredOverride，
	// 连接里已存的密码会一直压过新输入值，导致输对也登录失败。
	resolve = withRemoteCredOverride(resolve, connID, user, password)
	cfg, ok := resolve(connID)
	if !ok {
		return nil, fmt.Errorf("remote connection %q not found", connID)
	}
	if cfg.Host == "" || cfg.User == "" {
		return nil, fmt.Errorf("remote connection %q has no host/user", connID)
	}
	return &packetcap.ResolvedSSH{
		Host:       cfg.Host,
		Port:       cfg.Port,
		User:       cfg.User,
		Password:   cfg.Password,
		AuthType:   cfg.AuthType,
		KeyPath:    cfg.KeyPath,
		KeyContent: cfg.KeyContent,
		IdentityID: cfg.IdentityId,
	}, nil
}

// withRemoteCredOverride prioritises the user/password supplied inline by the
// frontend over whatever the connection config already holds. This is the
// correct semantic for remote packet capture: the user dialogs in fresh
// credentials precisely to correct a stale/wrong password, so the new values
// must win. For key-based auth (password is not used) we never overwrite the
// password, only the user field.
func withRemoteCredOverride(resolve session.ConnResolver, exitID, user, password string) session.ConnResolver {
	return func(id string) (session.ConnectionConfig, bool) {
		cfg, ok := resolve(id)
		if !ok || id != exitID {
			return cfg, ok
		}
		if user != "" {
			cfg.User = user
		}
		isKey := cfg.AuthType == "key" || cfg.AuthType == "keyText"
		if password != "" && !isKey {
			cfg.Password = password
		}
		return cfg, true
	}
}

// firewallResolve resolves a saved connection id into a firewall.ResolvedSSH
// dial target, applying the same "inline credentials only fill empty fields"
// rule as remote captures. Called by every firewall bound method.
func (a *App) firewallResolve(connID, user, password string) (*firewall.ResolvedSSH, error) {
	resolve, err := a.connResolver()
	if err != nil {
		return nil, fmt.Errorf("connections unavailable: %w", err)
	}
	resolve = withRemoteCredOverride(resolve, connID, user, password)
	cfg, ok := resolve(connID)
	if !ok {
		return nil, fmt.Errorf("remote connection %q not found", connID)
	}
	if cfg.Host == "" || cfg.User == "" {
		return nil, fmt.Errorf("remote connection %q has no host/user", connID)
	}
	return &firewall.ResolvedSSH{
		Host:       cfg.Host,
		Port:       cfg.Port,
		User:       cfg.User,
		Password:   cfg.Password,
		AuthType:   cfg.AuthType,
		KeyPath:    cfg.KeyPath,
		KeyContent: cfg.KeyContent,
		IdentityID: cfg.IdentityId,
	}, nil
}

// FirewallProbe detects which firewall backend the remote host has and whether
// it is active. Returns an error wrapping firewall.ErrNotInstalled when neither
// firewalld nor ufw is present. user/password are inline credentials resolved
// by the frontend for a connection with nothing saved.
func (a *App) FirewallProbe(connID, user, password string) (*firewall.Status, error) {
	r, err := a.firewallResolve(connID, user, password)
	if err != nil {
		return nil, err
	}
	ev := map[string]any{"host": r.Host}
	status, err := a.firewallManager.Probe(r)
	ev["status"] = status
	if err != nil {
		if errors.Is(err, firewall.ErrNotInstalled) {
			a.emit(firewall.EventError, map[string]any{"host": r.Host, "message": err.Error()})
		}
		return status, err
	}
	a.emit(firewall.EventStatus, ev)
	return status, nil
}

// FirewallSetEnabled turns the detected firewall on (enable) or off (disable).
func (a *App) FirewallSetEnabled(connID, user, password string, enable bool) error {
	r, err := a.firewallResolve(connID, user, password)
	if err != nil {
		return err
	}
	if err := a.firewallManager.SetEnabled(r, enable); err != nil {
		return err
	}
	// Refresh status so the UI reflects the new active state.
	_, _ = a.FirewallProbe(connID, user, password)
	return nil
}

// FirewallSetAutoStart toggles whether the detected firewall starts on boot
// (systemctl enable/disable). It does not change the current runtime state or
// rules, so a lockout check is not needed.
func (a *App) FirewallSetAutoStart(connID, user, password string, enable bool) error {
	r, err := a.firewallResolve(connID, user, password)
	if err != nil {
		return err
	}
	if err := a.firewallManager.SetAutoStart(r, enable); err != nil {
		return err
	}
	// Refresh status so the UI reflects the new auto-start state.
	_, _ = a.FirewallProbe(connID, user, password)
	return nil
}

// FirewallSaveConfig writes the desired port rules to the server's persistent
// configuration. For firewalld this deliberately does not reload the runtime
// configuration; FirewallApplyConfig performs that separate step.
func (a *App) FirewallSaveConfig(connID, user, password string, rules []firewall.PortRule) error {
	r, err := a.firewallResolve(connID, user, password)
	if err != nil {
		return err
	}
	return a.firewallManager.SaveConfig(r, rules)
}

// FirewallApplyConfig reloads the persistent configuration into the running
// firewall after verifying that SSH cannot be locked out.
func (a *App) FirewallApplyConfig(connID, user, password string) error {
	r, err := a.firewallResolve(connID, user, password)
	if err != nil {
		return err
	}
	return a.firewallManager.ApplyConfig(r)
}

// FirewallListRules returns the current port rules for display.
func (a *App) FirewallListRules(connID, user, password string) ([]firewall.PortRule, error) {
	r, err := a.firewallResolve(connID, user, password)
	if err != nil {
		return nil, err
	}
	return a.firewallManager.ListRules(r)
}

// TunnelStore methods

func (a *App) SaveTunnels(data session.TunnelStoreData) error {
	if a.tunnelStore == nil {
		return fmt.Errorf("tunnel store not initialized")
	}
	err := a.tunnelStore.Save(data)
	if err == nil {
		// Cancel pending reconnects as well as live forwards when a tunnel is
		// removed, including deletions saved by another window.
		if a.tunnelService != nil {
			kept := make(map[string]bool, len(data.Tunnels))
			for _, tunnel := range data.Tunnels {
				kept[tunnel.ID] = true
			}
			a.tunnelStartsMu.Lock()
			for id, request := range a.tunnelStarts {
				if !kept[id] {
					request.cancel()
				}
			}
			a.tunnelStartsMu.Unlock()
			for _, state := range a.tunnelService.TunnelStates() {
				if !kept[state.ID] {
					a.tunnelService.StopTunnel(state.ID)
				}
			}
		}
		a.emit("store:tunnels:changed", data)
	}
	return err
}

func (a *App) LoadTunnels() (session.TunnelStoreData, error) {
	if a.tunnelStore == nil {
		return session.TunnelStoreData{}, fmt.Errorf("tunnel store not initialized")
	}
	return a.tunnelStore.Load()
}

// withExitCredOverride wraps a ConnResolver so the tunnel's exit connection
// gets its empty user/password filled from inline credentials — the same
// semantics as the TunnelSSHUser/TunnelSSHPassword handling in app_terminal.go:
// inline values only fill EMPTY fields (never overwrite saved ones) and only on
// the exit hop. Empty inline credentials return the resolver unchanged.
func withExitCredOverride(resolve session.ConnResolver, exitID, user, password string) session.ConnResolver {
	if user == "" && password == "" {
		return resolve
	}
	return func(id string) (session.ConnectionConfig, bool) {
		cfg, ok := resolve(id)
		if !ok || id != exitID {
			return cfg, ok
		}
		if cfg.User == "" && user != "" {
			cfg.User = user
		}
		if cfg.Password == "" && password != "" {
			cfg.Password = password
		}
		return cfg, true
	}
}

// StartTunnel brings the tunnel with the given ID up and returns its state.
// user/password carry inline credentials resolved by the frontend's credential
// dialog for exit connections with nothing saved; they only fill empty fields.
func (a *App) StartTunnel(id, user, password string) (session.TunnelState, error) {
	return a.startTunnel(id, user, password, false)
}

func (a *App) startTunnel(id, user, password string, autoStartOnly bool) (session.TunnelState, error) {
	return a.runTunnelStart(id, func(ctx context.Context) (session.TunnelState, error) {
		if a.tunnelService == nil || a.tunnelStore == nil || a.connectionStore == nil {
			return session.TunnelState{}, fmt.Errorf("tunnel service not initialized")
		}
		data, err := a.tunnelStore.Load()
		if err != nil {
			return session.TunnelState{}, err
		}
		var t *session.Tunnel
		for i := range data.Tunnels {
			if data.Tunnels[i].ID == id {
				t = &data.Tunnels[i]
				break
			}
		}
		if t == nil {
			if autoStartOnly {
				return session.TunnelState{ID: id, Status: session.TunnelStopped}, nil
			}
			return session.TunnelState{}, fmt.Errorf("tunnel %s not found", id)
		}
		if ctx.Err() != nil || (autoStartOnly && !t.AutoStart) {
			return session.TunnelState{ID: id, Status: session.TunnelStopped}, nil
		}
		resolve, err := a.connResolver()
		if err != nil {
			return session.TunnelState{}, err
		}
		resolve = withExitCredOverride(resolve, t.SSHConnID, user, password)
		st := a.tunnelService.StartTunnelContext(ctx, *t, resolve)
		// A failed start is reported through the state (error, or reconnecting when
		// automatic retries are enabled, with Error text);
		// returning a Go error here too would turn the Wails call into a rejected
		// promise and the frontend would lose the state it needs for the toast.
		return st, nil
	})
}

func (a *App) runTunnelStart(id string, start func(context.Context) (session.TunnelState, error)) (session.TunnelState, error) {
	a.tunnelStartsMu.Lock()
	if a.tunnelsClosed {
		a.tunnelStartsMu.Unlock()
		return session.TunnelState{ID: id, Status: session.TunnelStopped}, nil
	}
	if existing := a.tunnelStarts[id]; existing != nil && existing.ctx.Err() == nil {
		a.tunnelStartsMu.Unlock()
		<-existing.done
		return existing.state, existing.err
	}
	ctx, cancel := context.WithCancel(context.Background())
	request := &tunnelStartRequest{ctx: ctx, cancel: cancel, done: make(chan struct{})}
	if a.tunnelStarts == nil {
		a.tunnelStarts = make(map[string]*tunnelStartRequest)
	}
	a.tunnelStarts[id] = request
	a.tunnelStartsMu.Unlock()
	defer func() {
		a.tunnelStartsMu.Lock()
		if a.tunnelStarts[id] == request {
			delete(a.tunnelStarts, id)
		}
		close(request.done)
		a.tunnelStartsMu.Unlock()
	}()
	request.state, request.err = start(ctx)
	if ctx.Err() != nil {
		request.state, request.err = session.TunnelState{ID: id, Status: session.TunnelStopped}, nil
	}
	// The service retains ctx for a running/retrying lifecycle. Cancelling it
	// here would stop a successful start as soon as its RPC returned.
	if request.err != nil || request.state.Status == session.TunnelStopped || request.state.Status == session.TunnelError {
		cancel()
	}
	return request.state, request.err
}

// StopTunnel tears down the tunnel with the given ID.
func (a *App) StopTunnel(id string) error {
	a.tunnelStartsMu.Lock()
	if request := a.tunnelStarts[id]; request != nil {
		request.cancel()
	}
	a.tunnelStartsMu.Unlock()
	if a.tunnelService != nil {
		a.tunnelService.StopTunnel(id)
	}
	return nil
}

// TestTunnel validates an unsaved tunnel configuration: it brings the tunnel
// up under a throwaway ID through the same path as StartTunnel (SSH chain
// dial/auth, then listener bind — for remote mode that also proves the port is
// free on the server) and tears it down immediately. Status=Running means
// everything bound; Error carries the reason. user/password carry inline
// credentials resolved by the frontend's credential dialog (same override
// semantics as StartTunnel).

func (a *App) TestTunnel(t session.Tunnel, user, password string) (session.TunnelState, error) {
	if a.tunnelService == nil || a.connectionStore == nil {
		return session.TunnelState{}, fmt.Errorf("tunnel service not initialized")
	}
	resolve, err := a.connResolver()
	if err != nil {
		return session.TunnelState{}, err
	}
	resolve = withExitCredOverride(resolve, t.SSHConnID, user, password)
	st := a.tunnelService.TestTunnel(t, resolve)
	return st, nil
}

// ListTunnelStates returns the runtime state of every known tunnel.
func (a *App) ListTunnelStates() []session.TunnelState {
	if a.tunnelService == nil {
		return nil
	}
	return a.tunnelService.TunnelStates()
}

// autoStartTunnels starts every tunnel flagged AutoStart. Errors surface via the
// per-tunnel state event, not as a startup failure.
func (a *App) autoStartTunnels() {
	if a.tunnelService == nil || a.tunnelStore == nil || a.connectionStore == nil {
		return
	}
	data, err := a.tunnelStore.Load()
	if err != nil {
		return
	}
	for _, t := range data.Tunnels {
		if t.AutoStart {
			// A previous connection may take time to establish. Re-read this
			// definition so a tunnel deleted or disabled meanwhile stays stopped.
			st, err := a.startTunnel(t.ID, "", "", true)
			if err != nil {
				log.Writef("auto-start tunnel %s (%s): %v", t.Name, t.ID, err)
			} else if st.Error != "" {
				// The failure also reaches the frontend via the tunnel:state
				// event; the log keeps a trace for diagnostics.
				log.Writef("auto-start tunnel %s (%s): %s", t.Name, t.ID, st.Error)
			}
		}
	}
}
