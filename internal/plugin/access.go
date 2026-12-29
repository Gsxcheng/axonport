package plugin

import (
	"errors"
	"fmt"
	"path"
	"slices"
)

// Level says what happens to a call of a tool.
type Level string

const (
	Off   Level = "off"   // the tool is neither shown nor called
	Ask   Level = "ask"   // the user is asked on this computer, each time
	Auto  Level = "auto"  // fixed rules read the code first, the user is asked about the rest
	Allow Level = "allow" // passed on at once
)

func (l Level) Valid() bool { return l == Off || l == Ask || l == Auto || l == Allow }

// Rule is what the plugin's author suggests for some tools. The user's own
// choice comes first, and a tool that no rule names is asked about.
type Rule struct {
	Tools []string `json:"tools"` // names; * is a wildcard
	Level Level    `json:"level"`
	// Only narrows allow: the call may carry no other arguments than these,
	// otherwise the user is asked. An argument that a later version of the
	// server adds is therefore asked about too.
	Only []string `json:"only,omitempty"`
	Note Text     `json:"note,omitempty"` // shown when the user is asked
	// Code names the argument that holds Python, and Claims those that only say
	// something about the call and change nothing. Both are for the level auto,
	// also when the user picks it.
	Code   string   `json:"code,omitempty"`
	Claims []string `json:"claims,omitempty"`
	// Shell names the argument that holds a command for cmd, PowerShell or sh,
	// read by the rules like Code.
	Shell string `json:"shell,omitempty"`
}

func checkRules(rules []Rule) error {
	for _, r := range rules {
		if len(r.Tools) == 0 {
			return errors.New("an access rule names no tools")
		}
		for _, pat := range r.Tools {
			if _, err := path.Match(pat, ""); err != nil {
				return fmt.Errorf("tool pattern %q is invalid", pat)
			}
		}
		if !r.Level.Valid() {
			return fmt.Errorf("access level is %q, it must be off, ask, auto or allow", r.Level)
		}
		if r.Code != "" && r.Shell != "" {
			return errors.New(`a rule has "code" or "shell", not both`)
		}
		if len(r.Only) > 0 && r.Level != Allow {
			return errors.New(`"only" goes with the level allow`)
		}
	}
	return nil
}

// Rule finds the first rule for a tool, or the one that says to ask.
func (m *Manifest) Rule(tool string) Rule {
	for _, r := range m.Access {
		for _, pat := range r.Tools {
			if ok, _ := path.Match(pat, tool); ok {
				return r
			}
		}
	}
	return Rule{Level: Ask}
}

// For is the level for one call, given the names of its arguments.
func (r Rule) For(args []string) Level {
	if r.Level == Allow && len(r.Only) > 0 {
		for _, a := range args {
			if !slices.Contains(r.Only, a) {
				return Ask
			}
		}
	}
	return r.Level
}
