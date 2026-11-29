package main

import (
	"path/filepath"
	"testing"
	"time"
)

func testApp(t *testing.T) *App {
	t.Helper()
	db, err := openStoreFile(filepath.Join(t.TempDir(), "progress.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	apple := Word{Word: "apple", Definition: "苹果"}
	tree := Word{Word: "tree", Definition: "树"}
	book := makeBook("cet4", "英语四级", nil, []Word{apple, tree}, true)
	other := makeBook("cet6", "英语六级", nil, nil, true)
	return &App{db: db, books: map[string]*Book{"cet4": book, "cet6": other}}
}

func TestNormalizeGroupSize(t *testing.T) {
	s := Settings{}
	normalizeGroupSize(&s)
	if s.GroupSize != 15 {
		t.Fatalf("default group: %+v", s)
	}
	s = Settings{GroupSize: 20}
	normalizeGroupSize(&s)
	if s.GroupSize != 20 {
		t.Fatalf("kept: %+v", s)
	}
	s = Settings{GroupSize: 12}
	normalizeGroupSize(&s)
	if s.GroupSize != 15 {
		t.Fatalf("invalid reset: %+v", s)
	}
}

func TestResolveActiveBookAllowsUserBooks(t *testing.T) {
	a := testApp(t)
	custom := makeBook("user-abc", "我的词书", nil, []Word{{Word: "hi"}}, false)
	a.books[custom.ID] = custom
	a.userIDs = []string{custom.ID}

	s := Settings{GroupSize: 10, ActiveBook: "user-abc"}
	a.resolveActiveBook(&s)
	if s.ActiveBook != "user-abc" {
		t.Fatalf("should keep user book, got %s", s.ActiveBook)
	}
	s = Settings{ActiveBook: "missing"}
	a.resolveActiveBook(&s)
	if s.ActiveBook != "cet4" {
		t.Fatalf("missing should fall back, got %s", s.ActiveBook)
	}
}

func TestSettingsRoundTrip(t *testing.T) {
	a := testApp(t)
	got := a.loadSettings()
	if got.GroupSize != 15 || got.ActiveBook != "cet4" {
		t.Fatalf("empty db defaults: %+v", got)
	}
	if err := a.saveSettings(Settings{GroupSize: 10, ActiveBook: "cet6"}); err != nil {
		t.Fatal(err)
	}
	got = a.loadSettings()
	if got.GroupSize != 10 || got.ActiveBook != "cet6" {
		t.Fatalf("round trip: %+v", got)
	}
	custom := makeBook("user-xyz", "导入词书", nil, []Word{{Word: "ok"}}, false)
	a.books[custom.ID] = custom
	a.userIDs = []string{custom.ID}
	if err := a.saveSettings(Settings{GroupSize: 15, ActiveBook: "user-xyz"}); err != nil {
		t.Fatal(err)
	}
	got = a.loadSettings()
	if got.ActiveBook != "user-xyz" {
		t.Fatalf("user book settings: %+v", got)
	}
}

func TestSubmitResultLogsLearnThenReview(t *testing.T) {
	a := testApp(t)
	if err := a.SubmitResult("cet4", "apple", "en2zh", true); err != nil {
		t.Fatal(err)
	}
	if err := a.SubmitResult("cet4", "apple", "spell", true); err != nil {
		t.Fatal(err)
	}
	today := time.Now().Format("2006-01-02")
	counts := a.activityCounts(today, today, "cet4")
	if counts[today].Learn != 1 || counts[today].Review != 0 {
		t.Fatalf("after first spell want learn=1 review=0, got %+v", counts[today])
	}
	if err := a.SubmitResult("cet4", "apple", "spell", true); err != nil {
		t.Fatal(err)
	}
	counts = a.activityCounts(today, today, "cet4")
	if counts[today].Learn != 1 || counts[today].Review != 1 {
		t.Fatalf("after second spell want learn=1 review=1, got %+v", counts[today])
	}
	if err := a.SubmitResult("cet4", "apple", "spell", false); err != nil {
		t.Fatal(err)
	}
	counts = a.activityCounts(today, today, "cet4")
	if counts[today].Learn != 1 || counts[today].Review != 1 {
		t.Fatalf("duplicate should be ignored, got %+v", counts[today])
	}
	p := a.getProgress("cet4", "apple")
	if p.IntervalIdx < 0 {
		t.Fatalf("progress should be scheduled, got %+v", p)
	}
}

func TestActivityIsPerBook(t *testing.T) {
	a := testApp(t)
	a.books["cet6"] = makeBook("cet6", "英语六级", nil, []Word{{Word: "apple", Definition: "苹果"}}, true)
	if err := a.SubmitResult("cet4", "apple", "spell", true); err != nil {
		t.Fatal(err)
	}
	if err := a.SubmitResult("cet6", "apple", "spell", true); err != nil {
		t.Fatal(err)
	}
	today := time.Now().Format("2006-01-02")
	c4 := a.activityCounts(today, today, "cet4")
	c6 := a.activityCounts(today, today, "cet6")
	if c4[today].Learn != 1 || c6[today].Learn != 1 {
		t.Fatalf("per-book learn counts cet4=%+v cet6=%+v", c4[today], c6[today])
	}
	week4 := a.GetWeeklyActivity("cet4")
	week6 := a.GetWeeklyActivity("cet6")
	if week4[6].Learn != 1 || week6[6].Learn != 1 {
		t.Fatalf("weekly not isolated: 4=%+v 6=%+v", week4[6], week6[6])
	}
}

func TestWeeklyAndMonthlyFillZeros(t *testing.T) {
	a := testApp(t)
	week := a.GetWeeklyActivity("cet4")
	if len(week) != 7 {
		t.Fatalf("weekly length %d", len(week))
	}
	today := time.Now().Format("2006-01-02")
	if week[6].Day != today {
		t.Fatalf("week should end today, got %s want %s", week[6].Day, today)
	}
	if err := a.SubmitResult("cet4", "apple", "spell", true); err != nil {
		t.Fatal(err)
	}
	if err := a.SubmitResult("cet4", "tree", "spell", true); err != nil {
		t.Fatal(err)
	}
	week = a.GetWeeklyActivity("cet4")
	if week[6].Learn != 2 || week[6].Review != 0 {
		t.Fatalf("today counts: %+v", week[6])
	}
	for i := 0; i < 6; i++ {
		if week[i].Learn != 0 || week[i].Review != 0 {
			t.Fatalf("prior day not zero: %+v", week[i])
		}
	}
	month := a.GetMonthlyActivity("cet4")
	now := time.Now()
	if month.Year != now.Year() || month.Month != int(now.Month()) {
		t.Fatalf("month header: %+v", month)
	}
	last := time.Date(now.Year(), now.Month()+1, 0, 0, 0, 0, 0, now.Location()).Day()
	if len(month.Days) != last {
		t.Fatalf("days %d want %d", len(month.Days), last)
	}
	found := false
	for _, d := range month.Days {
		if d.Day == today {
			found = true
			if d.Learn != 2 {
				t.Fatalf("month today: %+v", d)
			}
		}
	}
	if !found {
		t.Fatal("today missing from month")
	}
}

func TestActivityNilDB(t *testing.T) {
	a := &App{}
	week := a.GetWeeklyActivity("cet4")
	if len(week) != 7 {
		t.Fatalf("nil db weekly %d", len(week))
	}
	month := a.GetMonthlyActivity("cet4")
	if len(month.Days) < 28 {
		t.Fatalf("nil db month %d", len(month.Days))
	}
	a.logActivity("learn", "cet4", "apple")
}

func TestUnknownBookSubmit(t *testing.T) {
	a := testApp(t)
	if err := a.SubmitResult("missing", "x", "spell", true); err == nil {
		t.Fatal("expected error")
	}
}

func TestGetBooksIncludesUserBooks(t *testing.T) {
	a := testApp(t)
	custom := makeBook("user-1", "自建词书", nil, []Word{{Word: "hello"}, {Word: "world"}}, false)
	if err := a.saveUserBook(custom); err != nil {
		t.Fatal(err)
	}
	if err := a.loadUserBooks(); err != nil {
		t.Fatal(err)
	}
	books := a.GetBooks()
	var ids []string
	for _, b := range books {
		ids = append(ids, b.ID)
		if b.ID == "cet4" && !b.Builtin {
			t.Fatal("cet4 should be builtin")
		}
		if b.ID == "user-1" {
			if b.Builtin || b.Title != "自建词书" || b.Total != 2 {
				t.Fatalf("user book info: %+v", b)
			}
		}
	}
	if len(ids) < 3 || ids[0] != "cet4" || ids[1] != "cet6" || ids[len(ids)-1] != "user-1" {
		t.Fatalf("order %v", ids)
	}
}
