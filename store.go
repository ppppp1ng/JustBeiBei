package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

var reviewIntervals = []int{1, 2, 4, 7, 15, 30} // days

type Settings struct {
	GroupSize  int    `json:"groupSize"`
	ActiveBook string `json:"activeBook"`
}

func normalizeGroupSize(s *Settings) {
	if s.GroupSize != 10 && s.GroupSize != 15 && s.GroupSize != 20 {
		s.GroupSize = 15
	}
}

type ProgressRow struct {
	BookID      string `json:"bookId"`
	Word        string `json:"word"`
	Status      string `json:"status"`
	IntervalIdx int    `json:"intervalIdx"`
	DueAt       int64  `json:"dueAt"`
	Correct     int    `json:"correct"`
	Wrong       int    `json:"wrong"`
	UpdatedAt   int64  `json:"updatedAt"`
}

func openStore() (*sql.DB, error) {
	cfg, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(cfg, "JustBeiBei")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	return openStoreFile(filepath.Join(dir, "progress.db"))
}

func openStoreFile(path string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	if _, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS settings (
			key TEXT PRIMARY KEY,
			value TEXT NOT NULL
		);
		CREATE TABLE IF NOT EXISTS progress (
			book_id TEXT NOT NULL,
			word TEXT NOT NULL,
			status TEXT NOT NULL DEFAULT 'new',
			interval_idx INTEGER NOT NULL DEFAULT -1,
			due_at INTEGER NOT NULL DEFAULT 0,
			correct INTEGER NOT NULL DEFAULT 0,
			wrong INTEGER NOT NULL DEFAULT 0,
			updated_at INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY (book_id, word)
		);
		CREATE TABLE IF NOT EXISTS activity (
			day TEXT NOT NULL,
			kind TEXT NOT NULL,
			book_id TEXT NOT NULL,
			word TEXT NOT NULL,
			PRIMARY KEY (day, kind, book_id, word)
		);
		CREATE TABLE IF NOT EXISTS wordbooks (
			id TEXT PRIMARY KEY,
			title TEXT NOT NULL,
			words_json TEXT NOT NULL,
			created_at INTEGER NOT NULL
		);
	`); err != nil {
		_ = db.Close()
		return nil, err
	}
	return db, nil
}

func (a *App) loadSettings() Settings {
	s := Settings{GroupSize: 15}
	if a.db != nil {
		var raw string
		if err := a.db.QueryRow(`SELECT value FROM settings WHERE key = 'app'`).Scan(&raw); err == nil {
			_ = json.Unmarshal([]byte(raw), &s)
		}
	}
	normalizeGroupSize(&s)
	a.resolveActiveBook(&s)
	return s
}

func (a *App) saveSettings(s Settings) error {
	normalizeGroupSize(&s)
	a.resolveActiveBook(&s)
	if a.db == nil {
		return nil
	}
	raw, err := json.Marshal(s)
	if err != nil {
		return err
	}
	_, err = a.db.Exec(`INSERT INTO settings(key, value) VALUES('app', ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, string(raw))
	return err
}

func (a *App) resolveActiveBook(s *Settings) {
	if s.ActiveBook != "" && a.books[s.ActiveBook] != nil {
		return
	}
	for _, id := range a.bookOrder() {
		s.ActiveBook = id
		return
	}
	if s.ActiveBook == "" {
		s.ActiveBook = "cet4"
	}
}

func (a *App) bookOrder() []string {
	var out []string
	seen := map[string]bool{}
	for _, id := range []string{"cet4", "cet6"} {
		if a.books[id] != nil {
			out = append(out, id)
			seen[id] = true
		}
	}
	for _, id := range a.userIDs {
		if !seen[id] && a.books[id] != nil {
			out = append(out, id)
			seen[id] = true
		}
	}
	for id := range a.books {
		if !seen[id] {
			out = append(out, id)
		}
	}
	return out
}

