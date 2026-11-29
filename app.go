package main

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

type App struct {
	ctx        context.Context
	db         *sql.DB
	books      map[string]*Book
	userIDs    []string
	audio      map[string]string
	audioDir   string
	audioMu    sync.Mutex
	httpClient *http.Client
}

type BookInfo struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Total   int    `json:"total"`
	Learned int    `json:"learned"`
	Due     int    `json:"due"`
	New     int    `json:"new"`
	Builtin bool   `json:"builtin"`
}

type WordPage struct {
	Items []Word `json:"items"`
	Total int    `json:"total"`
}

type Question struct {
	Kind         string   `json:"kind"` // en2zh, zh2en, spell
	Word         string   `json:"word"`
	IPA          string   `json:"ipa"`
	Definition   string   `json:"definition"`
	Options      []string `json:"options"`
	Answer       string   `json:"answer"`
	TimeLimitSec int      `json:"timeLimitSec"`
	Aliases      []string `json:"aliases"`
	CET6         bool     `json:"cet6"`
}

type Session struct {
	Mode      string     `json:"mode"`
	BookID    string     `json:"bookId"`
	BookTitle string     `json:"bookTitle"`
	Words     []Word     `json:"words"`
	Questions []Question `json:"questions"`
}

type DayActivity struct {
	Day    string `json:"day"`
	Learn  int    `json:"learn"`
	Review int    `json:"review"`
}

type MonthActivity struct {
	Year  int           `json:"year"`
	Month int           `json:"month"`
	Days  []DayActivity `json:"days"`
}

type Attribution struct {
	Forms       string `json:"forms"`
	Definitions string `json:"definitions"`
	License     string `json:"license"`
	Note        string `json:"note"`
	Audio       string `json:"audio"`
}

func NewApp() *App {
	return &App{}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	books, err := loadBooks()
	if err != nil {
		runtime.LogError(ctx, "load books: "+err.Error())
		a.books = map[string]*Book{}
		return
	}
	a.books = books
	db, err := openStore()
	if err != nil {
		runtime.LogError(ctx, "open store: "+err.Error())
		return
	}
	a.db = db
	if err := a.loadUserBooks(); err != nil {
		runtime.LogError(ctx, "load user books: "+err.Error())
	}
	if idx, err := loadAudioIndex(); err != nil {
		runtime.LogError(ctx, "load audio index: "+err.Error())
		a.audio = map[string]string{}
	} else {
		a.audio = idx
	}
	if cfg, err := os.UserConfigDir(); err == nil {
		a.audioDir = filepath.Join(cfg, "JustBeiBei", "audio")
		_ = os.MkdirAll(a.audioDir, 0o755)
	}
	a.httpClient = &http.Client{Timeout: 5 * time.Second}
}

func (a *App) shutdown(ctx context.Context) {
	if a.db != nil {
		_ = a.db.Close()
	}
}

func (a *App) GetBooks() []BookInfo {
	var out []BookInfo
	for _, id := range a.bookOrder() {
		b := a.books[id]
		if b == nil {
			continue
		}
		learned, due, newn, total := 0, 0, len(b.Words), len(b.Words)
		if a.db != nil {
			learned, due, newn, total = a.bookCounts(id)
		}
		out = append(out, BookInfo{ID: id, Title: b.Title, Total: total, Learned: learned, Due: due, New: newn, Builtin: b.Builtin})
	}
	return out
}

func (a *App) resolvedBookID(bookId string) string {
	if bookId != "" && a.books[bookId] != nil {
		return bookId
	}
	return a.loadSettings().ActiveBook
}

// GetWeeklyActivity covers the last seven local days, including today, for one book.
func (a *App) GetWeeklyActivity(bookId string) []DayActivity {
	bookId = a.resolvedBookID(bookId)
	start := time.Now().AddDate(0, 0, -6)
	out := make([]DayActivity, 7)
	for i := range out {
		out[i] = DayActivity{Day: start.AddDate(0, 0, i).Format("2006-01-02")}
	}
	counts := a.activityCounts(out[0].Day, out[len(out)-1].Day, bookId)
	for i := range out {
		if c, ok := counts[out[i].Day]; ok {
			out[i].Learn, out[i].Review = c.Learn, c.Review
		}
	}
	return out
}

