package review

import (
	"cmp"
	"slices"
	"strings"
)

// Act is what a finding comes to for someone who does not read code.
type Act int

const (
	Hidden Act = iota // the zero value is the careful one: nobody can tell what it does
	Garbled
	TooLong
	Unsure // writes or deletes, and which file cannot be told
	Changes
	Deletes
	Overwrites
	SavesOver
	Settings
	Program
	Places
	Share
	Opens
	Starts
	Installs
	Online
	Secrets
	Unknown // a feature that the rules do not know
	Argument
	Decodes
	Later
	Loops
	Visits // a site that is named
	Reads
	Loads
	Writes
	OpensBlend
	Replaces
	Bakes
	Renders
	Uses // a tool that the plugin lists, and not code
	Adds // new files, and where cannot be told
	Models
	System // changes the system, or runs as an administrator
	Builds // runs a command that it makes up as it goes
)

var kindActs = map[string]Act{"write": Writes, "read": Reads, "media": Loads, "net": Visits, "mod": Unknown, "op": Unknown,
	"use": Unknown, "install": Installs, "decode": Decodes, "later": Later, "loop": Loops, "arg": Argument, "call": Uses}

// Level is how much a call deserves a second look. It comes from the rules
// alone, never from what an AI says about its call.
type Level int

const (
	Plain Level = iota
	Care
	Danger
)

// What happens to the user's files, and whether anything goes online. The
// later one counts when a call holds several.
type toFiles int

const (
	leaves toFiles = iota
	reads
	opens
	adds
	unclearFiles
	may
	loses
)

type online int

const (
	offline online = iota
	unclearNet
	site
	somewhere
)

type words struct {
	zh, en     string // % is the name, or the names
	bare       [2]string
	level      Level
	files      toFiles
	net        online
	care, mind string // one more thing worth knowing, zh and en
}

