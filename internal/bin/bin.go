// Package bin keeps programs that work in a project folder from deleting what
// is in there: they can only move it to one folder, which the user empties.
//
// No system tells moving from deleting: without the right to delete, a program
// can neither rename a file nor save over one, and Blender does both each time
// it saves. So this sits in the programs themselves, in Python and in Node.js,
// and takes the place of the functions that delete. A program that is written
// in something else, or code that is out to get round this, still can.
package bin

import (
	_ "embed"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// The folder is named in the user's language. Each name is known in both.
const (
	Chinese = "待删除"
	English = "To delete"
)

// In is the name of the folder in a project: the one that is there, or usual.
func In(project, usual string) string {
	for _, n := range []string{usual, Chinese, English} {
		if i, err := os.Lstat(filepath.Join(project, n)); err == nil && i.IsDir() && n != "" {
			return n
		}
	}
	if usual == "" {
		return English
	}
	return usual
}

// Look says how much is in a folder.
func Look(dir string) (files int, size int64) {
	filepath.WalkDir(dir, func(_ string, e fs.DirEntry, err error) error {
		if err == nil && !e.IsDir() {
			files++
			if i, err := e.Info(); err == nil {
				size += i.Size()
			}
		}
		return nil
	})
	return
}

//go:embed guard.py
var python string

//go:embed guard.js
var node string

// deleting finds commands that delete, in the plain case: one can be written to
// get round it. The same words do for Python and JavaScript.
const deleting = `(?:^\s*|[;&|(\n]\s*|(?:^|\s)(?:-c|/c|/k|-command|sudo|call|exec|xargs|do|then|else|-exec)\s+["']?)` +
	`(?:"[^"]*[\\/]|\S*[\\/])?(?:rm|rmdir|unlink|shred|srm|trash|del|erase|rd|ri|remove-item|rimraf)(?:\.exe)?"?(?=\s|$)` +
	`|\bgit(?:\.exe)?"?(?:\s+-c\s+\S+|\s+--?\S+)*\s+(?:clean|rm)(?=\s|$)` +
	`|\bfind\s.*\s-delete\b|\brobocopy\b.*\s/(?:mir|purge)\b|\brsync\b.*\s--del|\[(?:system\.)?io\.(?:file|directory)\]::delete`

// guarded are programs that these guards are in as well, or that hold code of
// another language, in which such words mean something else.
const guarded = `^\s*(?:"[^"]*[\\/]|\S*[\\/])?(?:python|pythonw|py|node|npx|npm|uvx?|blender)[\d.]*(?:\.exe|\.cmd)?"?(?:\s|$)`

// Python is code that has to run in Python before anything else does. With tell
// it prints what it moved, for an AI that reads what its code prints.
func Python(project, name string, tell bool) string { return fill(python, project, name, tell) }

// Node is the same for Node.js.
func Node(project, name string) string { return fill(node, project, name, false) }

func fill(s, project, name string, tell bool) string {
	b, _ := json.Marshal(map[string]any{"project": project, "bin": name, "tell": tell, "deleting": deleting, "guarded": guarded})
	text, _ := json.Marshal(string(b)) // one string that both languages read alike
	return strings.Replace(s, `"OPTIONS"`, string(text), 1)
}
