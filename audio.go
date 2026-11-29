package main

import (
	"compress/gzip"
	"crypto/md5"
	"crypto/sha1"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
)

//go:embed data/wiktionary-audio.json.gz
var audioIndexFS embed.FS

type WordAudio struct {
	Available bool   `json:"available"`
	URL       string `json:"url"`
	File      string `json:"file"`
	Accent    string `json:"accent"`
	License   string `json:"license"`
}

func loadAudioIndex() (map[string]string, error) {
	f, err := audioIndexFS.Open("data/wiktionary-audio.json.gz")
	if err != nil {
		return nil, err
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	var idx map[string]string
	if err := json.NewDecoder(zr).Decode(&idx); err != nil {
		return nil, err
	}
	return idx, nil
}

func audioKeys(word string) []string {
	w := strings.ToLower(strings.TrimSpace(word))
	w = strings.ReplaceAll(w, "’", "'")
	w = strings.ReplaceAll(w, "‘", "'")
	var keys []string
	seen := map[string]bool{}
	add := func(s string) {
		s = strings.ToLower(strings.TrimSpace(s))
		s = strings.ReplaceAll(s, "’", "'")
		if s == "" || seen[s] {
			return
		}
		seen[s] = true
		keys = append(keys, s)
	}
	add(w)
	if strings.Contains(w, "/") {
		for _, p := range strings.Split(w, "/") {
			add(p)
		}
	}
	if strings.Contains(w, "(") {
		var without, expanded strings.Builder
		in := false
		for _, r := range w {
			switch r {
			case '(':
				in = true
			case ')':
				in = false
			default:
				if !in {
					without.WriteRune(r)
				}
				expanded.WriteRune(r)
			}
		}
		add(without.String())
		add(expanded.String())
	}
	return keys
}

func audioAccent(file string) string {
	low := strings.ToLower(file)
	switch {
	case strings.Contains(low, "en-us") || strings.Contains(low, "en_us"):
		return "us"
	case strings.Contains(low, "en-uk") || strings.Contains(low, "en-gb") || strings.Contains(low, "en_uk") || strings.Contains(low, "en_gb"):
		return "uk"
	default:
		return "en"
	}
}

func commonsFilename(name string) string {
	name = strings.ReplaceAll(name, " ", "_")
	return name
}

func commonsURLs(file string) []string {
	name := commonsFilename(file)
	sum := md5.Sum([]byte(name))
	h := hex.EncodeToString(sum[:])
	escaped := url.PathEscape(name)
	// PathEscape will encode some chars; Commons uses raw underscores and quoted specials.
	// For the hash path, the filename in the URL should use the exact Commons name with
	// spaces as underscores; parentheses usually stay unescaped in Commons URLs.
	escaped = strings.ReplaceAll(url.PathEscape(name), "+", "%20")
	// Keep common safe punctuation unescaped to match Commons.
	for _, pair := range [][2]string{
		{"%28", "("}, {"%29", ")"}, {"%27", "'"}, {"%2D", "-"}, {"%2E", "."}, {"%5F", "_"},
	} {
		escaped = strings.ReplaceAll(escaped, pair[0], pair[1])
	}
	base := fmt.Sprintf("https://upload.wikimedia.org/wikipedia/commons/%s/%s/%s", h[:1], h[:2], escaped)
	transcoded := fmt.Sprintf("https://upload.wikimedia.org/wikipedia/commons/transcoded/%s/%s/%s/%s.mp3", h[:1], h[:2], escaped, escaped)
	return []string{transcoded, base}
}

func cacheKey(file string) string {
	name := commonsFilename(file)
	sum := sha1.Sum([]byte(name))
	ext := strings.ToLower(filepath.Ext(name))
	if ext == "" {
		ext = ".bin"
	}
	// Downloads prefer the Commons MP3 transcode.
	if ext == ".ogg" || ext == ".oga" || ext == ".wav" || ext == ".flac" {
		ext = ".mp3"
	}
	return hex.EncodeToString(sum[:8]) + ext
}

func (a *App) lookupAudioFile(word string) string {
	if a.audio == nil {
		return ""
	}
	for _, k := range audioKeys(word) {
		if f, ok := a.audio[k]; ok {
			return f
		}
	}
	return ""
}

func (a *App) LookupWordAudio(word string) WordAudio {
	file := a.lookupAudioFile(word)
	if file == "" {
		return WordAudio{}
	}
	return WordAudio{
		Available: true,
		File:      file,
		Accent:    audioAccent(file),
		License:   "Wiktionary / Wikimedia Commons, typically CC BY-SA 4.0",
	}
}

func (a *App) PrepareWordAudio(word string) WordAudio {
	hit := a.LookupWordAudio(word)
	if !hit.Available {
		return hit
	}
	name := cacheKey(hit.File)
	if a.audioDir == "" {
		return WordAudio{}
	}
	dest := filepath.Join(a.audioDir, name)
	if st, err := os.Stat(dest); err == nil && st.Size() > 0 {
		hit.URL = "/user-audio/" + name
		return hit
	}
	if err := a.downloadAudio(hit.File, dest); err != nil {
		return WordAudio{}
	}
	hit.URL = "/user-audio/" + name
	return hit
}

func (a *App) downloadAudio(file, dest string) error {
	a.audioMu.Lock()
	defer a.audioMu.Unlock()
	if st, err := os.Stat(dest); err == nil && st.Size() > 0 {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	client := a.httpClient
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Second}
	}
	var last error
	for _, rawURL := range commonsURLs(file) {
		req, err := http.NewRequest(http.MethodGet, rawURL, nil)
		if err != nil {
			last = err
			continue
		}
		req.Header.Set("User-Agent", "JustBeiBei/0.1 (personal vocabulary study app; caches Wiktionary pronunciations locally; CC BY-SA attribution in-app)")
		req.Header.Set("Accept", "audio/mpeg, audio/ogg, audio/wav, audio/*, */*")
		resp, err := client.Do(req)
		if err != nil {
			last = err
			continue
		}
		data, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
		resp.Body.Close()
		if err != nil {
			last = err
			continue
		}
		if resp.StatusCode != http.StatusOK || len(data) < 64 {
			last = fmt.Errorf("audio http %d", resp.StatusCode)
			continue
		}
		tmp := dest + ".part"
		if err := os.WriteFile(tmp, data, 0o644); err != nil {
			last = err
			continue
		}
		if err := os.Rename(tmp, dest); err != nil {
			last = err
			continue
		}
		return nil
	}
	if last == nil {
		last = fmt.Errorf("无法下载发音")
	}
	return last
}

func (a *App) audioHTTP() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !strings.HasPrefix(r.URL.Path, "/user-audio/") {
			http.NotFound(w, r)
			return
		}
		name := filepath.Base(r.URL.Path)
		if name == "" || name != filepath.Clean(name) || strings.ContainsAny(name, `/\`) {
			http.NotFound(w, r)
			return
		}
		for _, ch := range name {
			if ch > unicode.MaxASCII || !(unicode.IsLetter(ch) || unicode.IsDigit(ch) || ch == '.' || ch == '-' || ch == '_') {
				http.NotFound(w, r)
				return
			}
		}
		if a.audioDir == "" {
			http.NotFound(w, r)
			return
		}
		fp := filepath.Join(a.audioDir, name)
		if !strings.HasPrefix(fp, a.audioDir) {
			http.NotFound(w, r)
			return
		}
		if st, err := os.Stat(fp); err != nil || st.IsDir() {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		http.ServeFile(w, r, fp)
	})
}
