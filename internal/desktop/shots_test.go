//go:build windows || darwin

package desktop

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"
)

// TestShowSaved shows the windows that the main package put into
// SHOTS/questions.json and takes a picture of each, then lets it go.
func TestShowSaved(t *testing.T) {
	dir := os.Getenv("SHOTS")
	if dir == "" {
		t.Skip("SHOTS is not set")
	}
	b, err := os.ReadFile(filepath.Join(dir, "questions.json"))
	if err != nil {
		t.Fatal(err)
	}
	var qs map[string]Question
	if err := json.Unmarshal(b, &qs); err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(qs))
	for n := range qs {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		q := qs[n]
		q.Until = time.Now().Add(2 * time.Minute).UnixMilli()
		gone, done := make(chan struct{}), make(chan string, 1)
		go func() {
			a, err := Prompt(q, gone)
			if err != nil {
				t.Error(n, err)
			}
			done <- a
		}()
		time.Sleep(3 * time.Second)
		shoot(t, n)
		close(gone)
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Fatal(n, "did not go away")
		}
	}
}
