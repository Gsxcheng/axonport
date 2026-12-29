package clients

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
)

// The settings files of other programs are not ours: people write comments in
// them, and some hold far more than MCP servers. So an entry is put into the
// text and taken out of it, and every other byte stays as it was.

var errShape = errors.New("the file is not what was expected")

type member struct {
	key      string
	from     int // where the name starts
	val, end int // the value
	comma    int // after the comma behind it, or 0
}

type object struct {
	open, close int // the two brackets
	members     []member
}

// skip passes blanks and comments.
func skip(b []byte, i int) int {
	for i < len(b) {
		switch {
		case strings.IndexByte(" \t\r\n", b[i]) >= 0:
			i++
		case bytes.HasPrefix(b[i:], []byte("//")):
			n := bytes.IndexByte(b[i:], '\n')
			if n < 0 {
				return len(b)
			}
			i += n
		case bytes.HasPrefix(b[i:], []byte("/*")):
			n := bytes.Index(b[i:], []byte("*/"))
			if n < 0 {
				return len(b)
			}
			i += n + 2
		default:
			return i
		}
	}
	return i
}

func quoted(b []byte, i int) (string, int, error) {
	if i >= len(b) || b[i] != '"' {
		return "", i, errShape
	}
	for j := i + 1; j < len(b); j++ {
		switch b[j] {
		case '\\':
			j++
		case '"':
			var s string
			err := json.Unmarshal(b[i:j+1], &s)
			return s, j + 1, err
		}
	}
	return "", i, errShape
}

// value finds the end of the value that starts at i.
func value(b []byte, i int) (int, error) {
	if i >= len(b) {
		return i, errShape
	}
	switch b[i] {
	case '{':
		o, err := readObject(b, i)
		return o.close + 1, err
	case '[':
		for i = skip(b, i+1); i < len(b) && b[i] != ']'; {
			end, err := value(b, i)
			if err != nil {
				return i, err
			}
			if i = skip(b, end); i < len(b) && b[i] == ',' {
				i = skip(b, i+1)
			} else if i >= len(b) || b[i] != ']' {
				return i, errShape
			}
		}
		if i >= len(b) {
			return i, errShape
		}
		return i + 1, nil
	case '"':
		_, end, err := quoted(b, i)
		return end, err
	}
	end := i
	for end < len(b) && strings.IndexByte(" \t\r\n,]}/", b[end]) < 0 {
		end++
	}
	if !json.Valid(b[i:end]) {
		return i, errShape
	}
	return end, nil
}

func readObject(b []byte, i int) (object, error) {
	o := object{open: i}
	if i >= len(b) || b[i] != '{' {
		return o, errShape
	}
	for i = skip(b, i+1); i < len(b) && b[i] != '}'; {
		m := member{from: i}
		var err error
		if m.key, i, err = quoted(b, i); err != nil {
			return o, err
		}
		if i = skip(b, i); i >= len(b) || b[i] != ':' {
			return o, errShape
		}
		m.val = skip(b, i+1)
		if m.end, err = value(b, m.val); err != nil {
			return o, err
		}
		if i = skip(b, m.end); i < len(b) && b[i] == ',' {
			m.comma = i + 1
			i = skip(b, i+1)
		} else if i >= len(b) || b[i] != '}' {
			return o, errShape
		}
		o.members = append(o.members, m)
	}
	if i >= len(b) {
		return o, errShape
	}
	o.close = i
	return o, nil
}

// find gives the last member of a name, which is the one that counts.
func (o object) find(key string) *member {
	for i := len(o.members) - 1; i >= 0; i-- {
		if o.members[i].key == key {
			return &o.members[i]
		}
	}
	return nil
}

var bom = []byte("\ufeff")

func root(b []byte) (object, error) {
	start := 0
	if bytes.HasPrefix(b, bom) {
		start = len(bom)
	}
	o, err := readObject(b, skip(b, start))
	if err == nil && skip(b, o.close+1) != len(b) {
		err = errShape
	}
	return o, err
}

