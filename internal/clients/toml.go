package clients

import (
	"bytes"
	"encoding/json"
	"errors"
	"slices"
	"strings"
)

// A TOML file is read only as far as it takes to know where each table starts:
// a new one goes to the end, and that needs no change to anything before it.

// statement is one line of the file, or several when a value goes on.
type statement struct {
	from, end int
	table     []string // of a line that opens a table
	key       []string // of a line that sets something
}

// statements splits a file. Text in quotes and brackets hides what looks like
// a table inside of them.
func statements(b []byte) ([]statement, error) {
	var out []statement
	i := 0
	if bytes.HasPrefix(b, bom) {
		i = len(bom)
	}
	for i < len(b) {
		s := statement{from: i}
		for i < len(b) && (b[i] == ' ' || b[i] == '\t') {
			i++
		}
		var err error
		switch {
		case i < len(b) && b[i] == '[':
			for i++; i < len(b) && b[i] == '['; i++ {
			}
			if s.table, i, err = names(b, i); err != nil {
				return nil, err
			}
			if i >= len(b) || b[i] != ']' {
				return nil, errShape
			}
		case i < len(b) && b[i] != '#' && b[i] != '\n' && b[i] != '\r':
			if s.key, i, err = names(b, i); err != nil {
				return nil, err
			}
			if i >= len(b) || b[i] != '=' {
				return nil, errShape
			}
		}
		depth := 0
	line:
		for i < len(b) {
			switch c := b[i]; {
			case c == '#':
				for i < len(b) && b[i] != '\n' {
					i++
				}
			case c == '"' || c == '\'':
				if i, err = passText(b, i); err != nil {
					return nil, err
				}
			case c == '\n':
				i++
				if depth <= 0 {
					break line
				}
			default:
				if s.table == nil && (c == '[' || c == '{') {
					depth++
				} else if s.table == nil && (c == ']' || c == '}') {
					depth--
				}
				i++
			}
		}
		if depth > 0 {
			return nil, errShape
		}
		s.end = i
		out = append(out, s)
	}
	return out, nil
}

// passText goes to the end of a text in quotes, of one line or of several.
func passText(b []byte, i int) (int, error) {
	q := b[i : i+1]
	if long := bytes.Repeat(q, 3); bytes.HasPrefix(b[i:], long) {
		for j := i + 3; j < len(b); j++ {
			if b[j] == '\\' && q[0] == '"' {
				j++
			} else if bytes.HasPrefix(b[j:], long) {
				for j += 3; j < len(b) && b[j] == q[0]; j++ {
				}
				return j, nil
			}
		}
		return i, errShape
	}
	for j := i + 1; j < len(b) && b[j] != '\n'; j++ {
		if b[j] == '\\' && q[0] == '"' {
			j++
		} else if b[j] == q[0] {
			return j + 1, nil
		}
	}
	return i, errShape
}

// names reads a.b."c d".
func names(b []byte, i int) ([]string, int, error) {
	blanks := func() {
		for i < len(b) && (b[i] == ' ' || b[i] == '\t') {
			i++
		}
	}
	var out []string
	for {
		blanks()
		start := i
		switch {
		case i < len(b) && (b[i] == '"' || b[i] == '\''):
			end, err := passText(b, i)
			if err != nil {
				return nil, i, err
			}
			s := string(b[i+1 : end-1])
			if b[i] == '"' && json.Unmarshal(b[i:end], &s) != nil {
				return nil, i, errShape
			}
			out, i = append(out, s), end
		default:
			for i < len(b) && (b[i] == '_' || b[i] == '-' || b[i] >= '0' && b[i] <= '9' || b[i] >= 'a' && b[i] <= 'z' || b[i] >= 'A' && b[i] <= 'Z') {
				i++
			}
			if i == start {
				return nil, i, errShape
			}
			out = append(out, string(b[start:i]))
		}
		blanks()
		if i >= len(b) || b[i] != '.' {
			return out, i, nil
		}
		i++
	}
}

var errOtherWay = errors.New("the entry is written in a way that is not changed here")

// findTOML returns the parts of the file that hold the table group.name.
func findTOML(b []byte, group, name string) (parts []statement, err error) {
	all, err := statements(b)
	if err != nil {
		return nil, err
	}
	var in []string
	mine := false
	for _, s := range all {
		if s.table != nil {
			in = s.table
			mine = len(in) >= 2 && in[0] == group && in[1] == name
		} else if s.key != nil && !mine {
			full := slices.Concat(in, s.key)
			if full[0] == group && (len(full) == 1 || full[1] == name) {
				return nil, errOtherWay
			}
		}
		if mine {
			parts = append(parts, s)
		}
	}
	return parts, nil
}

func getTOML(b []byte, group, name string) (string, error) {
	parts, err := findTOML(b, group, name)
	var out strings.Builder
	for _, s := range parts {
		out.Write(b[s.from:s.end])
	}
	return out.String(), err
}

func putTOML(b []byte, group, name, text string) ([]byte, error) {
	out, err := cutTOML(b, group, name)
	if err != nil {
		return nil, err
	}
	nl := "\n"
	if bytes.Contains(b, []byte("\r\n")) {
		nl = "\r\n"
	}
	if !blank(out) {
		out = append(bytes.TrimRight(out, " \t\r\n"), nl+nl...)
	}
	out = append(out, strings.ReplaceAll(strings.TrimSpace(text), "\n", nl)+nl...)
	if now, err := findTOML(out, group, name); err != nil || len(now) == 0 {
		return nil, errors.Join(errShape, err)
	}
	return out, nil
}

func cutTOML(b []byte, group, name string) ([]byte, error) {
	parts, err := findTOML(b, group, name)
	if err != nil {
		return nil, err
	}
	// Comments and empty lines at the end belong to the table that follows.
	for len(parts) > 0 && parts[len(parts)-1].table == nil && parts[len(parts)-1].key == nil && parts[len(parts)-1].end < len(b) {
		parts = parts[:len(parts)-1]
	}
	out := slices.Clone(b)
	for i := len(parts) - 1; i >= 0; i-- {
		out = slices.Delete(out, parts[i].from, parts[i].end)
	}
	return out, nil
}
