// Package review reads code before a person has to. Its fixed rules save the
// user from windows for plain work in the open scene, and say in plain words
// what else a script does. They are not a sandbox: Python can be written to get
// round any reading of its text. Whatever they are not sure about goes to the
// user.
package review

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// Finding is one thing in a script that is more than plain work in the scene.
type Finding struct {
	// Kind names it, so that the user can allow it for good; see Label. It is
	// empty for what has to be asked about each time.
	Kind   string
	Zh, En string
	Line   int
	Files  []string // the names that are written, where they are known
	Act    Act      // what it comes to for the user
	What   string   // the file, site or name that it is about
}

// Brief says it without the line.
func (f Finding) Brief() map[string]string {
	zh, en := f.Zh, f.En
	if n := len(f.Files); n > 0 {
		some := strings.Join(f.Files[:min(n, 3)], "、")
		zh, en = zh+"："+some, en+": "+strings.Join(f.Files[:min(n, 3)], ", ")
		if n > 3 {
			zh, en = fmt.Sprintf("%s 等 %d 个", zh, n), fmt.Sprintf("%s and %d more", en, n-3)
		}
	}
	return map[string]string{"zh": zh, "en": en}
}

func (f Finding) Text() map[string]string {
	t := f.Brief()
	if f.Line > 0 {
		t["zh"], t["en"] = fmt.Sprintf("第 %d 行：%s", f.Line, t["zh"]), fmt.Sprintf("Line %d: %s", f.Line, t["en"])
	}
	return t
}

// Result is what the rules make of a script. It may simply run when there are
// no findings.
type Result struct {
	Findings []Finding
	Writes   []Write
	Long     []Act // plain work that takes long and keeps Blender busy
}

// Write is a file that the script writes and that may be written. With More,
// Path is only the beginning and End the end of the names of one or more files.
type Write struct {
	Path, End string
	More      bool
}

// Label says what is allowed from then on when the user allows a kind for good.
func Label(kind string) map[string]string {
	k, what, _ := strings.Cut(kind, ":")
	say := func(zh, en string) map[string]string {
		return map[string]string{"zh": strings.ReplaceAll(zh, "%", what), "en": strings.ReplaceAll(en, "%", what)}
	}
	switch k {
	case "write":
		return say("在 % 里新建文件（原有的文件仍然每次都问）", "make new files in % (files that are already there are still asked about)")
	case "read":
		return say("读取 % 里的文件", "read files in %")
	case "media":
		return say("把图片、视频、声音和字体读进 Blender，不管在哪个文件夹", "load pictures, video, sound and fonts into Blender from any folder")
	case "net":
		return say("联网访问 %，收发数据都算", "reach %, to fetch and to send")
	case "mod":
		return say("使用 Python 模块 %", "use the Python module %")
	case "op":
		return say("使用 Blender 操作 %", "use the Blender operator %")
	case "use":
		return say("使用 %", "use %")
	case "decode":
		return say("解开编码或压缩过的数据", "decode or unpack data")
	case "later":
		return say("留下在 Blender 里稍后自己运行的代码", "leave code that runs later inside Blender")
	case "loop":
		return say("使用可能停不下来的循环", "use loops that may never end")
	case "arg":
		return say("带上参数 %，不管内容是什么", "use the argument %, whatever it says")
	case "install":
		return say("用 % 下载、安装东西", "download and install things with %")
	case "call":
		return say("这个工具的所有调用，不管参数是什么", "every call of this tool, whatever its arguments")
	}
	return say("%", "%")
}

func set(s string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(s) {
		m[w] = true
	}
	return m
}