func (a *App) GetMonthlyActivity(bookId string) MonthActivity {
	bookId = a.resolvedBookID(bookId)
	now := time.Now()
	year, month := now.Year(), now.Month()
	last := time.Date(year, month+1, 0, 0, 0, 0, 0, now.Location()).Day()
	out := MonthActivity{Year: year, Month: int(month), Days: make([]DayActivity, 0, last)}
	for d := 1; d <= last; d++ {
		out.Days = append(out.Days, DayActivity{Day: fmt.Sprintf("%04d-%02d-%02d", year, int(month), d)})
	}
	counts := a.activityCounts(out.Days[0].Day, out.Days[len(out.Days)-1].Day, bookId)
	for i := range out.Days {
		if c, ok := counts[out.Days[i].Day]; ok {
			out.Days[i].Learn, out.Days[i].Review = c.Learn, c.Review
		}
	}
	return out
}

func (a *App) ImportWordBook() (string, error) {
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "添加词书",
		Filters: []runtime.FileFilter{
			{DisplayName: "词书文件", Pattern: "*.json;*.csv;*.txt"},
			{DisplayName: "JSON", Pattern: "*.json"},
			{DisplayName: "CSV / TXT", Pattern: "*.csv;*.txt"},
		},
	})
	if err != nil {
		return "", err
	}
	if path == "" {
		return "已取消", nil
	}
	book, err := parseWordBookFile(path)
	if err != nil {
		return "", err
	}
	if a.books == nil {
		a.books = map[string]*Book{}
	}
	book.ID = newUserBookID(book.Title, a.books)
	book.Builtin = false
	if err := a.saveUserBook(book); err != nil {
		return "", err
	}
	a.books[book.ID] = book
	a.userIDs = append(a.userIDs, book.ID)
	cur := a.loadSettings()
	cur.ActiveBook = book.ID
	_ = a.saveSettings(cur)
	return fmt.Sprintf("已导入《%s》，共 %d 个词", book.Title, len(book.Words)), nil
}

func (a *App) DownloadImportTemplate() (string, error) {
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "下载导入模板",
		DefaultFilename: "词书导入模板.json",
		Filters: []runtime.FileFilter{
			{DisplayName: "JSON 模板", Pattern: "*.json"},
			{DisplayName: "CSV 模板", Pattern: "*.csv"},
		},
	})
	if err != nil {
		return "", err
	}
	if path == "" {
		return "已取消", nil
	}
	return writeImportTemplate(path)
}

func (a *App) GetSettings() Settings {
	return a.loadSettings()
}

func (a *App) SaveSettings(s Settings) Settings {
	_ = a.saveSettings(s)
	return a.loadSettings()
}

func (a *App) ListWords(bookId, query string, offset, limit int) WordPage {
	b := a.books[bookId]
	if b == nil {
		return WordPage{}
	}
	if limit <= 0 || limit > 100 {
		limit = 40
	}
	if offset < 0 {
		offset = 0
	}
	items, total := b.search(query, offset, limit)
	return WordPage{Items: items, Total: total}
}

func (a *App) StartLearn(bookId string) (*Session, error) {
	b := a.books[bookId]
	if b == nil {
		return nil, fmt.Errorf("找不到词书")
	}
	n := a.loadSettings().GroupSize
	words := a.newWords(bookId, n)
	if len(words) == 0 {
		return nil, fmt.Errorf("没有新词了，可以去复习或换一本词书")
	}
	return &Session{
		Mode:      "learn",
		BookID:    bookId,
		BookTitle: b.Title,
		Words:     words,
		Questions: buildQuestions(b, words),
	}, nil
}

func (a *App) StartReview(bookId string) (*Session, error) {
	b := a.books[bookId]
	if b == nil {
		return nil, fmt.Errorf("找不到词书")
	}
	n := a.loadSettings().GroupSize * 2
	if n < 20 {
		n = 20
	}
	words := a.dueWords(bookId, n)
	if len(words) == 0 {
		return nil, fmt.Errorf("暂时没有到期的复习")
	}
	return &Session{
		Mode:      "review",
		BookID:    bookId,
		BookTitle: b.Title,
		Words:     words,
		Questions: buildQuestions(b, words),
	}, nil
}