// getJSON returns the entry name in the object group, or nil.
func getJSON(b []byte, group, name string) (json.RawMessage, error) {
	if blank(b) {
		return nil, nil
	}
	o, err := root(b)
	if err != nil {
		return nil, err
	}
	in, rest, _, err := down(b, o, group)
	if err != nil || len(rest) > 0 {
		return nil, err
	}
	e := in.find(name)
	if e == nil {
		return nil, nil
	}
	v, err := plainJSON(b[e.val:e.end])
	if err != nil {
		return nil, err
	}
	return v, nil
}

// down goes into the objects that group names, such as "mcp/servers". What is
// not there it returns in rest. If null stands there, null is the member.
func down(b []byte, o object, group string) (in object, rest []string, null *member, err error) {
	rest = strings.Split(group, "/")
	for len(rest) > 0 {
		g := o.find(rest[0])
		if g == nil {
			return o, rest, nil, nil
		}
		if string(b[g.val:g.end]) == "null" {
			return o, rest, g, nil
		}
		if o, err = readObject(b, g.val); err != nil {
			return o, rest, nil, err
		}
		rest = rest[1:]
	}
	return o, nil, nil, nil
}

func blank(b []byte) bool { return len(bytes.TrimSpace(bytes.TrimPrefix(b, bom))) == 0 }

// lineOf returns the blanks in front of i when nothing else is on its line.
func lineOf(b []byte, i int) (string, bool) {
	n := bytes.LastIndexByte(b[:i], '\n') + 1
	s := string(b[n:i])
	return s, n > 0 && strings.Trim(s, " \t") == ""
}

// putJSON writes an entry into the object group and makes what is not there.
func putJSON(b []byte, group, name string, entry any) ([]byte, error) {
	if blank(b) {
		b = []byte("{}\n")
	}
	o, err := root(b)
	if err != nil {
		return nil, err
	}
	nl, unit := "\n", "  "
	if bytes.Contains(b, []byte("\r\n")) {
		nl = "\r\n"
	}
	if len(o.members) > 0 {
		if in, ok := lineOf(b, o.members[0].from); ok && in != "" {
			unit = in
		}
	}
	text := func(v any, depth int) string {
		var out bytes.Buffer
		e := json.NewEncoder(&out)
		e.SetEscapeHTML(false)
		e.SetIndent(strings.Repeat(unit, depth), unit)
		e.Encode(v)
		return strings.ReplaceAll(strings.TrimSpace(out.String()), "\n", nl)
	}
	in, rest, null, err := down(b, o, group)
	if err != nil {
		return nil, err
	}
	deep := strings.Count(group, "/") + 1 - len(rest) // how far down in is
	var out []byte
	if len(rest) > 0 {
		v := map[string]any{name: entry}
		for _, g := range slices.Backward(rest[1:]) {
			v = map[string]any{g: v}
		}
		if null != nil {
			out = slices.Concat(b[:null.val], []byte(text(v, deep+1)), b[null.end:])
		} else {
			out = add(b, in, rest[0], text(v, deep+1), strings.Repeat(unit, deep+1), strings.Repeat(unit, deep), nl)
		}
	} else if e := in.find(name); e != nil {
		out = slices.Concat(b[:e.val], []byte(text(entry, deep+1)), b[e.end:])
	} else {
		out = add(b, in, name, text(entry, deep+1), strings.Repeat(unit, deep+1), strings.Repeat(unit, deep), nl)
	}
	return out, sameBut(b, out, group, name)
}