var (
	modules = set(`bpy bmesh mathutils mathutils.noise mathutils.geometry mathutils.bvhtree mathutils.kdtree mathutils.interpolate
		math cmath random json re itertools functools collections collections.abc colorsys time datetime statistics copy
		textwrap typing enum contextlib numpy traceback pprint os os.path sys io glob gc hashlib struct operator string
		dataclasses fractions decimal heapq bisect array warnings __future__ csv bpy_extras bpy_extras.object_utils
		bpy_extras.view3d_utils bpy_extras.mesh_utils bpy_extras.anim_utils bpy_extras.bmesh_utils bpy_extras.node_shader_utils`)
	// Modules whose names may all come in at once.
	starred = set(`math cmath colorsys itertools functools random statistics mathutils mathutils.noise mathutils.geometry bmesh typing`)

	// These words are looked for behind a dot and in imports, except for those
	// in builtin, which work on their own.
	programs = set(`subprocess popen Popen system startfile spawnl spawnle spawnlp spawnv spawnve spawnvp spawnvpe execl execle
		execlp execlpe execv execve execvp execvpe fork posix_spawn ctypes winreg multiprocessing pty WinExec
		ShellExecute win32api win32com win32process win32gui CreateObject cdll windll signal check_output check_call
		play_rendered_anim external_edit path_open doc_view doc_view_manual`)
	installs = set(`pip ensurepip venv addon_install addon_enable addon_disable extensions package_install package_install_files
		repo_sync_all setuptools install_opener addon_utils script_directories use_online_access`)
	// Of these, only the first set can be told by the address.
	fetching = set(`urllib requests httpx urlopen request`)
	network  = set(`socket socketserver urllib2 urllib3 http aiohttp ftplib smtplib imaplib poplib telnetlib urlretrieve
		xmlrpc websocket websockets paramiko webbrowser ssl url_open url_open_preset asyncio`)
	secrets = set(`environ environb getenv keyring getpass sqlite3 CryptUnprotectData win32crypt browser_cookie3 netrc`)
	hiding  = set(`exec eval compile __import__ importlib runpy imp marshal pickle dill shelve zipimport __builtins__ builtins
		__loader__ __spec__ __globals__ __subclasses__ __bases__ __mro__ __code__ __closure__ __getattribute__ f_globals
		f_locals f_back gi_frame tb_frame modules execute_preset as_module python_file_run run_script driver_namespace
		use_module register_module execfile load_scripts globals locals vars attrgetter methodcaller`)
	decoding = set(`base64 b64decode binascii unhexlify fromhex codecs zlib gzip bz2 lzma`)
	later    = set(`handlers timers`)
	// Files changed or removed other than by the ways that are read below.
	files = set(`shutil rmtree copyfile copyfileobj copytree copy2 rmdir removedirs unlink rename renames replace_file truncate
		symlink symlink_to link_to hardlink_to chmod chown write_text write_bytes send2trash tempfile fileinput mmap touch
		memmap DataSource f2py FileIO open_code zipfile tarfile extractall`)

	// Names that are not known to be harmless.
	unclear = set(`breakpoint quit_blender memoryview make_dataclass get_type_hints ForwardRef weakref get_objects get_referrers inspect threading
		libraries texts msgbus unpack register_class bpy_types cache_directory user_resource script_paths resource_path distutils ctypeslib
		fromfile loadtxt genfromtxt dump_traceback lib_relocate lib_reload
		site pathlib linecache tokenize pdb trace logging compat testing`)
	builtin = set(`exec eval compile __import__ __builtins__ __loader__ __spec__ getattr setattr delattr globals locals vars
		breakpoint memoryview use_scripts use_scripts_auto_execute`)
	dunder = set(`__name__ __doc__ __file__ __version__ __len__`)

	opsPass = set(`object mesh curve curves armature pose material transform view3d node uv collection anim action nla constraint
		sculpt paint particle rigidbody outliner screen lattice surface font mball grease_pencil gpencil geometry camera light
		world texture scene marker graph dopesheet ed render wm image export_scene import_scene import_curve ptcache`)
	// Operators that take a literal path as "filepath" and write or read it.
	writers = set(`save_as_mainfile obj_export stl_export ply_export usd_export alembic_export gltf fbx save_as save_render`)
	readers = set(`obj_import stl_import ply_import gltf fbx svg`)
	pathArg = []string{"filepath", "directory", "filename", "files", "save_mode", "external"}
	wmPass  = set(`save_as_mainfile obj_export stl_export ply_export usd_export alembic_export obj_import stl_import ply_import redraw_timer`)
	osPath  = set(`join basename dirname splitext exists isfile isdir normpath abspath getsize getmtime isabs relpath sep split`)
	osSafe  = set(`sep linesep getcwd fspath cpu_count getpid name`)
	osLists = set(`listdir walk stat scandir`)
	dumps   = set(`dump tofile savetxt savez savez_compressed`)
	pathSet = set(`filepath filepath_raw base_path directory bake_directory simulation_bake_directory`)
	sysPass = set(`stdout stderr version version_info argv maxsize float_info platform getsizeof byteorder path getrecursionlimit`)
	appPass = set(`version version_string version_cycle background build_date binary_path tempdir`)
	utilsOK = set(`units flip_name escape_identifier`)

	saves     = regexp.MustCompile(`screenshot|save|export|write|mixdown|unpack|clean_up_files`)
	badString = regexp.MustCompile(`(?i)\.ssh|id_rsa|id_ed25519|\.aws|\.gnupg|\.env\b|login data|local state|[\\/]cookies|appdata|[\\/]startup|credential|[\\/]wallet|keychain|secrets?\.json|token\.txt|[\\/]windows[\\/]|system32|powershell|cmd\.exe|rundll32|/etc/|/bin/sh`)
	secretID  = regexp.MustCompile(`(?i)passw|secret|api_?key|access_?token|auth_?token|credential`)
	encoded   = regexp.MustCompile(`^[A-Za-z0-9+/=_-]{160,}$|^(?:\\x[0-9a-fA-F]{2}){30,}$`)
	codingRe  = regexp.MustCompile(`coding[:=][ \t]*([-\w.]+)`)
	webRe     = regexp.MustCompile(`(?i)^https?://([a-z0-9.-]+)(?::\d+)?(?:[/?#]|$)`)
	webAny    = regexp.MustCompile(`(?i)^(?:https?|ftp|file|wss?):`)
	plainWord = regexp.MustCompile(`^[\p{L}\p{N}_ \-]{1,80}(?:\.[A-Za-z0-9]{1,5})?$`)
	formula   = regexp.MustCompile(`^(?:[A-Za-z_]\w*|\d*\.?\d+|[\s+\-*/%()<>=!,])*$`)
	fileEnd   = regexp.MustCompile(`\.[A-Za-z0-9]{2,6}$`)
	numSpec   = regexp.MustCompile(`^0?\d{0,2}(?:\.\d+)?[dxXf]$`)
)