func buildQuestions(book *Book, words []Word) []Question {
	var qs []Question
	kindToggle := true
	for _, w := range words {
		if strings.TrimSpace(w.Definition) != "" {
			kind := "en2zh"
			promptAns := w.Definition
			if !kindToggle {
				kind = "zh2en"
				promptAns = w.Word
			}
			kindToggle = !kindToggle
			opts := pickDistractors(book, promptAns, 3, kind == "en2zh")
			opts = append(opts, promptAns)
			randShuffle(len(opts), func(i, j int) { opts[i], opts[j] = opts[j], opts[i] })
			qs = append(qs, Question{
				Kind:       kind,
				Word:       w.Word,
				IPA:        w.IPA,
				Definition: w.Definition,
				Options:    opts,
				Answer:     promptAns,
				Aliases:    w.Aliases,
				CET6:       w.CET6,
			})
		}
		qs = append(qs, Question{
			Kind:         "spell",
			Word:         w.Word,
			IPA:          w.IPA,
			Definition:   w.Definition,
			Answer:       w.Word,
			TimeLimitSec: 30,
			Aliases:      w.Aliases,
			CET6:         w.CET6,
		})
	}
	return qs
}

func (a *App) CheckSpelling(bookId, word, input string) bool {
	b := a.books[bookId]
	if b == nil {
		return false
	}
	return spellAccepts(b.find(word), input)
}

func (a *App) SubmitResult(bookId, word, kind string, correct bool) error {
	if a.books[bookId] == nil {
		return fmt.Errorf("找不到词书")
	}
	p := a.getProgress(bookId, word)
	wasNew := p.IntervalIdx < 0
	if correct {
		p.Correct++
	} else {
		p.Wrong++
	}
	// Only spelling (the required item) updates the review schedule.
	if kind == "spell" {
		p = scheduleAfter(p, correct)
	}
	if err := a.upsertProgress(p); err != nil {
		return err
	}
	if kind == "spell" {
		// A first schedule is learning; an already-scheduled word is a review. MCQ is not logged.
		if wasNew {
			a.logActivity("learn", bookId, word)
		} else {
			a.logActivity("review", bookId, word)
		}
	}
	return nil
}

func (a *App) GetAttribution() Attribution {
	// Prefer meta from an embedded book when present
	attr := Attribution{
		Forms:       "词形来自《全国大学英语四、六级考试大纲（2016年修订版）》词表。",
		Definitions: "释义和音标主要来自中文维基词典、英语维基词典的中文译义（经 Kaikki.org 提取）；个别缺释义的词用 CC-CEDICT 补。",
		License:     "维基词典与 CC-CEDICT 的内容按 CC BY-SA 4.0 许可使用。",
		Audio:       "英语单词优先播放维基词典 / 维基共享资源上的真人录音（通常为 CC BY-SA 4.0），首次播放后缓存在本机；没有录音或离线下载失败时，回退到系统语音合成。中文释义使用系统语音。",
		Note:        "本应用为个人学习使用。复习间隔为 1、2、4、7、15、30 天，并不声称与任何商业背单词软件的算法相同。目前没有找到来源和授权都足够清楚的雅思、托福公开词表，因此尚未内置这两本词书。",
	}
	if b := a.books["cet6"]; b != nil {
		if v, ok := b.Meta["word_forms_source"].(string); ok && v != "" {
			attr.Forms = "词形来自" + v + "。"
		}
		if v, ok := b.Meta["definition_source"].(string); ok && v != "" {
			attr.Definitions = "释义来源：" + v + "。"
		}
		if v, ok := b.Meta["license"].(string); ok && v != "" {
			attr.License = v + "。"
		}
	}
	return attr
}

func (a *App) ExportProgress() (string, error) {
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "导出学习进度",
		DefaultFilename: "justbeibei-progress.json",
		Filters:         []runtime.FileFilter{{DisplayName: "JSON", Pattern: "*.json"}},
	})
	if err != nil {
		return "", err
	}
	if path == "" {
		return "已取消", nil
	}
	rows, err := a.allProgress()
	if err != nil {
		return "", err
	}
	raw, err := exportPayload(a.loadSettings(), rows)
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		return "", err
	}
	return "已导出到 " + path, nil
}

func (a *App) ImportProgress() (string, error) {
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title:   "导入学习进度",
		Filters: []runtime.FileFilter{{DisplayName: "JSON", Pattern: "*.json"}},
	})
	if err != nil {
		return "", err
	}
	if path == "" {
		return "已取消", nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	settings, rows, err := parseExport(raw)
	if err != nil {
		return "", err
	}
	_ = a.saveSettings(settings)
	imported := 0
	for _, p := range rows {
		if a.books[p.BookID] == nil {
			continue
		}
		old := a.getProgress(p.BookID, p.Word)
		if old.UpdatedAt > p.UpdatedAt && old.IntervalIdx >= 0 {
			continue
		}
		if err := a.upsertProgress(p); err != nil {
			return "", err
		}
		imported++
	}
	return fmt.Sprintf("已导入 %d 条进度", imported), nil
}