func (a *App) loadUserBooks() error {
	if a.db == nil {
		return nil
	}
	if a.books == nil {
		a.books = map[string]*Book{}
	}
	rows, err := a.db.Query(`SELECT id, title, words_json FROM wordbooks ORDER BY created_at ASC, id ASC`)
	if err != nil {
		return err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id, title, raw string
		if err := rows.Scan(&id, &title, &raw); err != nil {
			return err
		}
		var words []Word
		if err := json.Unmarshal([]byte(raw), &words); err != nil {
			continue
		}
		if a.books[id] != nil && a.books[id].Builtin {
			continue
		}
		a.books[id] = makeBook(id, title, nil, words, false)
		ids = append(ids, id)
	}
	a.userIDs = ids
	return rows.Err()
}

func (a *App) saveUserBook(b *Book) error {
	if a.db == nil {
		return fmt.Errorf("还不能保存词书")
	}
	raw, err := json.Marshal(b.Words)
	if err != nil {
		return err
	}
	_, err = a.db.Exec(`INSERT INTO wordbooks(id, title, words_json, created_at) VALUES(?,?,?,?)`,
		b.ID, b.Title, string(raw), time.Now().Unix())
	return err
}

func (a *App) getProgress(bookID, word string) ProgressRow {
	row := ProgressRow{BookID: bookID, Word: word, Status: "new", IntervalIdx: -1}
	if a.db == nil {
		return row
	}
	err := a.db.QueryRow(`SELECT status, interval_idx, due_at, correct, wrong, updated_at
		FROM progress WHERE book_id = ? AND word = ?`, bookID, word).Scan(
		&row.Status, &row.IntervalIdx, &row.DueAt, &row.Correct, &row.Wrong, &row.UpdatedAt)
	if err != nil {
		return ProgressRow{BookID: bookID, Word: word, Status: "new", IntervalIdx: -1}
	}
	return row
}

func (a *App) upsertProgress(p ProgressRow) error {
	if a.db == nil {
		return nil
	}
	p.UpdatedAt = time.Now().Unix()
	_, err := a.db.Exec(`INSERT INTO progress(book_id, word, status, interval_idx, due_at, correct, wrong, updated_at)
		VALUES(?,?,?,?,?,?,?,?)
		ON CONFLICT(book_id, word) DO UPDATE SET
			status=excluded.status,
			interval_idx=excluded.interval_idx,
			due_at=excluded.due_at,
			correct=excluded.correct,
			wrong=excluded.wrong,
			updated_at=excluded.updated_at`,
		p.BookID, p.Word, p.Status, p.IntervalIdx, p.DueAt, p.Correct, p.Wrong, p.UpdatedAt)
	return err
}

func (a *App) logActivity(kind, bookID, word string) {
	if a.db == nil {
		return
	}
	day := time.Now().Format("2006-01-02")
	_, _ = a.db.Exec(`INSERT OR IGNORE INTO activity(day, kind, book_id, word) VALUES(?,?,?,?)`,
		day, kind, bookID, word)
}

// activityCounts returns the per-day learn/review totals for an inclusive date range.
func (a *App) activityCounts(from, to, bookID string) map[string]DayActivity {
	out := map[string]DayActivity{}
	if a.db == nil || bookID == "" {
		return out
	}
	rows, err := a.db.Query(`SELECT day, kind, COUNT(*) FROM activity
		WHERE day >= ? AND day <= ? AND book_id = ? GROUP BY day, kind`, from, to, bookID)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var day, kind string
		var n int
		if rows.Scan(&day, &kind, &n) != nil {
			continue
		}
		entry := out[day]
		entry.Day = day
		if kind == "learn" {
			entry.Learn = n
		} else if kind == "review" {
			entry.Review = n
		}
		out[day] = entry
	}
	return out
}