// Some checks look ahead or back, so a very long script would take them long.
const maxTokens = 40000

type scan struct {
	t       []token
	disk    Disk
	found   []Finding
	consts  map[string]string // names that hold one literal string throughout
	nums    map[string]bool   // names that only ever hold a number of a loop
	words   map[string]bool   // names that only ever hold a plain word from a written list
	prefs   map[string]bool   // names for Blender's preferences
	saved   map[int]bool      // where a filepath is set to a place that may be written
	writes  []Write
	render  int // from here on, renders go to a place that may be written; 0 is nowhere
	skip    int // tokens before this one belong to an import
	hosts   []string
	nowhere bool // an address that is put together
	long    []Act
}

// say notes a finding. once is the Kind of what is asked about each time.
const once = ""

func (s *scan) say(kind string, line int, zh, en string) {
	act, what, _ := strings.Cut(kind, ":")
	s.note(Finding{Kind: kind, Zh: zh, En: en, Line: line, Act: kindActs[act], What: what})
}

func (s *scan) note(f Finding) {
	if !slices.ContainsFunc(s.found, func(o Finding) bool { return o.Zh == f.Zh && o.Kind == f.Kind }) {
		s.found = append(s.found, f)
	}
}

// each notes what has to be asked about each time.
func (s *scan) each(act Act, what string, line int, zh, en string) {
	s.note(Finding{Zh: zh, En: en, Line: line, Act: act, What: what})
}

func (s *scan) unknown(what string, line int) {
	s.say("use:"+what, line, "用到了规则不认识的功能："+what, "it uses something the rules do not know: "+what)
}

func (s *scan) unknownPath(line int) {
	s.each(Unsure, "", line, "会写入或删除文件，但看不出是哪个", "it writes or deletes a file, and which cannot be told")
}

