package hub

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"hub.local/internal/bridge"
)

// Readable lays out arguments for a person who has to decide about them. Text
// with several lines gets line numbers, and nothing can hide: characters that
// do not show, or that change the direction of text, are written out, and a
// long run of empty lines becomes one line that says so.
func Readable(args map[string]any) string {
	keys := make([]string, 0, len(args))
	for k := range args {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	var out strings.Builder
	for _, k := range keys {
		if out.Len() > 0 {
			out.WriteString("\n")
		}
		name := plain(k)
		s, isText := args[k].(string)
		if isText {
			s = strings.NewReplacer("\r\n", "\n", "\r", "\n", "\u2028", "\n", "\u2029", "\n").Replace(s)
		}
		switch {
		case isText && strings.Contains(s, "\n"):
			lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
			fmt.Fprintf(&out, "%s:\n", name)
			for i := 0; i < len(lines); i++ {
				j := i
				for j < len(lines) && strings.TrimSpace(lines[j]) == "" {
					j++
				}
				if j-i > 3 {
					fmt.Fprintf(&out, " ... │ (%d 个空行, empty lines)\n", j-i)
					i = j - 1
					continue
				}
				fmt.Fprintf(&out, "%4d │ %s\n", i+1, plain(lines[i]))
			}
		case isText:
			fmt.Fprintf(&out, "%s: %s\n", name, plain(s))
		default:
			b, _ := bridge.Encode(args[k])
			if len(b) > 100 {
				b, _ = json.MarshalIndent(args[k], "", "  ")
			}
			lines := strings.Split(string(b), "\n")
			for i := range lines {
				lines[i] = plain(lines[i])
			}
			fmt.Fprintf(&out, "%s: %s\n", name, strings.Join(lines, "\n"))
		}
	}
	return strings.TrimRight(out.String(), "\n")
}

func plain(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '\t':
			b.WriteString("    ")
		case unicode.IsPrint(r):
			b.WriteRune(r)
		default:
			fmt.Fprintf(&b, "\\u{%x}", r)
		}
	}
	return b.String()
}
