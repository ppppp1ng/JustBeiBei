package main

import (
	"strings"
	"testing"
)

func TestAudioKeys(t *testing.T) {
	keys := audioKeys("analyze/analyse")
	joined := strings.Join(keys, ",")
	if !strings.Contains(joined, "analyze") || !strings.Contains(joined, "analyse") {
		t.Fatalf("slash keys: %v", keys)
	}
	keys = audioKeys("labo(u)r")
	joined = strings.Join(keys, ",")
	if !strings.Contains(joined, "labor") || !strings.Contains(joined, "labour") {
		t.Fatalf("paren keys: %v", keys)
	}
	keys = audioKeys("O’clock")
	if keys[0] != "o'clock" {
		t.Fatalf("apostrophe: %v", keys)
	}
}

func TestCommonsURLHash(t *testing.T) {
	urls := commonsURLs("En-us-dictionary.ogg")
	if len(urls) < 2 {
		t.Fatalf("urls: %v", urls)
	}
	if !strings.Contains(urls[1], "/c/cf/En-us-dictionary.ogg") {
		t.Fatalf("unexpected original url %s", urls[1])
	}
	if !strings.Contains(urls[0], "/transcoded/c/cf/En-us-dictionary.ogg/En-us-dictionary.ogg.mp3") {
		t.Fatalf("unexpected transcode url %s", urls[0])
	}
}

func TestLoadAudioIndexAndLookup(t *testing.T) {
	idx, err := loadAudioIndex()
	if err != nil {
		t.Fatal(err)
	}
	if len(idx) < 1000 {
		t.Fatalf("index too small: %d", len(idx))
	}
	a := &App{audio: idx}
	if a.lookupAudioFile("abandon") == "" {
		t.Fatal("missing abandon")
	}
	if a.lookupAudioFile("ANALYZE/analyse") == "" {
		t.Fatal("slash form should resolve")
	}
	if a.lookupAudioFile("zzzz-not-a-word-xyz") != "" {
		t.Fatal("unknown word")
	}
	hit := a.LookupWordAudio("hospital")
	if !hit.Available || hit.File == "" || hit.Accent == "" {
		t.Fatalf("hospital hit: %+v", hit)
	}
}

func TestAudioAccent(t *testing.T) {
	if audioAccent("en-us-abandon.ogg") != "us" {
		t.Fatal("us")
	}
	if audioAccent("En-uk-dictionary.ogg") != "uk" {
		t.Fatal("uk")
	}
}
