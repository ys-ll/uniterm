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
	"fmt"
	"hash"
	"hash/crc32"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/robfig/cron/v3"
	"github.com/ys-ll/uniterm/backend/localsrv"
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