var acts = map[Act]words{
	Hidden:     {zh: "运行一段代码，软件看不到它要做什么", en: "Run code that hides what it does", level: Danger, files: unclearFiles, net: unclearNet},
	Garbled:    {zh: "运行一段代码，写得很怪，软件看不懂", en: "Run code that is written so oddly that it cannot be read", level: Danger, files: unclearFiles, net: unclearNet},
	TooLong:    {zh: "运行一段很长的代码，软件看不完", en: "Run code that is too long to check", level: Danger, files: unclearFiles, net: unclearNet},
	Unsure:     {zh: "写入或删除文件，看不出是哪个", en: "Write or delete a file, and which one cannot be told", level: Danger, files: may},
	Changes:    {zh: "改动、搬走或删掉文件，看不出是哪些", en: "Change, move or delete files, and which ones cannot be told", level: Danger, files: may},
	Deletes:    {zh: "删掉文件%", en: "Delete the file %", level: Danger, files: loses, care: "会被删掉，不进回收站，找不回来", mind: "It is deleted, not moved to the recycle bin, so it is gone for good"},
	Overwrites: {zh: "覆盖已经有的文件%", en: "Write over the file %, which is already there", level: Danger, files: loses, care: "原来那份会被换掉，找不回来", mind: "The one that is there now is lost for good"},
	SavesOver:  {zh: "保存，盖掉现在打开的 Blender 文件", en: "Save over the Blender file that is open now", level: Danger, files: loses, care: "原来那份会被换掉，找不回来", mind: "The one that is there now is lost for good"},
	Settings:   {zh: "改掉 Blender 的启动画面或设置", en: "Replace Blender's start-up scene or settings", level: Danger, files: loses, care: "原来的设置会被换掉，以后打开 Blender 都是新的", mind: "Your settings are replaced, and Blender opens with the new ones from then on"},
	Program:    {zh: "写出一个能运行的程序%", en: "Write the program %, which can be run", level: Danger, files: adds, care: "这种文件被打开就会运行", mind: "Such a file runs when it is opened"},
	Places:     {zh: "用到系统文件夹或放密码的位置%", en: "Use a folder of the system or a place for passwords %", level: Danger, files: may},
	Share:      {zh: "用到别的电脑上的文件", en: "Use files on another computer", level: Danger, files: unclearFiles, net: somewhere},
	Opens:      {zh: "打开一个文件，看不出是哪个", en: "Open a file, and which one cannot be told", level: Danger, files: may},
	Starts:     {zh: "启动别的程序", en: "Start another program", level: Danger, files: unclearFiles, net: unclearNet, care: "那个程序会做什么，软件管不到", mind: "What that program does is out of our hands"},
	Installs: {zh: "用%下载、安装新东西", en: "Download and install something new with %", bare: [2]string{"下载、安装新东西", "Download and install something new"},
		level: Danger, files: unclearFiles, net: somewhere},
	Online:   {zh: "联网，看不出连到哪里", en: "Go online, and where to cannot be told", level: Danger, files: unclearFiles, net: somewhere},
	Secrets:  {zh: "读取密码、密钥一类的东西", en: "Read passwords, keys or the like", level: Danger, files: unclearFiles, net: unclearNet, care: "可能看到你的密码", mind: "It may see your passwords"},
	Unknown:  {zh: "用到软件不认识的功能%", en: "Use %, which this program does not know", level: Care, files: unclearFiles, net: unclearNet},
	Argument: {zh: "带着软件不认识的选项%", en: "Use the option %, which this program does not know", level: Care, files: unclearFiles, net: unclearNet},
	Decodes:  {zh: "解开一段打包过的数据", en: "Unpack some packed data", level: Care, files: unclearFiles, net: unclearNet, care: "里面装的是什么，软件看不到", mind: "What is inside cannot be seen"},
	Later:    {zh: "在后台接着运行", en: "Go on running in the background", level: Care, care: "这次调用结束后，它还会自己继续跑", mind: "It goes on by itself after this call has ended"},
	Loops:    {zh: "运行一段可能停不下来的代码", en: "Run code that may never stop", level: Care, care: "Blender 可能会一直卡住", mind: "Blender may hang"},
	Visits:   {zh: "访问网站%", en: "Go to the site %", level: Care, net: site},
	Reads: {zh: "读取文件夹%里的文件", en: "Read files in the folder %", bare: [2]string{"读取文件，看不出是哪个", "Read a file, and which one cannot be told"}, level: Care, files: reads,
		care: "读到的内容 AI 能看到", mind: "The AI can see what it reads"},
	Loads:      {zh: "把图片或素材读进 Blender", en: "Load pictures or the like into Blender", files: reads},
	Writes:     {zh: "新建文件%", en: "Make the new file %", files: adds},
	OpensBlend: {zh: "打开模型文件%", en: "Open the model file %", level: Care, files: opens, care: "现在场景里没保存的内容会丢", mind: "Whatever is not saved in the open scene is lost"},
	Replaces:   {zh: "换掉现在打开的场景", en: "Replace the scene that is open now", level: Care, files: opens, care: "现在场景里没保存的内容会丢", mind: "Whatever is not saved in the open scene is lost"},
	Bakes:      {zh: "开始算光照", en: "Start working out the light (baking)", care: "可能要几分钟，算的时候 Blender 会卡住", mind: "It may take minutes, and Blender does not react meanwhile"},
	Renders:    {zh: "开始渲染画面", en: "Start a render", care: "可能要几分钟，算的时候 Blender 会卡住", mind: "It may take minutes, and Blender does not react meanwhile"},
	Adds:       {zh: "新建文件，看不出放在哪里", en: "Make a new file, and where cannot be told", level: Care, files: adds},
	Models:     {zh: "在现在打开的场景里改东西", en: "Work in the open scene"},
	System:     {zh: "改系统设置、开机自动运行，或以管理员身份运行", en: "Change the system, start something at login, or run as an administrator", level: Danger, files: may, net: unclearNet},
	Builds:     {zh: "运行它自己拼出来或藏起来的命令，软件看不出会做什么", en: "Run a command that it puts together or hides, so what it does cannot be told", level: Danger, files: unclearFiles, net: unclearNet},
	Uses:       {zh: "用工具%", en: "Use the tool %", level: Care, files: unclearFiles, net: unclearNet},
}