// Python reads a script.
func Python(src string, disk Disk) Result {
	s := &scan{disk: disk, consts: map[string]string{}, saved: map[int]bool{}, nums: map[string]bool{}, words: map[string]bool{}, prefs: map[string]bool{}}
	all, err := lex(src)
	if err != nil {
		s.each(Garbled, "", 0, "这段代码读不明白，可能是故意写成这样的", "this code cannot be read as Python, perhaps on purpose")
		return Result{Findings: s.found}
	}
	if len(all) > maxTokens {
		s.each(TooLong, "", 0, "代码太长，规则看不过来", "the code is too long for the rules")
		return Result{Findings: s.found}
	}
	for _, t := range all {
		if t.kind == comment && t.line <= 2 {
			if m := codingRe.FindStringSubmatch(t.s); m != nil && !strings.EqualFold(m[1], "utf-8") && !strings.EqualFold(m[1], "utf8") {
				s.each(Garbled, "", t.line, "用了特殊的文字编码", "it declares an unusual text encoding")
			}
		}
	}
	// From here on a name is followed by what really follows it: comments go,
	// and so do line breaks inside brackets.
	depth := 0
	for _, t := range all {
		if t.kind == comment || t.kind == newline && depth > 0 {
			continue
		}
		if t.kind == op {
			if strings.Contains("([{", t.s) {
				depth++
			} else if strings.Contains(")]}", t.s) {
				depth--
			}
		}
		if n := len(s.t); t.kind == text && n > 0 && s.t[n-1].kind == text { // "a" "b" is one string
			s.t[n-1].s += t.s
			s.t[n-1].opaque, s.t[n-1].dark = s.t[n-1].opaque || t.opaque, s.t[n-1].dark || t.dark
			continue
		}
		s.t = append(s.t, t)
	}
	s.findNames()
	for i := range s.t {
		s.outputs(i)
		s.address(i)
	}
	for i := range s.t {
		switch s.t[i].kind {
		case name:
			s.name(i)
		case text:
			s.text(i)
		}
	}
	return Result{Findings: s.found, Writes: s.writes, Long: s.long}
}

func (s *scan) at(i int) token {
	if i < 0 || i >= len(s.t) {
		return token{kind: newline}
	}
	return s.t[i]
}

func (s *scan) is(i int, want string) bool {
	t := s.at(i)
	return (t.kind == op || t.kind == name) && t.s == want
}

