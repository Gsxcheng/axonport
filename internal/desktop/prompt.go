package desktop

import "errors"

// Question is what the confirmation window shows. The texts are ready to show.
type Question struct {
	Title, Head, Note, Body string
	Why                     []string // what needs a yes, one line each
	Deny, Once, Always      string   // Always is left out when it is empty
	Countdown               string   // holds one %d for the seconds
	Until                   int64    // unix time in ms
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

// ErrNoPrompt means that this system has no such window; the page asks then.
var ErrNoPrompt = errors.New("no confirmation window on this system")