var fileWords = [...][2]string{
	leaves:       {"没看到它动你的文件", "No sign that it touches your files"},
	reads:        {"只读取，不改动", "Only read, not changed"},
	opens:        {"只打开，不改动文件本身", "Only opened, the file itself stays as it is"},
	adds:         {"只放新文件，不动你原来的文件", "Only new files, yours stay as they are"},
	unclearFiles: {"看不出会不会改动或删掉你的文件", "Cannot tell whether it changes or deletes your files"},
	may:          {"可能会改掉或删掉你的文件", "It may change or delete your files"},
	loses:        {"你原来的文件会被换掉或删掉", "A file of yours is replaced or deleted"},
}

var netWords = [...][2]string{
	offline:    {"没看到它联网", "No sign that it goes online"},
	unclearNet: {"看不出会不会联网", "Cannot tell whether it goes online"},
	site:       {"会和%收发数据", "It exchanges data with %"},
	somewhere:  {"会联网，看不出连到哪里", "It goes online, and where to cannot be told"},
}

func both(s [2]string, zh, en string) map[string]string {
	return map[string]string{"zh": strings.ReplaceAll(s[0], "%", zh), "en": strings.ReplaceAll(s[1], "%", en)}
}

// Summary is a call in everyday words.
type Summary struct {
	Level      Level
	Unsure     bool                // the rules cannot tell what it does
	Do         []map[string]string // what it does, the weightiest first
	Files, Net map[string]string   // what becomes of the user's files, and whether it goes online
	Care       []map[string]string // what else is worth knowing
}

