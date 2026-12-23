package hub

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

const keepLines = 500
const rotateAt = 2 << 20

var tellingRe = regexp.MustCompile(`(?i)error\b.*[:：]|cannot |failed|not found|no such|denied|refused|missing|invalid|required`)
var ansiRe = regexp.MustCompile("\x1b\\[[0-9;?]*[A-Za-z]")

// Log keeps the last lines in memory and appends them to a file. Values given
// to Hide never reach either.
type Log struct {
	path    string
	mu      sync.Mutex
	hide    []string
	line    []string
	part    []byte
	last    string // the program's own last line
	telling string // and its last one that speaks of an error
}

func NewLog(dir, id string) *Log {
	os.MkdirAll(dir, 0o700)
	return &Log{path: filepath.Join(dir, id+".log")}
}

func (l *Log) Hide(values ...string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, v := range values {
		if len(v) >= 6 && !slices.Contains(l.hide, v) {
			l.hide = append(l.hide, v)
		}
	}
}

func (l *Log) masked(text string) string {
	for _, h := range l.hide {
		text = strings.ReplaceAll(text, h, "***")
	}
	return text
}

func (l *Log) mask(text string) string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.masked(text)
}

func (l *Log) Print(text string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.print(text)
}

func (l *Log) print(text string) {
	text = strings.TrimRight(ansiRe.ReplaceAllString(text, ""), "\r\n\t ")
	if text == "" {
		return
	}
	text = l.masked(text)
	if len(text) > 4000 {
		text = strings.ToValidUTF8(text[:4000], "") + " …"
	}
	text = time.Now().Format("15:04:05 ") + text
	l.line = append(l.line, text)
	if len(l.line) > keepLines {
		l.line = append([]string(nil), l.line[len(l.line)-keepLines:]...)
	}
	if info, err := os.Stat(l.path); err == nil && info.Size() > rotateAt {
		os.Rename(l.path, l.path+".1")
	}
	if f, err := os.OpenFile(l.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600); err == nil {
		f.WriteString(time.Now().Format("2006-01-02 ") + text + "\n")
		f.Close()
	}
}

// Write takes a program's output, which may break anywhere.
func (l *Log) Write(b []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.part = append(l.part, b...)
	for {
		i := strings.IndexByte(string(l.part), '\n')
		if i < 0 {
			break
		}
		l.print(string(l.part[:i]))
		if t := strings.TrimSpace(string(l.part[:i])); t != "" && len(l.line) > 0 {
			line := l.line[len(l.line)-1][len("15:04:05 "):]
			l.last = line
			if tellingRe.MatchString(line) {
				l.telling = line
			}
		}
		l.part = l.part[i+1:]
	}
	if len(l.part) > 1<<16 {
		l.print(string(l.part))
		l.part = nil
	}
	return len(b), nil
}

func (l *Log) Lines() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.line...)
}

// Last is the line of the program itself that tends to say why it ended: the
// last one about an error, or else the last. Reading it clears it.
func (l *Log) Last() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	s := l.last
	if l.telling != "" {
		s = l.telling
	}
	l.last, l.telling = "", ""
	return strings.TrimSpace(s)
}
