package main

import (
	"bytes"
	"crypto/sha1"
	_ "embed"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

//go:embed "docs/import-templates/词书导入模板.json"
var importTemplateJSON []byte

//go:embed "docs/import-templates/词书导入模板.csv"
var importTemplateCSV []byte

const maxImportWords = 50000

type importedWord struct {
	Word       string   `json:"word"`
	Phonetic   string   `json:"phonetic"`
	IPA        string   `json:"ipa"`
	Definition string   `json:"definition"`
	Aliases    []string `json:"aliases"`
}

type importedBookFile struct {
	Name  string         `json:"name"`
	Title string         `json:"title"`
	Words []importedWord `json:"words"`
}

func parseWordBookFile(path string) (*Book, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("无法读取文件")
	}
	raw = stripBOM(raw)
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, fmt.Errorf("文件是空的")
	}
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".json":
		return parseWordBookJSON(raw)
	case ".csv", ".txt":
		book, err := parseWordBookCSV(raw, bookNameFromPath(path))
		if err != nil && ext == ".txt" && looksLikeJSON(raw) {
			return parseWordBookJSON(raw)
		}
		return book, err
	default:
		if looksLikeJSON(raw) {
			return parseWordBookJSON(raw)
		}
		return parseWordBookCSV(raw, bookNameFromPath(path))
	}
}

func looksLikeJSON(raw []byte) bool {
	s := bytes.TrimSpace(raw)
	return len(s) > 0 && s[0] == '{'
}

func stripBOM(raw []byte) []byte {
	return bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
}

func bookNameFromPath(path string) string {
	base := filepath.Base(path)
	ext := filepath.Ext(base)
	name := strings.TrimSpace(strings.TrimSuffix(base, ext))
	if name == "" {
		return "未命名词书"
	}
	return name
}

func parseWordBookJSON(raw []byte) (*Book, error) {
	var file importedBookFile
	if err := json.Unmarshal(raw, &file); err != nil {
		return nil, fmt.Errorf("无法解析 JSON 词书，需要包含 name 和 words 字段")
	}
	title := strings.TrimSpace(file.Name)
	if title == "" {
		title = strings.TrimSpace(file.Title)
	}
	if title == "" {
		return nil, fmt.Errorf("词书缺少名称（name）")
	}
	words := make([]Word, 0, len(file.Words))
	for _, w := range file.Words {
		item, ok := normalizeImportedWord(w.Word, firstNonEmpty(w.IPA, w.Phonetic), w.Definition, w.Aliases)
		if !ok {
			continue
		}
		words = append(words, item)
	}
	return finishImportedBook(title, words)
}

func parseWordBookCSV(raw []byte, fallbackName string) (*Book, error) {
	delimiter := ','
	if tab := bytes.Count(raw, []byte{'\t'}); tab > 0 && tab >= bytes.Count(raw, []byte{','}) {
		delimiter = '\t'
	}
	r := csv.NewReader(bytes.NewReader(raw))
	r.Comma = delimiter
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	r.TrimLeadingSpace = true
	rows, err := r.ReadAll()
	if err != nil || len(rows) == 0 {
		return nil, fmt.Errorf("无法解析 CSV/TXT 词书，需要表头 word,phonetic,definition（phonetic 可省略）")
	}
	header := rows[0]
	col := func(name string) int {
		for i, h := range header {
			key := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(h, "\ufeff")))
			if key == name {
				return i
			}
		}
		return -1
	}
	wi := col("word")
	if wi < 0 {
		return nil, fmt.Errorf("CSV/TXT 需要表头：word,phonetic,definition（phonetic 可省略）")
	}
	pi := col("phonetic")
	if pi < 0 {
		pi = col("ipa")
	}
	di := col("definition")
	if di < 0 {
		di = col("meaning")
	}
	var words []Word
	for _, row := range rows[1:] {
		if wi >= len(row) {
			continue
		}
		ipa := ""
		if pi >= 0 && pi < len(row) {
			ipa = row[pi]
		}
		def := ""
		if di >= 0 && di < len(row) {
			def = row[di]
		}
		item, ok := normalizeImportedWord(row[wi], ipa, def, nil)
		if !ok {
			continue
		}
		words = append(words, item)
	}
	return finishImportedBook(fallbackName, words)
}

func normalizeImportedWord(word, ipa, def string, aliases []string) (Word, bool) {
	word = strings.TrimSpace(word)
	if word == "" {
		return Word{}, false
	}
	var clean []string
	seen := map[string]bool{}
	for _, a := range aliases {
		a = strings.TrimSpace(a)
		if a == "" || strings.EqualFold(a, word) || seen[strings.ToLower(a)] {
			continue
		}
		seen[strings.ToLower(a)] = true
		clean = append(clean, a)
	}
	return Word{
		Word:       word,
		IPA:        strings.TrimSpace(ipa),
		Definition: strings.TrimSpace(def),
		Aliases:    clean,
	}, true
}

func finishImportedBook(title string, words []Word) (*Book, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return nil, fmt.Errorf("词书缺少名称（name）")
	}
	words = dedupeWords(words)
	if len(words) == 0 {
		return nil, fmt.Errorf("词书里没有有效的单词")
	}
	if len(words) > maxImportWords {
		return nil, fmt.Errorf("词数超过上限（%d）", maxImportWords)
	}
	return makeBook("", title, nil, words, false), nil
}

func dedupeWords(words []Word) []Word {
	seen := map[string]bool{}
	var out []Word
	for _, w := range words {
		key := strings.ToLower(strings.TrimSpace(w.Word))
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, w)
	}
	return out
}

func firstNonEmpty(ss ...string) string {
	for _, s := range ss {
		if strings.TrimSpace(s) != "" {
			return s
		}
	}
	return ""
}

func newUserBookID(title string, existing map[string]*Book) string {
	sum := sha1.Sum([]byte(title + "\n" + time.Now().Format(time.RFC3339Nano)))
	id := "user-" + hex.EncodeToString(sum[:6])
	if existing[id] == nil {
		return id
	}
	for i := 2; ; i++ {
		cand := fmt.Sprintf("%s-%d", id, i)
		if existing[cand] == nil {
			return cand
		}
	}
}

func coverInitial(title string) string {
	title = strings.TrimSpace(title)
	if title == "" {
		return "词"
	}
	r, _ := utf8.DecodeRuneInString(title)
	if r == utf8.RuneError || unicode.IsSpace(r) {
		return "词"
	}
	return string(r)
}

func importTemplateForPath(path string) (data []byte, kind string) {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".csv", ".txt":
		return importTemplateCSV, "csv"
	default:
		return importTemplateJSON, "json"
	}
}

func writeImportTemplate(path string) (string, error) {
	if path == "" {
		return "", fmt.Errorf("未选择保存位置")
	}
	if filepath.Ext(path) == "" {
		path = path + ".json"
	}
	data, kind := importTemplateForPath(path)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return "", err
	}
	if kind == "csv" {
		return "已保存 CSV 模板（导入时用文件名作为词书名）到 " + path, nil
	}
	return "已保存 JSON 模板到 " + path, nil
}