func (s *scan) name(i int) {
	t := s.t[i]
	w, line := t.s, t.line
	for _, r := range w {
		// Python folds look-alike letters, so ｅｘｅｃ is exec. Chinese names are fine.
		if r >= 0x80 && !(r >= 0x4e00 && r <= 0x9fff) && !(unicode.Is(unicode.Hiragana, r) || unicode.Is(unicode.Katakana, r) && r < 0xff00) {
			s.each(Garbled, "", line, "名字里有容易混淆的字符", "a name holds look-alike characters")
			return
		}
	}
	dotted, called := s.is(i-1, "."), s.is(i+1, "(")
	if w == "import" || w == "from" && (i == 0 || s.at(i-1).kind == newline || s.is(i-1, ";") || s.is(i-1, ":")) {
		s.imports(i)
		return
	}
	if strings.HasPrefix(w, "__") && !dotted && !dunder[w] && !builtin[w] && !s.is(i-1, "def") && i >= s.skip {
		s.each(Hidden, "", line, "用到了 Python 内部的东西："+w, "it uses internals of Python: "+w)
		return
	}
	reaches := dotted || i < s.skip || builtin[w] // otherwise it is a name of the script's own
	if reaches && s.word(w, i, line) {
		return
	}
	switch {
	case strings.HasPrefix(w, "_") && dotted && !dunder[w] && !s.is(i-2, "self") && !s.is(i-2, "cls"),
		w == "__del__":
		if strings.HasPrefix(w, "__") && w != "__class__" {
			s.each(Hidden, "", line, "用到了 Python 内部的东西："+w, "it uses internals of Python: "+w)
		} else {
			s.unknown(w, line)
		}
	case w == "os":
		s.os(i)
	case w == "sys" && i >= s.skip:
		if !s.is(i+1, ".") || dotted || !sysPass[s.at(i+2).s] {
			s.unknown("sys", line)
		}
	case w == "preferences" && dotted:
		s.preferences(i)
	case s.prefs[w] && !dotted:
		if !s.is(i+1, "=") && !s.onlyCycles(i) {
			s.unknown("bpy.context.preferences", line)
		}
	case w == "app" && dotted:
		if n := s.at(i + 2).s; !s.is(i+1, ".") || !appPass[n] && !later[n] {
			s.unknown("bpy.app", line)
		}
	case w == "utils" && dotted:
		if !s.is(i+1, ".") || !utilsOK[s.at(i+2).s] && !unclear[s.at(i+2).s] {
			s.unknown("bpy.utils", line)
		}
	case w == "ops":
		s.ops(i)
	case w == "open" && !s.is(i-4, "ops"):
		if dotted && !s.is(i-2, "os") && !s.is(i-2, "io") {
			s.each(Opens, "", line, "会打开文件，但看不出是哪个", "it opens a file, and which cannot be told")
			return
		}
		s.open(i)
	case dumps[w] && dotted && !s.is(i-2, "json") && !s.is(i-4, "ops"):
		first, kw, odd := s.args(i + 1)
		if !called || first < 0 || odd || kw["file"] != 0 || kw["fname"] != 0 || kw["fid"] != 0 {
			s.unknownPath(line)
			return
		}
		s.write(first, line, false)
	case (w == "save" || w == "save_render") && dotted && !s.is(i-4, "ops"):
		s.save(i, called)
	case (w == "load" || w == "load_from_file" || w == "imread") && dotted && !s.is(i-4, "ops"):
		s.load(i, called)
	case (w == "glob" || w == "iglob") && called:
		first, _, _ := s.args(i + 1)
		s.read(first, line)
	case w == "expression" && dotted:
		v := s.at(i + 2)
		if s.is(i+1, "=") && !(v.kind == text && !v.opaque && formula.MatchString(v.s) && !strings.Contains(v.s, "__") && !hasWord(v.s)) {
			s.unknown("driver.expression", line)
		}
	case w == "while" && (s.is(i+1, "True") || s.at(i+1).kind == number):
		if !slices.ContainsFunc(s.t[i:], func(t token) bool { return t.kind == name && (t.s == "break" || t.s == "return") }) {
			s.say("loop", line, "可能停不下来", "it may never end")
		}
	case w == "types" && dotted:
		// bpy.types.X as an argument or a type hint is fine; anything done to it
		// changes Blender itself.
		if next := s.at(i + 3); !s.is(i+1, ".") || next.kind != op || !strings.Contains(",)]:|", next.s) {
			s.unknown("bpy.types", line)
		}
	}
}

func hasWord(s string) bool {
	for _, w := range regexp.MustCompile(`[A-Za-z_]\w*`).FindAllString(s, -1) {
		if builtin[w] || w == "open" || w == "bpy" {
			return true
		}
	}
	return false
}

