package main

import (
	"math/rand/v2"

	"embed"
	"encoding/json"
	"strings"
	"unicode"
)

//go:embed data/cet4.json data/cet6.json
var wordDataFS embed.FS

type Word struct {
	Word         string   `json:"word"`
	CET6         bool     `json:"cet6"`
	IsDerivative bool     `json:"is_derivative"`
	Parent       string   `json:"parent"`
	FromCET4     bool     `json:"from_cet4"`
	FromCET6     bool     `json:"from_cet6"`
	IPA          string   `json:"ipa"`
	Definition   string   `json:"definition"`
	Aliases      []string `json:"aliases"`
}

type BookFile struct {
	Meta   map[string]any `json:"meta"`
	BookID string         `json:"book_id"`
	Title  string         `json:"title"`
	Words  []Word         `json:"words"`
}

type Book struct {
	ID      string
	Title   string
	Meta    map[string]any
	Words   []Word
	Builtin bool
	byKey   map[string]*Word
}

func makeBook(id, title string, meta map[string]any, words []Word, builtin bool) *Book {
	b := &Book{ID: id, Title: title, Meta: meta, Words: words, Builtin: builtin, byKey: map[string]*Word{}}
	for i := range b.Words {
		w := &b.Words[i]
		key := strings.ToLower(strings.TrimSpace(w.Word))
		if key == "" {
			continue
		}
		if _, ok := b.byKey[key]; !ok {
			b.byKey[key] = w
		}
	}
	return b
}

func loadBooks() (map[string]*Book, error) {
	out := map[string]*Book{}
	for _, name := range []string{"data/cet4.json", "data/cet6.json"} {
		raw, err := wordDataFS.ReadFile(name)
		if err != nil {
			return nil, err
		}
		var file BookFile
		if err := json.Unmarshal(raw, &file); err != nil {
			return nil, err
		}
		out[file.BookID] = makeBook(file.BookID, file.Title, file.Meta, file.Words, true)
	}
	return out, nil
}

func (b *Book) find(word string) *Word {
	if w, ok := b.byKey[strings.ToLower(word)]; ok {
		return w
	}
	return nil
}

func (b *Book) search(query string, offset, limit int) (items []Word, total int) {
	q := strings.ToLower(strings.TrimSpace(query))
	filtered := b.Words
	if q != "" {
		filtered = nil
		for _, w := range b.Words {
			if strings.Contains(strings.ToLower(w.Word), q) || strings.Contains(w.Definition, q) {
				filtered = append(filtered, w)
			}
		}
	}
	total = len(filtered)
	if offset > total {
		offset = total
	}
	end := offset + limit
	if limit <= 0 || end > total {
		end = total
	}
	return filtered[offset:end], total
}

func spellAccepts(w *Word, input string) bool {
	if w == nil {
		return false
	}
	got := normalizeSpell(input)
	if got == "" {
		return false
	}
	cands := append([]string{w.Word}, w.Aliases...)
	for _, c := range cands {
		if normalizeSpell(c) == got {
			return true
		}
		// slash forms: accept either side
		if strings.Contains(c, "/") {
			for _, part := range strings.Split(c, "/") {
				if normalizeSpell(part) == got {
					return true
				}
			}
		}
		// optional letters: labo(u)r
		if strings.Contains(c, "(") {
			if normalizeSpell(stripParens(c, false)) == got || normalizeSpell(stripParens(c, true)) == got {
				return true
			}
		}
	}
	return false
}

func stripParens(s string, keep bool) string {
	var b strings.Builder
	in := false
	for _, r := range s {
		switch r {
		case '(':
			in = true
		case ')':
			in = false
		default:
			if keep || !in {
				b.WriteRune(r)
			}
		}
	}
	return b.String()
}

func normalizeSpell(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.ReplaceAll(s, "’", "'")
	s = strings.ReplaceAll(s, "‘", "'")
	s = strings.ReplaceAll(s, ".", "")
	var b strings.Builder
	for _, r := range s {
		if unicode.IsLetter(r) || r == '\'' || r == '-' || r == ' ' {
			b.WriteRune(r)
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

func pickDistractors(book *Book, answer string, n int, zh bool) []string {
	var pool []string
	seen := map[string]bool{answer: true}
	for _, w := range book.Words {
		opt := w.Word
		if zh {
			opt = w.Definition
		}
		if opt == "" || seen[opt] {
			continue
		}
		if !zh && w.Word == answer {
			continue
		}
		if zh && (w.Definition == "" || w.Definition == answer) {
			continue
		}
		pool = append(pool, opt)
		seen[opt] = true
	}
	if len(pool) == 0 {
		return nil
	}
	shuffleStrings(pool)
	if n > len(pool) {
		n = len(pool)
	}
	return pool[:n]
}

func shuffleStrings(s []string) {
	// Fisher-Yates using crypto-ish time seed in caller via rand
	randShuffle(len(s), func(i, j int) { s[i], s[j] = s[j], s[i] })
}

func randShuffle(n int, swap func(i, j int)) {
	for i := n - 1; i > 0; i-- {
		j := rand.IntN(i + 1)
		swap(i, j)
	}
}