func (a *App) bookCounts(bookID string) (learned, due, newn, total int) {
	book := a.books[bookID]
	if book == nil {
		return
	}
	total = len(book.Words)
	now := time.Now().Unix()
	rows, err := a.db.Query(`SELECT word, status, interval_idx, due_at FROM progress WHERE book_id = ?`, bookID)
	if err != nil {
		return 0, 0, total, total
	}
	defer rows.Close()
	seen := map[string]struct{}{}
	for rows.Next() {
		var word, status string
		var idx int
		var dueAt int64
		if err := rows.Scan(&word, &status, &idx, &dueAt); err != nil {
			continue
		}
		if book.find(word) == nil {
			continue
		}
		seen[word] = struct{}{}
		if idx >= 0 {
			learned++
			if dueAt <= now {
				due++
			}
		}
	}
	newn = total - len(seen)
	// unseen + still marked new
	// recompute new as total - learned (words not yet scheduled)
	newn = total - learned
	return
}

func (a *App) newWords(bookID string, n int) []Word {
	book := a.books[bookID]
	if book == nil || n <= 0 {
		return nil
	}
	rows, err := a.db.Query(`SELECT word FROM progress WHERE book_id = ? AND interval_idx >= 0`, bookID)
	seen := map[string]struct{}{}
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var w string
			if rows.Scan(&w) == nil {
				seen[w] = struct{}{}
			}
		}
	}
	var pool []Word
	for _, w := range book.Words {
		if _, ok := seen[w.Word]; ok {
			continue
		}
		pool = append(pool, w)
	}
	randShuffle(len(pool), func(i, j int) { pool[i], pool[j] = pool[j], pool[i] })
	if n > len(pool) {
		n = len(pool)
	}
	return pool[:n]
}

func (a *App) dueWords(bookID string, n int) []Word {
	book := a.books[bookID]
	if book == nil {
		return nil
	}
	now := time.Now().Unix()
	rows, err := a.db.Query(`SELECT word FROM progress WHERE book_id = ? AND interval_idx >= 0 AND due_at <= ? ORDER BY due_at ASC`, bookID, now)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []Word
	for rows.Next() {
		var w string
		if rows.Scan(&w) != nil {
			continue
		}
		if item := book.find(w); item != nil {
			out = append(out, *item)
			if n > 0 && len(out) >= n {
				break
			}
		}
	}
	return out
}

func scheduleAfter(p ProgressRow, correct bool) ProgressRow {
	now := time.Now().Unix()
	if correct {
		if p.IntervalIdx < 0 {
			p.IntervalIdx = 0
		} else if p.IntervalIdx < len(reviewIntervals)-1 {
			p.IntervalIdx++
		}
		days := reviewIntervals[p.IntervalIdx]
		p.DueAt = now + int64(days)*24*3600
		p.Status = "review"
		if p.IntervalIdx == len(reviewIntervals)-1 {
			p.Status = "mastered"
		}
	} else {
		p.IntervalIdx = 0
		p.DueAt = now + 24*3600
		p.Status = "review"
	}
	return p
}

func (a *App) allProgress() ([]ProgressRow, error) {
	if a.db == nil {
		return nil, nil
	}
	rows, err := a.db.Query(`SELECT book_id, word, status, interval_idx, due_at, correct, wrong, updated_at FROM progress`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ProgressRow
	for rows.Next() {
		var p ProgressRow
		if err := rows.Scan(&p.BookID, &p.Word, &p.Status, &p.IntervalIdx, &p.DueAt, &p.Correct, &p.Wrong, &p.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func exportPayload(settings Settings, rows []ProgressRow) ([]byte, error) {
	payload := map[string]any{
		"app":         "Just背背",
		"exported_at": time.Now().Format(time.RFC3339),
		"settings":    settings,
		"progress":    rows,
	}
	return json.MarshalIndent(payload, "", "  ")
}

func parseExport(raw []byte) (Settings, []ProgressRow, error) {
	var payload struct {
		Settings Settings      `json:"settings"`
		Progress []ProgressRow `json:"progress"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return Settings{}, nil, fmt.Errorf("进度文件格式不正确")
	}
	return payload.Settings, payload.Progress, nil
}
