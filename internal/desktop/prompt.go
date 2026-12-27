package desktop

import (
	"errors"
	"sync/atomic"
	"time"
)

// Question is what the confirmation window shows. The texts are ready to show.
type Question struct {
	Title, Head, Note, Body string
	Why                     []string // what needs a yes, one line each
	Deny, Once, Always      string   // Always is left out when it is empty
	Countdown               string   // holds one %d for the seconds
	Until                   int64    // unix time in ms

	// For the small window, which comes first, in everyday words.
	Name      string      // of the plugin
	Wants     string      // below the name
	Level     int         // 0 is plain, 1 is worth a look, 2 is dangerous
	LevelText string      // the same in a word
	LevelNote string      // and in a few more
	Do        []string    // what it would do, one line each
	Facts     [][2]string // a short label and what it says
	Reason    string      // what the AI says it is for
	Unproved  string      // that nobody checked that
	Hint      string      // what "always" covers, or that there is none
	Details   string      // the way to the large window with everything
	Queue     string      // how many more wait; holds one %d
}

// Answers, the same words the hub uses.
const (
	AnswerDeny   = "deny"
	AnswerOnce   = "once"
	AnswerAlways = "always"
)

// The windows also end with these.
const (
	answerDetails = "details"
	answerBack    = "back"
)

const guardFor = 1200 * time.Millisecond // against a click meant for another window

var queued atomic.Int32 // questions behind the one that shows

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