// word judges a single name by itself, and says whether it is done with it.
func (s *scan) word(w string, i, line int) bool {
	switch {
	case programs[w]:
		s.each(Starts, w, line, "会启动别的程序："+w, "it can start programs: "+w)
	case w == "use_scripts" || w == "use_scripts_auto_execute":
		if !s.is(i+1, "=") || s.at(i+2).s != "False" {
			s.each(Hidden, "", line, "会运行文件里自带的脚本："+w, "it runs the scripts that a file brings along: "+w)
		}
	case installs[w]:
		s.each(Installs, w, line, "会安装或启用东西："+w, "it can install things: "+w)
	case network[w]:
		s.each(Online, w, line, "会联网："+w, "it can use the network: "+w)
	case fetching[w]:
		if len(s.hosts) == 0 || s.nowhere {
			s.each(Online, "", line, "会联网，但看不出连到哪里", "it uses the network, and where to cannot be told")
			break
		}
		for _, h := range s.hosts {
			s.say("net:"+h, line, "会联网访问 "+h, "it reaches "+h)
		}
	case secrets[w] || secretID.MatchString(w):
		s.each(Secrets, w, line, "会读取密码、密钥一类的东西："+w, "it can read passwords or keys: "+w)
	case w == "globals" && i > 0 && s.is(i-1, "in"):
	case hiding[w]:
		s.each(Hidden, w, line, "会运行藏起来或另外生成的代码："+w, "it can run hidden or generated code: "+w)
	case decoding[w]:
		s.say("decode", line, "会解开编码或压缩过的数据："+w, "it decodes or unpacks data: "+w)
	case later[w]:
		s.say("later", line, "会留下稍后自己运行的代码："+w, "it leaves code that runs later by itself: "+w)
	case files[w]:
		s.each(Changes, w, line, "会改动或删除文件："+w, "it can change or delete files: "+w)
	case w == "getattr" || w == "setattr" || w == "delattr":
		// With a written name it is the same as a dot.
		if i >= 0 && s.is(i+1, "(") {
			if n := s.arg(i+1, 1); n >= 0 {
				t := s.at(n)
				one := s.is(n+1, ",") || s.is(n+1, ")")
				if one && t.kind == text && !t.opaque {
					s.byName(t.s, line)
					return true
				}
				if one && t.kind == name && s.words[t.s] { // from a written list: look at all that is written
					for _, x := range s.t {
						if x.kind == text {
							s.byName(x.s, x.line)
						}
					}
					return true
				}
			}
		}
		s.each(Hidden, "", line, "按算出来的名字取用功能（"+w+"），看不出它要做什么", "it uses things by a name it works out ("+w+"), so what it does cannot be told")
	case w == "texts" && s.is(i+1, "[") && s.closing(i+1) > 0 && s.is(s.closing(i+1), ".") && s.is(s.closing(i+1)+1, "as_string"): // only read
	case unclear[w]:
		s.unknown(w, line)
	default:
		return false
	}
	return true
}

// byName judges a name that getattr and its like get as text.
func (s *scan) byName(w string, line int) {
	switch {
	case pathSet[w] || w == "open" || w == "save" || w == "save_render" || w == "load" || w == "expression" || w == "types" || w == "ops" || w == "os" || w == "sys" || w == "app" || w == "preferences" || dumps[w] || strings.HasPrefix(w, "_"):
		s.each(Hidden, "", line, "绕着弯取用 "+w+"，看不出它要做什么", "it gets at "+w+" in a roundabout way, so what it does cannot be told")
	default:
		s.word(w, -1, line)
	}
}

func (s *scan) onlyCycles(i int) bool {
	return s.is(i+1, ".") && s.is(i+2, "addons") && s.is(i+3, "[") && s.at(i+4).kind == text && s.at(i+4).s == "cycles" && s.is(i+5, "]")
}

// preferences passes the one use that is needed often: which graphics card
// Cycles renders on.
func (s *scan) preferences(i int) {
	after := s.is(i-2, "]") && s.at(i-3).kind == text && s.at(i-3).s == "cycles" && s.is(i-5, "addons")
	alias := s.at(i+1).kind == newline && s.is(i-1, ".") && s.is(i-2, "context") && s.is(i-5, "=") && s.prefs[s.at(i-6).s]
	if !after && !alias && !s.onlyCycles(i) {
		s.unknown("bpy.context.preferences", s.t[i].line)
	}
}

func (s *scan) text(i int) {
	t := s.t[i]
	switch {
	case strings.HasPrefix(t.s, `\\`):
		s.each(Share, "", t.line, "用到了网络路径", "it uses a network path")
	case badString.MatchString(t.s):
		s.each(Places, "", t.line, "提到了系统或保存密码的位置", "it names a place of the system or of stored passwords")
	case t.s == "CompositorNodeOutputFile":
		s.unknown("CompositorNodeOutputFile", t.line)
	case encoded.MatchString(t.s):
		s.say("decode", t.line, "里面有一长串编码过的内容", "it holds a long encoded text")
	}
}