// add puts a member behind the last one.
func add(b []byte, o object, key, val, indent, outer, nl string) []byte {
	k, _ := json.Marshal(key)
	line := nl + indent + string(k) + ": " + val
	if len(o.members) == 0 {
		rest := b[o.open+1 : o.close] // blanks or a comment
		if strings.TrimSpace(string(rest)) == "" {
			rest = nil
		}
		return slices.Concat(b[:o.open+1], bytes.TrimRight(rest, " \t\r\n"), []byte(line+nl+outer), b[o.close:])
	}
	last := o.members[len(o.members)-1]
	if in, ok := lineOf(b, last.from); ok {
		line = nl + in + string(k) + ": " + val
	}
	if last.comma > 0 {
		return slices.Concat(b[:last.comma], []byte(line+","), b[last.comma:])
	}
	return slices.Concat(b[:last.end], []byte(","+line), b[last.end:])
}

// cutJSON takes the entry out again.
func cutJSON(b []byte, group, name string) ([]byte, error) {
	o, err := root(b)
	if err != nil {
		return nil, err
	}
	out := b
	for {
		in, rest, _, err := down(out, o, group)
		if err != nil {
			return nil, err
		}
		if len(rest) > 0 {
			return out, nil
		}
		i := slices.IndexFunc(in.members, func(m member) bool { return m.key == name })
		if i < 0 {
			return out, sameBut(b, out, group, name)
		}
		m := in.members[i]
		from, to := m.from, m.end
		switch {
		case m.comma > 0:
			to = m.comma
		case i > 0 && in.members[i-1].comma > 0: // the last one: the comma in front goes
			p := in.members[i-1]
			between := out[p.comma:m.from] // a comment may stand there
			out = slices.Concat(out[:p.comma-1], bytes.TrimRight(between, " \t\r\n"), out[m.end:])
			if o, err = root(out); err != nil {
				return nil, err
			}
			continue
		}
		if _, alone := lineOf(out, from); alone { // the whole line goes
			from = bytes.LastIndexByte(out[:from], '\n')
			if from > 0 && out[from-1] == '\r' {
				from--
			}
		}
		if len(in.members) == 1 && strings.TrimSpace(string(out[in.open+1:from])) == "" && strings.TrimSpace(string(out[to:in.close])) == "" {
			from, to = in.open+1, in.close
		}
		out = slices.Concat(out[:from], out[to:])
		if o, err = root(out); err != nil {
			return nil, err
		}
	}
}

// plainJSON drops comments and commas that end a list.
func plainJSON(b []byte) (json.RawMessage, error) {
	b = bytes.TrimPrefix(b, bom)
	var out []byte
	for i := 0; ; {
		i = skip(b, i)
		if i >= len(b) {
			break
		}
		switch b[i] {
		case '"':
			_, end, err := quoted(b, i)
			if err != nil {
				return nil, err
			}
			out = append(out, b[i:end]...)
			i = end
		case ',':
			if j := skip(b, i+1); j < len(b) && b[j] != '}' && b[j] != ']' {
				out = append(out, ',')
			}
			i++
		default:
			out = append(out, b[i])
			i++
		}
	}
	if !json.Valid(out) {
		return nil, errShape
	}
	return out, nil
}

// sameBut makes sure that nothing but one entry differs between two texts.
func sameBut(was, now []byte, group, name string) error {
	read := func(b []byte) (map[string]any, error) {
		p, err := plainJSON(b)
		if err != nil {
			return nil, err
		}
		d := json.NewDecoder(bytes.NewReader(p))
		d.UseNumber()
		var v map[string]any
		if err := d.Decode(&v); err != nil {
			return nil, err
		}
		drop(v, append(strings.Split(group, "/"), name))
		return v, nil
	}
	a, err := read(was)
	if err != nil {
		return err
	}
	b, err := read(now)
	if err != nil {
		return fmt.Errorf("the changed file would not be right: %w", err)
	}
	if !reflect.DeepEqual(a, b) {
		return errors.New("something else would have changed")
	}
	return nil
}

// drop takes what path names out of v, and the objects that are empty then.
func drop(v map[string]any, path []string) {
	if g, ok := v[path[0]].(map[string]any); ok && len(path) > 1 {
		if drop(g, path[1:]); len(g) > 0 {
			return
		}
	} else if len(path) > 1 && v[path[0]] != nil {
		return
	}
	delete(v, path[0])
}
