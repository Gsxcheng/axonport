package review

import (
	"slices"
	"strings"
)

// findNames finds what the script's own names hold, for names whose every use
// can be seen: a known text, a number of a loop, or a word from a written list.
func (s *scan) findNames() {
	bad, badNum, badWord := map[string]bool{}, map[string]bool{}, map[string]bool{}
	type def struct {
		name  string
		value int
	}
	var defs []def
	seen := map[string]bool{}
	lists := map[string]bool{} // names of written lists of plain words
	type loop struct{ first, in, end int }
	var loops []loop
	for i := 0; i < len(s.t); {
		// One statement: up to the end of the line or a semicolon.
		end, depth, last := i, 0, -1
		for ; end < len(s.t) && s.t[end].kind != newline && !s.is(end, ";"); end++ {
			if t := s.t[end]; t.kind == op {
				switch {
				case strings.Contains("([{", t.s):
					depth++
				case strings.Contains(")]}", t.s):
					depth--
				case depth == 0 && t.s != "==" && t.s != "!=" && t.s != "<=" && t.s != ">=" && strings.HasSuffix(t.s, "="):
					last = end
				}
			}
		}
		if s.at(i).kind == name && last == i+1 && s.is(last, "=") {
			n := s.t[i].s
			if seen[n] {
				bad[n] = true
			}
			seen[n], badNum[n], badWord[n] = true, true, true
			defs = append(defs, def{n, i + 2})
			last = -1
			i++ // its own name is no second value
		}
		all := false // every name in it may get a value
		switch s.at(i).s {
		case "def", "class", "async", "global", "nonlocal", "del", "case", "type", "import", "from":
			all = s.at(i).kind == name
		}
		lambda, target := false, -1
		for j := i; j < end; j++ {
			t := s.t[j]
			if t.kind != name {
				lambda = lambda && !(t.kind == op && t.s == ":")
				continue
			}
			switch {
			case t.s == "for":
				target = j + 1
			case t.s == "in" && target >= 0:
				loops = append(loops, loop{target, j, end})
				target = -1
			case t.s == "lambda":
				lambda = true
			case target >= 0:
				bad[t.s] = true // what it can be instead comes from loops
			case all || lambda || j < last || s.is(j-1, "as") || s.is(j+1, ":=") || j == i && s.is(j+1, ":"):
				bad[t.s], badWord[t.s] = true, true
				if !(j == i && last == i+1 && !s.is(last, "=")) { // n += 1 stays a number
					badNum[t.s] = true
				}
			}
		}
		i = end + 1
	}
	for _, d := range defs {
		if bad[d.name] {
			continue
		}
		if v := s.known(d.value); v.next >= 0 && v.whole && (s.at(v.next).kind == newline || s.is(v.next, ";")) {
			s.consts[d.name] = v.v
		}
		if n := s.closing(d.value); n >= 0 && (s.at(n).kind == newline || s.is(n, ";")) && s.plainList(d.value, n) && s.onlyRead(d.name, d.value-2) {
			lists[d.name] = true
		}
		if s.is(d.value, "bpy") && s.is(d.value+2, "context") && s.is(d.value+4, "preferences") && s.at(d.value+5).kind == newline {
			s.prefs[d.name] = true
		}
	}
	for _, l := range loops {
		var names []string
		for j := l.first; j < l.in; j++ {
			if s.t[j].kind == name {
				names = append(names, s.t[j].s)
			}
		}
		from := l.in + 1
		count := s.is(from, "range") && s.is(from+1, "(")
		numbered := s.is(from, "enumerate") && s.is(from+1, "(")
		if numbered {
			from += 2
		}
		plain := lists[s.at(from).s] && s.at(from).kind == name
		if n := s.closing(from); n >= 0 && s.at(from).kind == op {
			plain = s.plainList(from, n)
		}
		for k, n := range names {
			if !(count || numbered && k == 0) {
				badNum[n] = true
			}
			if !plain && !(count || numbered && k == 0) {
				badWord[n] = true
			}
		}
		for _, n := range names {
			s.nums[n], s.words[n] = true, true
		}
	}
	for n := range badNum {
		delete(s.nums, n)
	}
	for n := range badWord {
		delete(s.words, n)
	}
}