// address collects the sites that the script names.
func (s *scan) address(i int) {
	t := s.t[i]
	if t.kind != text || !webAny.MatchString(t.s) {
		return
	}
	head, _, cut := strings.Cut(t.s, "\x00")
	m := webRe.FindStringSubmatch(head)
	if m == nil || cut && len(m[0]) == len(head) && !strings.ContainsAny(m[0][len(m[0])-1:], "/?#") {
		s.nowhere = true
		return
	}
	if h := strings.ToLower(m[1]); !slices.Contains(s.hosts, h) {
		s.hosts = append(s.hosts, h)
	}
}

func (s *scan) imports(i int) {
	line := s.t[i].line
	j := i + 1
	if s.is(i, "import") && i < s.skip {
		return // the second half of "from … import"
	}
	for s.skip = j; s.at(s.skip).kind != newline && !s.is(s.skip, ";"); s.skip++ {
	}
	read := func() string {
		var b strings.Builder
		for ; s.at(j).kind == name && s.at(j).s != "import" && s.at(j).s != "as" || s.is(j, "."); j++ {
			b.WriteString(s.at(j).s)
		}
		return b.String()
	}
	check := func(m string) {
		root, _, _ := strings.Cut(m, ".")
		if modules[m] || programs[root] || installs[root] || network[root] || fetching[root] || secrets[root] || hiding[root] || files[root] || decoding[root] || unclear[root] {
			return // known, or reported by its own name
		}
		s.say("mod:"+m, line, "用到了规则不认识的模块："+m, "it uses a module the rules do not know: "+m)
	}
	hides := func(m string) {
		s.each(Hidden, "", line, "导入 "+m+" 的方式看不清用了什么", "how it imports "+m+" hides what it uses")
	}
	if s.is(i, "from") {
		m := read()
		check(m)
		for ; j < s.skip; j++ {
			n := s.at(j)
			first := n.kind == name && (s.is(j-1, "import") || s.is(j-1, ",") || s.is(j-1, "("))
			switch {
			case s.is(j, "*") && !starred[m]:
				hides(m)
			case !first || n.s == "import":
			case m == "os" && n.s != "path" && !osSafe[n.s]:
				s.each(Changes, "", line, "会用到改动系统或文件的功能：os."+n.s, "it can change files or the system: os."+n.s)
			case m == "sys" && n.s != "stdout" && n.s != "stderr" && n.s != "argv" && n.s != "platform",
				m == "io" && n.s != "StringIO" && n.s != "BytesIO",
				m == "numpy" && (dumps[n.s] || n.s == "save" || n.s == "load"),
				(m == "bpy" || m == "bpy.context") && s.is(j+1, "as"), m == "bpy" && (n.s == "types" || n.s == "app" || n.s == "utils"),
				strings.HasPrefix(m, "glob") && s.is(j+1, "as"):
				hides(m)
			}
		}
		return
	}
	for {
		m := read()
		check(m)
		if s.is(j, "as") {
			if m == "os" || m == "sys" || m == "io" || m == "json" || m == "glob" || strings.HasPrefix(m, "bpy") {
				hides(m)
			}
			if m == "os.path" {
				s.unknown("os.path", line)
			}
			j += 2
		}
		if !s.is(j, ",") {
			return
		}
		j++
	}
}

func (s *scan) os(i int) {
	line := s.t[i].line
	if i < s.skip {
		return
	}
	f := s.at(i + 2)
	if !s.is(i+1, ".") || s.is(i-1, ".") {
		s.each(Hidden, "", line, "把 os 换了个样子来用，看不清要做什么", "it passes os around, so what it does cannot be told")
		return
	}
	first, _, odd := s.args(i + 3)
	switch {
	case f.s == "path":
		if arg := s.at(i + 6); arg.kind == text && strings.HasPrefix(arg.s, "//") {
			s.each(Share, "", line, "用到了网络路径", "it uses a network path")
		}
		if !s.is(i+3, ".") || !osPath[s.at(i+4).s] {
			s.unknown("os.path."+s.at(i+4).s, line)
		}
	case osSafe[f.s], f.s == "open": // open is read where open is
	case osLists[f.s]:
		s.read(first, line)
	case f.s == "makedirs" || f.s == "mkdir" || f.s == "remove":
		if !s.is(i+3, "(") || first < 0 || odd {
			s.unknownPath(line)
		} else if f.s == "remove" {
			s.remove(first, line)
		} else {
			s.write(first, line, true)
		}
	case programs[f.s], secrets[f.s], files[f.s]: // reported by its own name
	default:
		s.each(Changes, "", line, "会用到改动系统或文件的功能：os."+f.s, "it can change files or the system: os."+f.s)
	}
}

