package desktop

import (
	"errors"
	"regexp"
	"strings"
)

// Question is what the confirmation window shows. The texts are ready to show.
type Question struct {
	Title, Head, Note, Body string
	Why                     []string // what needs a yes, one line each
	Deny, Once, Always      string   // Always is left out when it is empty
	Countdown               string   // holds one %d for the seconds
	Until                   int64    // unix time in ms

	// For the small window, which comes first.
	Name    string   // of the plugin
	Wants   string   // below the name
	Brief   []string // what it would do, one line each
	Hint    string   // what "always" covers
	Careful string   // in place of Hint, when each call has to be allowed by itself
	Details string   // the way to the large window with everything
	Queue   string   // how many more wait; holds one %d
}

// Answers, the same words the hub uses.
const (
	AnswerDeny   = "deny"
	AnswerOnce   = "once"
	AnswerAlways = "always"
)

// rows is about how many lines a text takes at a width in half characters.
func rows(s string, width int) int {
	n, at := 1, 0
	for _, r := range s {
		w := 1
		if r >= 0x1100 {
			w = 2
		}
		if at += w; at > width {
			n, at = n+1, w
		}
	}
	return n
}

var pathRe = regexp.MustCompile(`[A-Za-z]:[\\/][^：*?"<>|\r\n]*`)

// short leaves out the beginning of long paths. The large window has them whole.
func short(s string) string {
	return pathRe.ReplaceAllStringFunc(s, func(p string) string {
		end := ""
		for _, w := range []string{" 里", ": ", " ("} { // where our own words go on
			if i := strings.Index(p, w); i > 0 {
				p, end = p[:i], p[i:]+end
			}
		}
		r, cut := []rune(p), 0
		for i, n := len(r)-2, 0; i > 2 && len(r) > 24 && n < 2; i-- {
			if r[i] == '\\' || r[i] == '/' {
				if n++; n == 1 || len(r)-i <= 32 { // two names if they are not long
					cut = i
				}
			}
		}
		if cut > 0 {
			p = "…" + string(r[cut:])
		}
		return p + end
	})
}

// ErrNoPrompt means that this system has no such window; the page asks then.
var ErrNoPrompt = errors.New("no confirmation window on this system")
