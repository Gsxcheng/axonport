package review

import (
	"errors"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

type kind int

const (
	name kind = iota
	number
	text // a string
	op
	newline
	comment
)

type token struct {
	kind   kind
	s      string // for a string, its value
	line   int
	opaque bool   // a string whose value is not all known: an f-string, bytes, \N{…}
	dark   bool   // nothing is known of it: bytes, \N{…}
	spec   string // of the "{" before an expression in an f-string: its format
}

var errLex = errors.New("not readable as Python")

// lex splits Python source the way Python 3.12 and later do. Where versions
// differ, or where it is not sure, it gives up, and the code counts as unclear.
func lex(src string) ([]token, error) {
	src = tidy(src)
	if !utf8.ValidString(src) || strings.ContainsRune(src, 0) {
		return nil, errLex
	}
	return lexPart(src, 1, 0)
}

func tidy(src string) string {
	return strings.TrimPrefix(strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(src), "\ufeff")
}

func isStart(r rune) bool { return r == '_' || unicode.IsLetter(r) }
func isPart(r rune) bool {
	return isStart(r) || unicode.IsDigit(r) || unicode.In(r, unicode.Mn, unicode.Mc, unicode.Nd, unicode.Pc)
}

func lexPart(src string, line, depth int) ([]token, error) {
	if depth > 3 {
		return nil, errLex
	}
	var out []token
	add := func(k kind, s string) { out = append(out, token{kind: k, s: s, line: line}) }
	for i := 0; i < len(src); {
		c := src[i]
		switch {
		case c == '\n':
			add(newline, "\n")
			line++
			i++
		case c == ' ' || c == '\t' || c == '\f':
			i++
		case c == '\\':
			if i+1 >= len(src) || src[i+1] != '\n' {
				return nil, errLex
			}
			line++
			i += 2
		case c == '#':
			j := strings.IndexByte(src[i:], '\n')
			if j < 0 {
				j = len(src) - i
			}
			add(comment, src[i:i+j])
			i += j
		case c >= '0' && c <= '9' || c == '.' && i+1 < len(src) && src[i+1] >= '0' && src[i+1] <= '9':
			j := i + 1
			for j < len(src) && (src[j] == '.' || src[j] == '_' || src[j] >= '0' && src[j] <= '9' || src[j]|32 >= 'a' && src[j]|32 <= 'z' ||
				(src[j] == '+' || src[j] == '-') && src[j-1]|32 == 'e' && !strings.HasPrefix(strings.ToLower(src[i:j]), "0x")) {
				j++
			}
			// "1if x" is legal and old; nobody needs it here.
			n := strings.ToLower(strings.ReplaceAll(src[i:j], "_", ""))
			if _, err := strconv.ParseFloat(strings.TrimSuffix(n, "j"), 64); err != nil {
				if _, err := strconv.ParseUint(n, 0, 64); err != nil && strings.Trim(n, "0123456789") != "" {
					return nil, errLex
				}
			}
			add(number, src[i:j])
			i = j
		case c == '"' || c == '\'':
			n, toks, err := lexString(src[i:], "", line, depth)
			if err != nil {
				return nil, err
			}
			out = append(out, toks...)
			line += strings.Count(src[i:i+n], "\n")
			i += n
		default:
			r, size := utf8.DecodeRuneInString(src[i:])
			if isStart(r) {
				j := i + size
				for j < len(src) {
					r, size := utf8.DecodeRuneInString(src[j:])
					if !isPart(r) {
						break
					}
					j += size
				}
				word := src[i:j]
				if j < len(src) && (src[j] == '"' || src[j] == '\'') {
					p := strings.ToLower(word)
					if len(p) > 2 || strings.Trim(p, "rbuft") != "" {
						return nil, errLex
					}
					n, toks, err := lexString(src[j:], p, line, depth)
					if err != nil {
						return nil, err
					}
					out = append(out, toks...)
					line += strings.Count(src[j:j+n], "\n")
					i = j + n
					continue
				}
				add(name, word)
				i = j
				continue
			}
			if r >= utf8.RuneSelf || !strings.ContainsRune("()[]{}.,:;=+-*/%@&|^~<>!", r) {
				return nil, errLex
			}
			for _, o := range []string{"**=", "//=", ">>=", "<<=", "...", ":=", "==", "!=", "<=", ">=", "->", "+=", "-=", "*=", "/=", "%=", "&=", "|=", "^=", "@=", "**", "//", "<<", ">>"} {
				if strings.HasPrefix(src[i:], o) {
					size = len(o)
					break
				}
			}
			add(op, src[i:i+size])
			i += size
		}
	}
	return out, nil
}

// lexString reads one string that starts with its quote, and says how long it
// is. The expressions inside an f-string follow it as ordinary tokens.
func lexString(src, prefix string, line, depth int) (int, []token, error) {
	q := src[:1]
	if strings.HasPrefix(src, strings.Repeat(q, 3)) {
		q = src[:3]
	}
	raw, format := strings.Contains(prefix, "r"), strings.ContainsAny(prefix, "ft")
	bytes := strings.Contains(prefix, "b")
	t := token{kind: text, line: line, opaque: format || bytes, dark: bytes || strings.Contains(prefix, "t")}
	var val strings.Builder
	var inner []token
	for i := len(q); i < len(src); {
		switch {
		case strings.HasPrefix(src[i:], q):
			t.s = val.String()
			return i + len(q), append([]token{t}, inner...), nil
		case src[i] == '\n' && len(q) == 1:
			return 0, nil, errLex
		case src[i] == '\\':
			if i+1 >= len(src) {
				return 0, nil, errLex
			}
			if raw {
				val.WriteString(src[i : i+2])
				i += 2
				continue
			}
			n, s, known := escape(src[i:])
			if n == 0 {
				return 0, nil, errLex
			}
			t.opaque, t.dark = t.opaque || !known, t.dark || !known
			val.WriteString(s)
			i += n
		case format && (src[i] == '{' || src[i] == '}'):
			if i+1 < len(src) && src[i+1] == src[i] {
				val.WriteByte(src[i])
				i += 2
				continue
			}
			if src[i] == '}' {
				return 0, nil, errLex
			}
			d, j := 1, i+1
			for ; j < len(src) && d > 0; j++ {
				switch src[j] {
				case '{':
					d++
				case '}':
					d--
				case '#', '\\':
					return 0, nil, errLex
				}
				if strings.HasPrefix(src[j:], q) { // versions differ here
					return 0, nil, errLex
				}
			}
			if d > 0 {
				return 0, nil, errLex
			}
			at := line + strings.Count(src[:i], "\n")
			expr, spec := cutSpec(src[i+1 : j-1])
			in, err := lexPart(expr, at, depth+1)
			if err != nil {
				return 0, nil, err
			}
			more, err := lexSpec(spec, at, depth+1)
			if err != nil {
				return 0, nil, err
			}
			in = append(in, more...)
			inner = append(append(inner, token{kind: op, s: "{", line: at, spec: spec}), in...)
			inner = append(inner, token{kind: op, s: "}", line: at})
			val.WriteString("\x00") // something unknown stands here
			i = j
		default:
			val.WriteByte(src[i])
			i++
		}
	}
	return 0, nil, errLex
}

// cutSpec splits {expression!r:format}.
func cutSpec(s string) (expr, spec string) {
	depth := 0
	for i := 0; i < len(s); i++ {
		switch c := s[i]; c {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		case '"', '\'':
			j := strings.IndexByte(s[i+1:], c)
			if j < 0 {
				return s, ""
			}
			i += j + 1
		case ':':
			if depth == 0 {
				return s[:i], s[i+1:]
			}
		}
	}
	return s, ""
}

// lexSpec reads the format after the colon, which can hold expressions too.
// Its own part may be nothing but a short format such as 03d or %Y-%m-%d.
func lexSpec(s string, line, depth int) ([]token, error) {
	var out []token
	own := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '{' {
			j, d := i+1, 1
			for ; j < len(s) && d > 0; j++ {
				if s[j] == '{' {
					d++
				} else if s[j] == '}' {
					d--
				}
			}
			if d > 0 {
				return nil, errLex
			}
			in, err := lexPart(s[i+1:j-1], line, depth+1)
			if err != nil {
				return nil, err
			}
			out = append(append(append(out, token{kind: op, s: "{", line: line}), in...), token{kind: op, s: "}", line: line})
			i = j - 1
			continue
		}
		c := s[i]
		if own++; own > 30 || !(c >= '0' && c <= '9' || c|32 >= 'a' && c|32 <= 'z' || strings.IndexByte("<>=^+- #,_.%:/", c) >= 0) {
			return nil, errLex
		}
	}
	return out, nil
}

func escape(s string) (n int, out string, known bool) {
	switch s[1] {
	case '\n':
		return 2, "", true
	case '\\', '\'', '"':
		return 2, s[1:2], true
	case 'a', 'b', 'f', 'n', 'r', 't', 'v':
		return 2, map[byte]string{'a': "\a", 'b': "\b", 'f': "\f", 'n': "\n", 'r': "\r", 't': "\t", 'v': "\v"}[s[1]], true
	case 'x', 'u', 'U':
		w := map[byte]int{'x': 2, 'u': 4, 'U': 8}[s[1]]
		if len(s) < 2+w {
			return 0, "", false
		}
		v, err := strconv.ParseUint(s[2:2+w], 16, 32)
		if err != nil {
			return 0, "", false
		}
		return 2 + w, string(rune(v)), true
	case 'N':
		return 2, "", false
	case '0', '1', '2', '3', '4', '5', '6', '7':
		j := 1
		for j < len(s) && j < 4 && s[j] >= '0' && s[j] <= '7' {
			j++
		}
		v, _ := strconv.ParseUint(s[1:j], 8, 32)
		return j, string(rune(v)), true
	}
	return 1, "\\", true // not an escape: the backslash stays
}