func (s *scan) takes(a Act) {
	if !slices.Contains(s.long, a) {
		s.long = append(s.long, a)
	}
}

func (s *scan) ops(i int) {
	line := s.t[i].line
	if i < s.skip || s.is(i-2, "bmesh") {
		return
	}
	cat, fn := s.at(i+2), s.at(i+4)
	full := cat.s + "." + fn.s
	if !s.is(i+1, ".") || !s.is(i+3, ".") || !s.is(i+5, "(") || cat.kind != name || fn.kind != name {
		s.say("use:bpy.ops", line, "把 bpy.ops 换了个样子来用，看不清用了哪些操作", "it passes bpy.ops around, so which operators it uses cannot be told")
		return
	}
	unknown := func() {
		s.say("op:"+full, line, "用到了规则不认识的操作："+full, "it uses an operator the rules do not know: "+full)
	}
	_, kw, odd := s.args(i + 5)
	write := func() {
		if odd || kw["filepath"] == 0 {
			s.unknownPath(line)
		} else {
			s.write(kw["filepath"], line, false)
		}
	}
	has := func(k string) bool { return kw[k] != 0 }
	switch {
	case full == "wm.open_mainfile" || full == "wm.read_factory_settings" || full == "wm.read_homefile":
		f := Finding{Kind: "op:" + full, Zh: "会换掉现在打开的场景：" + full, En: "it replaces the open scene: " + full, Line: line, Act: Replaces}
		if v, ok := s.path(kw["filepath"]); full == "wm.open_mainfile" && has("filepath") && ok && v.whole && !odd {
			f.Act, f.What = OpensBlend, v.v
			f.Zh, f.En = "会打开 "+v.v, "it opens "+v.v
		}
		s.note(f)
	case cat.s == "wm" && (fn.s == "save_mainfile" || fn.s == "save_as_mainfile" && !has("filepath")):
		s.each(SavesOver, "", line, "会覆盖现在打开的 .blend，看不出是哪个文件", "it overwrites the open .blend, and which file that is cannot be told")
	case cat.s == "wm" && (fn.s == "save_homefile" || fn.s == "save_userpref"):
		s.each(Settings, "", line, "会改掉 Blender 的启动文件或设置", "it replaces Blender's start-up file or preferences")
	case writers[fn.s] && opsPass[cat.s] && cat.s != "import_scene" && cat.s != "import_curve" && cat.s != "render":
		write()
	case readers[fn.s] && opsPass[cat.s]:
		if odd || !has("filepath") {
			unknown()
		} else {
			s.read(kw["filepath"], line)
		}
	case full == "image.new" || full == "image.pack":
	case saves.MatchString(fn.s):
		write()
		if !opsPass[cat.s] || cat.s == "wm" {
			unknown()
		}
	case !opsPass[cat.s], cat.s == "wm" && !wmPass[fn.s], cat.s == "image", cat.s == "export_scene", cat.s == "import_scene", cat.s == "import_curve":
		unknown()
	case cat.s == "render":
		if fn.s == "render" {
			s.takes(Renders)
		}
		still := func(k string) bool { j, ok := kw[k]; return ok && !s.is(j, "False") }
		if fn.s != "render" && fn.s != "opengl" || odd {
			unknown()
		} else if (still("write_still") || still("animation")) && (s.render == 0 || s.render > i) {
			s.each(Unsure, "", line, "会把渲染结果写成文件，但看不出写到哪里", "it writes the render to a file, and where cannot be told")
		}
	case full == "object.bake":
		s.takes(Bakes)
		if slices.ContainsFunc(pathArg, has) {
			unknown()
		}
	case strings.HasPrefix(fn.s, "external"), slices.ContainsFunc(pathArg, has):
		unknown()
	}
}
