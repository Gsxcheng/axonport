package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"hub.local/internal/desktop"
	"hub.local/internal/hub"
	"hub.local/internal/pair"
)

// TestQuestionWords puts into words what TestPairing in the hub kept of a real
// pairing and of a real command that was asked about, the way the windows show
// them. The desktop's TestShowSaved shows them and takes their pictures.
func TestQuestionWords(t *testing.T) {
	dir := os.Getenv("SHOTS")
	if dir == "" {
		t.Skip("SHOTS is not set")
	}
	var a hub.Ask
	var p pair.Asking
	for name, v := range map[string]any{"ask.json": &a, "pairing.json": &p} {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(b, v); err != nil {
			t.Fatal(err)
		}
	}
	folder := `D:\帮手干活`
	if pair.Shells()[0] == "sh" {
		folder = "/Users/me/帮手干活"
	}
	qs := map[string]desktop.Question{
		"pairing-zh": pairQuestion(p, folder, true), "pairing-en": pairQuestion(p, folder, false),
		"command-zh": question(&a, true), "command-en": question(&a, false),
	}
	b, _ := json.MarshalIndent(qs, "", "  ")
	if err := os.WriteFile(filepath.Join(dir, "questions.json"), b, 0o644); err != nil {
		t.Fatal(err)
	}
}
