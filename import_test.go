package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseWordBookJSON(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "mine.json")
	raw := `{
	  "name": "旅行单词",
	  "words": [
	    {"word": "ticket", "phonetic": "ˈtɪkɪt", "definition": "票"},
	    {"word": "ticket", "definition": "重复应被忽略"},
	    {"word": "  ", "definition": "空行"},
	    {"word": "passport", "ipa": "ˈpɑːspɔːt", "definition": "护照"}
	  ]
	}`
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	b, err := parseWordBookFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if b.Title != "旅行单词" || len(b.Words) != 2 {
		t.Fatalf("got title=%s n=%d", b.Title, len(b.Words))
	}
	if b.Words[0].IPA != "ˈtɪkɪt" || b.Words[1].IPA != "ˈpɑːspɔːt" {
		t.Fatalf("ipa: %+v", b.Words)
	}
}

func TestParseWordBookJSONTitleAlias(t *testing.T) {
	b, err := parseWordBookJSON([]byte(`{"title":"标题","words":[{"word":"hi"}]}`))
	if err != nil || b.Title != "标题" || len(b.Words) != 1 {
		t.Fatalf("title alias: %+v %v", b, err)
	}
}

func TestParseWordBookJSONErrors(t *testing.T) {
	if _, err := parseWordBookJSON([]byte(`{`)); err == nil {
		t.Fatal("bad json")
	}
	if _, err := parseWordBookJSON([]byte(`{"words":[{"word":"a"}]}`)); err == nil {
		t.Fatal("missing name")
	}
	if _, err := parseWordBookJSON([]byte(`{"name":"空","words":[]}`)); err == nil {
		t.Fatal("empty words")
	}
}

func TestParseWordBookCSV(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "我的词表.csv")
	raw := "word,phonetic,definition\napple,ˈæpl,苹果\nbanana,,香蕉\n,skip,\nApple,dup,重复\n"
	if err := os.WriteFile(path, []byte("\ufeff"+raw), 0o644); err != nil {
		t.Fatal(err)
	}
	b, err := parseWordBookFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if b.Title != "我的词表" || len(b.Words) != 2 {
		t.Fatalf("got title=%s n=%d words=%+v", b.Title, len(b.Words), b.Words)
	}
	if b.Words[0].IPA != "ˈæpl" || b.Words[1].Definition != "香蕉" {
		t.Fatalf("fields: %+v", b.Words)
	}
}

func TestParseWordBookCSVOptionalPhonetic(t *testing.T) {
	b, err := parseWordBookCSV([]byte("word,definition\ncat,猫\n"), "动物")
	if err != nil || len(b.Words) != 1 || b.Words[0].Word != "cat" {
		t.Fatalf("%+v %v", b, err)
	}
}

func TestParseWordBookTSV(t *testing.T) {
	b, err := parseWordBookCSV([]byte("word\tphonetic\tdefinition\ndog\tdɒg\t狗\n"), "tsv")
	if err != nil || len(b.Words) != 1 || b.Words[0].IPA != "dɒg" {
		t.Fatalf("%+v %v", b, err)
	}
}

func TestParseWordBookCSVBadHeader(t *testing.T) {
	if _, err := parseWordBookCSV([]byte("foo,bar\n1,2\n"), "x"); err == nil {
		t.Fatal("expected header error")
	}
}

func TestUserBookPersists(t *testing.T) {
	a := testApp(t)
	book, err := parseWordBookJSON([]byte(`{"name":"课堂","words":[{"word":"desk","definition":"课桌"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	book.ID = newUserBookID(book.Title, a.books)
	if err := a.saveUserBook(book); err != nil {
		t.Fatal(err)
	}
	a2 := &App{db: a.db, books: map[string]*Book{
		"cet4": a.books["cet4"],
		"cet6": a.books["cet6"],
	}}
	if err := a2.loadUserBooks(); err != nil {
		t.Fatal(err)
	}
	got := a2.books[book.ID]
	if got == nil || got.Builtin || got.Title != "课堂" || got.find("desk") == nil {
		t.Fatalf("reloaded: %+v", got)
	}
	infos := a2.GetBooks()
	if infos[len(infos)-1].ID != book.ID {
		t.Fatalf("not listed: %+v", infos)
	}
}

func TestImportTemplatesParse(t *testing.T) {
	dir := t.TempDir()
	jsonPath := filepath.Join(dir, "词书导入模板.json")
	msg, err := writeImportTemplate(jsonPath)
	if err != nil {
		t.Fatal(err)
	}
	if msg == "" {
		t.Fatal("empty message")
	}
	b, err := parseWordBookFile(jsonPath)
	if err != nil {
		t.Fatal(err)
	}
	if b.Title != "示例词书" || len(b.Words) != 3 {
		t.Fatalf("json template: title=%s n=%d", b.Title, len(b.Words))
	}
	if b.Words[0].Word != "apple" || b.Words[0].IPA == "" || b.Words[0].Definition == "" {
		t.Fatalf("apple: %+v", b.Words[0])
	}

	csvPath := filepath.Join(dir, "我的词书.csv")
	if _, err := writeImportTemplate(csvPath); err != nil {
		t.Fatal(err)
	}
	b, err = parseWordBookFile(csvPath)
	if err != nil {
		t.Fatal(err)
	}
	if b.Title != "我的词书" || len(b.Words) != 3 || b.Words[2].Word != "focus" {
		t.Fatalf("csv template: %+v", b)
	}

	noExt := filepath.Join(dir, "词书导入模板")
	msg, err = writeImportTemplate(noExt)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parseWordBookFile(noExt + ".json"); err != nil {
		t.Fatal(err)
	}
}
