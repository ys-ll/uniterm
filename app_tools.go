package main

import (
	"bytes"
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/robfig/cron/v3"
	"github.com/ys-ll/uniterm/backend/localsrv"
	"golang.org/x/net/publicsuffix"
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

// TranslateResult is the outcome of a Bing translator call.
type TranslateResult struct {
	Translation string `json:"translation"`
	Detected    string `json:"detected"` // source language reported by the service
}

// Bing web-translator endpoints. The translator page provides the session
// (cookies), an IG id and abuse-prevention token/key; translation POSTs go
// to the same host at /ttranslatev3. All are overridable in tests.
var (
	bingTranslatorURL = "https://www.bing.com/translator"
	bingHTTPClient    = &http.Client{Timeout: 30 * time.Second, Jar: newCookieJar()}
)

// bingSession holds one cached translator-page session.
type bingSession struct {
	mu       sync.Mutex
	jar      http.CookieJar
	host     string // e.g. https://www.bing.com or https://cn.bing.com
	ig       string
	token    string
	key      string
	obtained time.Time
}

var bingSess = &bingSession{}

// bingSessionTTL is conservatively below the page's 1-hour token expiry.
const bingSessionTTL = 55 * time.Minute

// bingUserAgent is required on every Bing translator request; the default
// Go UA triggers their bot detection (401 + ShowCaptcha).
const bingUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0.0.0 Safari/537.36 Edg/126.0.0.0"

// TranslateText translates text between Chinese and English using Bing's
// free web-translator endpoint. direction is one of "auto", "zh2en",
// "en2zh"; with "auto" the source language is detected locally (CJK share)
// and the other language becomes the target.
func (a *App) TranslateText(text string, direction string) (*TranslateResult, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return &TranslateResult{}, nil
	}
	var from, to string
	switch direction {
	case "zh2en":
		from, to = "zh-Hans", "en"
	case "en2zh":
		from, to = "en", "zh-Hans"
	case "auto", "":
		if detectCJKRatio(text) >= 0.15 {
			from, to = "zh-Hans", "en"
		} else {
			from, to = "en", "zh-Hans"
		}
	default:
		return nil, fmt.Errorf("unsupported direction: %q", direction)
	}
	body, err := bingTranslateOnce(text, from, to, false)
	if err != nil {
		// The session token may have expired server-side; refresh once.
		body, err = bingTranslateOnce(text, from, to, true)
		if err != nil {
			return nil, err
		}
	}
	return parseTranslateResponse(body)
}

// bingTranslateOnce performs one translate call, optionally refreshing the
// session from a fresh translator page first.
func bingTranslateOnce(text, from, to string, refresh bool) ([]byte, error) {
	if err := bingSess.ensure(refresh); err != nil {
		return nil, err
	}
	form := url.Values{
		"fromLang": {from},
		"to":       {to},
		"text":     {text},
		"token":    {bingSess.token},
		"key":      {bingSess.key},
	}
	reqURL := fmt.Sprintf("%s/ttranslatev3?isVertical=1&&IG=%s&IID=translator.5023&SFX=2", bingSess.host, bingSess.ig)
	req, err := http.NewRequest(http.MethodPost, reqURL, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Referer", bingSess.host+"/translator")
	req.Header.Set("User-Agent", bingUserAgent)
	resp, err := bingHTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("bing translate request failed: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, fmt.Errorf("bing translate read failed: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("bing translate failed: HTTP %d: %s", resp.StatusCode, truncateForError(body))
	}
	// HTTP 200 can still carry {"statusCode":400,...} when the token is stale.
	if bytes.Contains(bytes.TrimSpace(body), []byte(`"statusCode":400`)) {
		return nil, fmt.Errorf("bing translate session expired")
	}
	return body, nil
}

// ensure loads (or reloads) the translator-page session: cookies, IG, and
// abuse-prevention token/key are all extracted from the same page fetch.
func (s *bingSession) ensure(refresh bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !refresh && s.token != "" && time.Since(s.obtained) < bingSessionTTL {
		return nil
	}
	jar := newCookieJar()
	req, err := http.NewRequest(http.MethodGet, bingTranslatorURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", bingUserAgent)
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9,en;q=0.8")
	client := &http.Client{Timeout: 30 * time.Second, Jar: jar}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("bing translator page fetch failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("bing translator page failed: HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return fmt.Errorf("bing translator page read failed: %w", err)
	}
	host := "https://www.bing.com"
	if u := resp.Request.URL; u != nil && u.Host != "" {
		host = u.Scheme + "://" + u.Host
	}
	ig := extractFirst(string(body), `IG:"([A-Za-z0-9]{10,})"`)
	key := extractFirst(string(body), `params_AbusePreventionHelper = \[(\d{10,}),`)
	token := extractFirst(string(body), `params_AbusePreventionHelper = \[\d{10,},"([^"]+)"`)
	if ig == "" || key == "" || token == "" {
		return fmt.Errorf("bing translator page missing session parameters")
	}
	s.jar = jar
	s.host = host
	s.ig = ig
	s.key = key
	s.token = token
	s.obtained = time.Now()
	// Share the session cookies with the translation client.
	bingHTTPClient.Jar = jar
	return nil
}

// extractFirst returns the first capture group of the given regex in s.
func extractFirst(s, pattern string) string {
	re := regexp.MustCompile(pattern)
	if m := re.FindStringSubmatch(s); len(m) > 1 {
		return m[1]
	}
	return ""
}

// newCookieJar creates a cookie jar with a permissive public-suffix policy.
func newCookieJar() http.CookieJar {
	opts := cookiejar.Options{PublicSuffixList: publicsuffix.List}
	jar, _ := cookiejar.New(&opts)
	return jar
}

// detectCJKRatio reports the share of CJK ideographs in the input; used to
// pick the target language when direction is "auto".
func detectCJKRatio(s string) float64 {
	runes := []rune(s)
	if len(runes) == 0 {
		return 0
	}
	count := 0
	for _, r := range runes {
		if unicode.Is(unicode.Han, r) {
			count++
		}
	}
	return float64(count) / float64(len(runes))
}

// parseTranslateResponse decodes the translator JSON array response:
// [{"detectedLanguage":{"language":"..."},"translations":[{"text":"...","to":"..."}]}]
func parseTranslateResponse(body []byte) (*TranslateResult, error) {
	var items []struct {
		DetectedLanguage *struct {
			Language string `json:"language"`
		} `json:"detectedLanguage"`
		Translations []struct {
			Text string `json:"text"`
			To   string `json:"to"`
		} `json:"translations"`
	}
	if err := json.Unmarshal(body, &items); err != nil {
		return nil, fmt.Errorf("bing translate response parse failed: %w", err)
	}
	if len(items) == 0 || len(items[0].Translations) == 0 {
		return nil, fmt.Errorf("bing translate returned no translation")
	}
	res := &TranslateResult{Translation: items[0].Translations[0].Text}
	if items[0].DetectedLanguage != nil {
		res.Detected = items[0].DetectedLanguage.Language
	}
	return res, nil
}

// truncateForError renders a response body snippet for error messages.
func truncateForError(body []byte) string {
	s := strings.TrimSpace(string(body))
	if len(s) > 200 {
		s = s[:200] + "..."
	}
	return s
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