// base is the last part of a path.
func base(p string) string {
	p = strings.TrimRight(p, `/\`)
	return p[strings.LastIndexAny(p, `/\`)+1:]
}

func names(l []string) (zh, en string) {
	const most = 2
	for i, n := range l[:min(len(l), most)] {
		zh += "「" + n + "」"
		if i > 0 {
			en += ", "
		}
		en += "“" + n + "”"
	}
	if n := len(l) - most; n > 0 {
		zh, en = zh+"等 "+itoa(len(l))+" 个", en+" and "+itoa(n)+" more"
	}
	return
}

func itoa(n int) string {
	if n < 10 {
		return string(rune('0' + n))
	}
	return itoa(n/10) + itoa(n%10)
}

// Plainly sums up what the rules found.
func Plainly(found []Finding, long []Act) Summary {
	var order []Act
	about := map[Act][]string{}
	add := func(a Act, what string) {
		if !slices.Contains(order, a) {
			order = append(order, a)
		}
		if what != "" && !slices.Contains(about[a], what) {
			about[a] = append(about[a], what)
		}
	}
	for _, a := range long {
		add(a, "")
	}
	for _, f := range found {
		switch f.Act {
		case Writes:
			add(f.Act, "")
			for _, n := range f.Files {
				add(f.Act, n)
			}
			if len(f.Files) == 0 {
				add(f.Act, base(f.What)+"/…")
			}
		case Deletes, Overwrites, Program, Places, Reads, OpensBlend:
			add(f.Act, base(f.What))
		case Unknown, Argument, Visits, Uses, Installs:
			add(f.Act, f.What)
		default:
			add(f.Act, "")
		}
	}
	if len(order) == 0 {
		order = []Act{Models}
	}
	if slices.Contains(order, Hidden) { // which says it all
		order = slices.DeleteFunc(order, func(a Act) bool { return a == Unknown })
	}
	var s Summary
	files, net := leaves, offline
	var lost []map[string]string // what happens to files of the user's, which goes on their line
	slices.SortStableFunc(order, func(a, b Act) int { return cmp.Compare(acts[b].level, acts[a].level) })
	for _, a := range order {
		w := acts[a]
		s.Level, files, net = max(s.Level, w.level), max(files, w.files), max(net, w.net)
		zh, en := names(about[a])
		if zh == "" && w.bare[0] != "" {
			s.Do = append(s.Do, both(w.bare, "", ""))
		} else {
			t := both([2]string{w.zh, w.en}, zh, en)
			t["en"] = strings.TrimSpace(strings.ReplaceAll(t["en"], "  ", " "))
			s.Do = append(s.Do, t)
		}
		if w.files == loses {
			if c := (map[string]string{"zh": w.care, "en": w.mind}); !slices.ContainsFunc(lost, func(o map[string]string) bool { return o["zh"] == w.care }) {
				lost = append(lost, c)
			}
			continue
		}
		if c := (map[string]string{"zh": w.care, "en": w.mind}); w.care != "" && !slices.ContainsFunc(s.Care, func(o map[string]string) bool { return o["zh"] == w.care }) {
			s.Care = append(s.Care, c)
		}
	}
	s.Unsure = files == unclearFiles || files == may || net == unclearNet
	zh, en := names(about[Visits])
	s.Files, s.Net = both(fileWords[files], "", ""), both(netWords[net], zh, en)
	if len(lost) == 1 {
		s.Files = lost[0]
	}
	return s
}

// Held says the same of a command that runs on another computer of the user's,
// held by its system in the folder that they chose there: none of their files
// outside it can change.
func Held(s Summary) Summary {
	s.Files = both([2]string{"只在那台电脑上你选的文件夹里，外面的文件改不了", "Only in the folder you chose on that computer; nothing outside it can change"}, "", "")
	s.Unsure = s.Net["zh"] == netWords[unclearNet][0]
	return s
}

// Quiet says whether calls like this one may go to the reviewer of an AI that
// the user trusts with it, instead of to the user. That takes a call that the
// rules can read and name in full: it only adds, reads or opens files on this
// computer and stays off the network.
func Quiet(found []Finding) bool {
	return !slices.ContainsFunc(found, func(f Finding) bool {
		w := acts[f.Act]
		return f.Kind == "" || w.level == Danger || w.files > adds || w.net != offline ||
			f.Act == Decodes || f.Act == Replaces && f.Kind == "op:wm.open_mainfile" // which file cannot be told
	})
}

// Beyond leaves out what can do no harm while Windows keeps the program in the
// project folder: whatever it does to files, it does to those there, and what it
// deletes is only moved, see the package bin. What Windows does not hold stays.
func Beyond(found []Finding) (left []Finding) {
	for _, f := range found {
		switch f.Act {
		case Visits, Online, Share, Secrets, Installs, Program, Argument, Uses, System, Builds:
			left = append(left, f)
		}
	}
	return
}

// Often says what is no longer asked about once a kind is allowed for good.
func Often(kind string) map[string]string {
	k, what, _ := strings.Cut(kind, ":")
	zh, en := "「"+what+"」", "“"+what+"”"
	dir, folder := "「"+base(what)+"」", "“"+base(what)+"”"
	say := func(z, e string) map[string]string { return map[string]string{"zh": z, "en": e} }
	switch k {
	case "write":
		return say("往"+dir+"文件夹里放新文件（要动已有的文件还是会问）", "putting new files into the folder "+folder+" (touching a file that is there still asks)")
	case "read":
		return say("读取"+dir+"文件夹里的文件", "reading files in the folder "+folder)
	case "media":
		return say("把图片和素材读进 Blender", "loading pictures and the like into Blender")
	case "net":
		return say("访问网站"+zh, "going to the site "+en)
	case "mod", "op", "use":
		if kind == "op:wm.open_mainfile" {
			return say("打开任何 Blender 文件", "opening any Blender file")
		}
		return say("使用功能"+zh, "using "+en)
	case "decode":
		return say("解开打包过的数据", "unpacking packed data")
	case "later":
		return say("让代码在后台接着运行", "code that goes on in the background")
	case "loop":
		return say("运行可能停不下来的代码", "code that may never stop")
	case "install":
		return say("用"+zh+"下载、安装东西", "downloading and installing things with "+en)
	case "arg":
		return say("带上选项"+zh+"，不管写的是什么", "the option "+en+", whatever it says")
	case "call":
		return say("用这个工具，不管要它做什么", "this tool, whatever it is asked to do")
	}
	return Label(kind)
}