// plainList says whether the brackets from i to just before end hold no text
// but plain words, and nothing whose text cannot be seen.
func (s *scan) plainList(i, end int) bool {
	if t := s.at(i); t.kind != op || !strings.Contains("([{", t.s) {
		return false
	}
	for _, t := range s.t[i:end] {
		switch {
		case t.kind == text && (t.opaque || !plainWord.MatchString(t.s) || runnable[strings.ToLower(t.s[strings.LastIndex(t.s, ".")+1:])]):
			return false
		case t.kind == name && t.s != "True" && t.s != "False" && t.s != "None" && t.s != "math" && t.s != "pi" && t.s != "radians" && t.s != "Vector":
			return false
		}
	}
	return true
}

// onlyRead says whether a list keeps what it was given at token def.
func (s *scan) onlyRead(n string, def int) bool {
	for i, t := range s.t {
		if t.kind != name || t.s != n || i == def || s.is(i-1, ".") {
			continue
		}
		switch {
		case s.is(i-1, "in"), s.is(i-1, "(") && s.is(i+1, ")") && (s.is(i-2, "len") || s.is(i-2, "enumerate") || s.is(i-2, "sorted")):
			if s.is(i+1, ".") && !(s.is(i+2, "items") || s.is(i+2, "keys") || s.is(i+2, "values")) {
				return false
			}
		case s.is(i+1, "["):
			if c := s.closing(i + 1); c < 0 || s.at(c).kind == op && strings.HasSuffix(s.at(c).s, "=") && !s.is(c, "==") || s.is(i-1, "del") {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// value is what is known of a text that the script puts together.
type value struct {
	v     string // all of it, or what comes before the first unknown part
	whole bool
	plain bool   // the unknown parts are numbers or plain words, so they lead nowhere else
	end   string // the known text after the last unknown part
	next  int    // where the expression ends; -1 if it is not one of those that are read
}

var nothing = value{next: -1}

func (a value) then(b value) value {
	switch {
	case a.whole:
		return value{a.v + b.v, b.whole, b.plain, b.end, b.next}
	case b.whole:
		a.plain = a.plain && !strings.ContainsAny(b.v, `/\:`) && !strings.Contains(b.v, "..")
		a.end += b.v
	default:
		a.plain = a.plain && b.plain && !strings.ContainsAny(b.v, `/\:`) && !strings.Contains(b.v, "..")
		a.end = b.end
	}
	a.next = b.next
	return a
}

// known works a text out from literals, names that hold one, + and
// os.path.join.
func (s *scan) known(i int) value {
	v := s.term(i)
	for v.next >= 0 && s.is(v.next, "+") {
		w := s.term(v.next + 1)
		if w.next < 0 {
			w = value{next: s.skipTo(v.next + 1)}
		}
		v = v.then(w)
	}
	return v
}

func (s *scan) term(i int) value {
	t := s.at(i)
	switch {
	case t.kind == text && t.dark:
		return nothing
	case t.kind == text:
		// The unknown places of an f-string follow it, each in braces.
		out := value{whole: true, plain: true, next: i + 1}
		for k, part := range strings.Split(t.s, "\x00") {
			if k > 0 {
				end := s.closing(out.next)
				if end < 0 {
					return nothing
				}
				p := value{next: end}
				if c, ok := s.consts[s.at(out.next+1).s]; ok && s.at(out.next+1).kind == name && s.is(out.next+2, "}") && s.at(out.next).spec == "" {
					p.v, p.whole, p.plain = c, true, true
				} else {
					p.plain = numSpec.MatchString(s.at(out.next).spec) || s.plainPart(out.next+1, end-1)
				}
				out = out.then(p)
			}
			out = out.then(value{v: part, whole: true, plain: true, next: out.next})
		}
		if s.at(out.next).kind == text {
			return value{v: out.v, next: s.skipTo(out.next)}
		}
		return out
	case t.kind != name:
	case s.is(i, "os") && s.is(i+1, ".") && s.is(i+2, "path") && s.is(i+3, ".") && s.is(i+4, "join") && s.is(i+5, "("):
		return s.join(i + 5)
	case s.is(i+1, ".") || s.is(i+1, "["):
		if end := s.closing(i + 5); s.is(i, "bpy") && s.is(i+2, "path") && s.is(i+4, "clean_name") && s.is(i+5, "(") && end >= 0 {
			return value{plain: true, next: end}
		}
	case t.s == "str" && s.is(i+1, "("):
		if end := s.closing(i + 1); end >= 0 {
			return value{plain: s.plainPart(i+2, end-1), next: end}
		}
	case s.words[t.s] || s.nums[t.s]:
		return value{plain: true, next: i + 1}
	default:
		if c, ok := s.consts[t.s]; ok {
			return value{v: c, whole: true, plain: true, next: i + 1}
		}
	}
	return nothing
}

func (s *scan) join(open int) value {
	out := value{whole: true, plain: true, next: open}
	for first := true; ; first = false {
		w := s.known(out.next + 1)
		if w.next < 0 {
			w = value{next: s.skipTo(out.next + 1)}
		}
		switch {
		case first:
			out = w
		case strings.ContainsAny(w.v, ":") || strings.HasPrefix(w.v, "/") || strings.HasPrefix(w.v, `\`):
			return nothing // this drops what stands before it
		case w.v == "" && !w.whole && !w.plain:
			out.whole, out.plain, out.next = false, false, w.next
		default:
			if out.whole {
				out.v = strings.TrimRight(out.v, `/\`)
			}
			out = out.then(value{v: "/", whole: true, plain: true, next: out.next}).then(w)
		}
		if s.is(out.next, ",") && s.is(out.next+1, ")") {
			out.next++
		}
		if s.is(out.next, ")") {
			out.next++
			return out
		}
		if !s.is(out.next, ",") {
			return nothing
		}
	}
}

// plainPart says whether the tokens from i to end can only make a number or a
// plain word.
func (s *scan) plainPart(i, end int) bool {
	if i >= end {
		return false
	}
	if end == i+1 && s.at(i).kind == name {
		return s.words[s.at(i).s] || s.nums[s.at(i).s]
	}
	if s.is(i, "bpy") && s.is(i+2, "path") && s.is(i+4, "clean_name") && s.closing(i+5) == end {
		return true
	}
	for _, t := range s.t[i:end] {
		if !(t.kind == number || t.kind == name && s.nums[t.s] || t.kind == op && strings.Contains("+-*//%()", t.s)) {
			return false
		}
	}
	return true
}

// skipTo finds the end of an argument or a statement.
func (s *scan) skipTo(i int) int {
	depth := 0
	for ; i < len(s.t); i++ {
		t := s.t[i]
		if t.kind == newline {
			return i
		}
		if t.kind != op {
			continue
		}
		switch {
		case strings.Contains("([{", t.s):
			depth++
		case strings.Contains(")]}", t.s):
			if depth == 0 {
				return i
			}
			depth--
		case depth == 0 && (t.s == "," || t.s == ";"):
			return i
		}
	}
	return i
}

// closing finds what follows the bracket that opens at i.
func (s *scan) closing(i int) int {
	if t := s.at(i); t.kind != op || !strings.Contains("([{", t.s) {
		return -1
	}
	depth := 0
	for ; i < len(s.t); i++ {
		if t := s.t[i]; t.kind == op && strings.Contains("([{", t.s) {
			depth++
		} else if t.kind == op && strings.Contains(")]}", t.s) {
			if depth--; depth == 0 {
				return i + 1
			}
		}
	}
	return -1
}

// path reads the expression that starts at i as a path.
func (s *scan) path(i int) (value, bool) {
	if i < 0 {
		return nothing, false
	}
	v := s.known(i)
	if v.next < 0 || v.v == "" || !(s.is(v.next, ",") || s.is(v.next, ")") || s.is(v.next, ";") || s.at(v.next).kind == newline) {
		return nothing, false
	}
	return v, true
}

// remove judges a file that will be deleted. Only one that came from here may go
// without a question.
func (s *scan) remove(i, line int) {
	v, ok := s.path(i)
	if ok && v.whole {
		if spot := s.disk.Look(v.v, v.v, "", false, false); spot.State != Free || !spot.Own {
			s.each(Deletes, shown(v), line, "会删除文件："+shown(v), "it deletes a file: "+shown(v))
			return
		}
	}
	s.write(i, line, false)
}

// write judges a path that will be written, and says whether where it leads is
// known.
func (s *scan) write(i, line int, folder bool) bool {
	v, ok := s.path(i)
	if !ok || !v.whole && !v.plain {
		s.unknownPath(line)
		return false
	}
	more := !v.whole || !folder && !fileEnd.MatchString(v.v)
	name := v.v
	if !v.whole {
		name += "0" + v.end // any number or word will do to see what kind of file it is
	}
	spot := s.disk.Look(v.v, name, v.end, more, folder)
	switch spot.State {
	case Strange:
		s.each(Places, shown(v), line, "会写到一个特别的位置："+shown(v), "it writes to a special place: "+shown(v))
		return false
	case Runs:
		s.each(Program, shown(v), line, "会写出一个能运行的文件："+shown(v), "it writes a file that can be run: "+shown(v))
		return false
	case Taken:
		s.each(Overwrites, shown(v), line, "会覆盖已经有的文件："+shown(v), "it overwrites a file that is already there: "+shown(v))
		return false
	}
	s.writeIn(spot.Dir, shown(v), line)
	if !folder {
		s.writes = append(s.writes, Write{v.v, v.end, more})
	}
	return true
}

// writeIn notes that a file goes to a folder. Several files are one finding.
func (s *scan) writeIn(dir, file string, line int) {
	s.say("write:"+dir, line, "会在 "+dir+" 里写文件", "it writes files in "+dir)
	i := slices.IndexFunc(s.found, func(f Finding) bool { return f.Kind == "write:"+dir })
	name := file[strings.LastIndexAny(file, `/\`)+1:]
	if name != "" && !slices.Contains(s.found[i].Files, name) {
		s.found[i].Files = append(s.found[i].Files, name)
	}
}

// fill judges a folder that files with names of their own will go to.
func (s *scan) fill(i, line int) {
	v, ok := s.path(i)
	if !ok || !v.whole {
		s.unknownPath(line)
		return
	}
	v.v = strings.TrimRight(v.v, `/\`) + "/"
	if spot := s.disk.Look(v.v, v.v+"0", "", true, false); spot.State == Free {
		s.writeIn(spot.Dir, "", line)
		s.writes = append(s.writes, Write{v.v, "", true})
		return
	}
	s.each(Unsure, "", line, "会往已经有文件的位置写："+shown(v), "it writes to a place that has files already: "+shown(v))
}

func shown(v value) string {
	if v.whole {
		return v.v
	}
	return v.v + "…" + v.end
}

// read judges a path that is only read.
func (s *scan) read(i, line int) {
	v, ok := s.path(i)
	if !ok {
		s.each(Reads, "", line, "会读取文件，但看不出是哪个", "it reads files, and which cannot be told")
		return
	}
	dir := s.disk.Dir(v.v)
	if dir == "" {
		s.each(Places, shown(v), line, "会读取一个特别的位置："+shown(v), "it reads from a special place: "+shown(v))
		return
	}
	s.say("read:"+dir, line, "会读取 "+dir+" 里的文件", "it reads files in "+dir)
}

// args finds the keyword arguments of the call whose "(" is at i, and the first
// positional one. odd means that the arguments are not all written out.
func (s *scan) args(i int) (first int, kw map[string]int, odd bool) {
	first, kw = -1, map[string]int{}
	depth, fresh := 0, true
	for j := i; j < len(s.t); j++ {
		t := s.t[j]
		if depth == 1 && fresh && !(t.kind == op && t.s == ")") {
			switch {
			case t.kind == name && s.is(j+1, "="):
				kw[t.s] = j + 2
			case t.kind == op && (t.s == "*" || t.s == "**"):
				odd = true
			case first < 0:
				first = j
			}
		}
		fresh = false
		if t.kind == op && strings.Contains("([{", t.s) {
			depth++
			fresh = j == i
			continue
		}
		if t.kind == op && strings.Contains(")]}", t.s) {
			if depth--; depth <= 0 {
				return
			}
			continue
		}
		fresh = depth == 1 && t.kind == op && t.s == ","
	}
	return first, kw, true
}

// arg finds the n-th positional argument, or -1.
func (s *scan) arg(open, n int) int {
	i := open + 1
	for ; n > 0; n-- {
		if i = s.skipTo(i); !s.is(i, ",") {
			return -1
		}
		i++
	}
	return i
}

// outputs notes where images and renders go, which is set before they are saved.
func (s *scan) outputs(i int) {
	t := s.at(i)
	if t.kind != name || !pathSet[t.s] || !s.is(i-1, ".") {
		return
	}
	if !s.is(i+1, "=") {
		if n := s.at(i + 1); n.kind == op && strings.HasSuffix(n.s, "=") && n.s != "==" && n.s != "!=" {
			s.each(Unsure, "", t.line, "改了输出位置，但看不出改到哪里", "it changes where output goes, and where cannot be told")
		}
		return
	}
	if t.s != "filepath" && t.s != "filepath_raw" {
		s.fill(i+2, t.line)
	} else if s.write(i+2, t.line, false) {
		if s.is(i-2, "render") && s.render == 0 {
			s.render = i
		}
		s.saved[i-2] = true
	}
}

func (s *scan) open(i int) {
	line := s.t[i].line
	first, kw, odd := s.args(i + 1)
	if f, ok := kw["file"]; ok {
		first = f
	}
	if !s.is(i+1, "(") || first < 0 || odd || kw["opener"] != 0 {
		s.each(Opens, "", line, "会打开文件，但看不出是哪个", "it opens a file, and which cannot be told")
		return
	}
	// The mode is the second argument; anything but a plain reading one writes.
	mode := token{kind: text, s: "r"}
	if m := s.arg(i+1, 1); m >= 0 && !s.is(m, ")") && !s.is(m+1, "=") {
		mode = s.at(m)
	}
	if m, ok := kw["mode"]; ok {
		mode = s.at(m)
	}
	if _, ok := s.path(first); !ok && mode.kind == text && !mode.opaque && strings.Trim(mode.s, "bt") == "x" {
		s.each(Adds, "", line, "会新建一个文件，但看不出放在哪里", "it makes a new file, and where cannot be told") // x never writes over one
		return
	}
	if mode.kind != text || mode.opaque || strings.Trim(mode.s, "rbt") != "" {
		s.write(first, line, false)
		return
	}
	s.read(first, line)
}

func (s *scan) save(i int, called bool) {
	line := s.t[i].line
	if !called {
		if !s.is(i+1, "=") {
			s.unknownPath(line)
		}
		return
	}
	first, kw, odd := s.args(i + 1)
	at := first
	if f, ok := kw["filepath"]; ok {
		at = f
	}
	switch {
	case odd:
		s.unknownPath(line)
	case at >= 0:
		s.write(at, line, false)
	case !s.placed(i - 2):
		s.unknownPath(line)
	}
}

// placed says whether the thing named at i was last given a filepath that may
// be written.
func (s *scan) placed(i int) bool {
	if s.at(i).kind != name || s.is(i-1, ".") {
		return false
	}
	for j := i - 1; j >= 0; j-- {
		if s.t[j].kind != name || s.t[j].s != s.t[i].s || s.is(j-1, ".") {
			continue
		}
		if s.saved[j] {
			return true
		}
		if !s.is(j+1, ".") {
			return false // it may have become something else
		}
	}
	return false
}

func (s *scan) load(i int, called bool) {
	line := s.t[i].line
	if s.is(i-1, ".") && s.is(i-2, "json") {
		return // from a file that open has already been asked about
	}
	first, kw, odd := s.args(i + 1)
	if f, ok := kw["filepath"]; ok {
		first = f
	}
	if _, ok := s.path(first); !ok && called && !odd && (s.is(i-2, "images") || s.is(i-2, "movieclips") || s.is(i-2, "sounds") || s.is(i-2, "fonts")) {
		s.say("media", line, "会把图片或素材读进 Blender，但看不出是哪个", "it loads a picture or the like into Blender, and which cannot be told")
		return
	}
	if !called || first < 0 || odd {
		s.each(Reads, "", line, "会读取文件，但看不出是哪个", "it reads files, and which cannot be told")
		return
	}
	if j, ok := kw["allow_pickle"]; ok && !s.is(j, "False") {
		s.each(Hidden, "", line, "会运行藏起来或另外生成的代码：pickle", "it can run hidden or generated code: pickle")
	}
	s.read(first, line)
}

// Covers says whether allowing the kind known for good also allows kind.
func Covers(known, kind string) bool {
	if known == kind {
		return true
	}
	a, dir, ok := strings.Cut(known, ":")
	b, at, ok2 := strings.Cut(kind, ":")
	if !ok || !ok2 || !(a == b || a == "write" && b == "read") || a != "write" && a != "read" {
		return false
	}
	return under(Key(at), Key(dir)) && Key(dir) != ""
}

// Allowed drops the findings that the user has allowed for good.
func Allowed(found []Finding, known []string) (left []Finding) {
	for _, f := range found {
		if f.Kind == once || !slices.ContainsFunc(known, func(k string) bool { return Covers(k, f.Kind) }) {
			left = append(left, f)
		}
	}
	return left
}
