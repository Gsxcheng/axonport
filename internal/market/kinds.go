package market

import (
	"strings"

	"hub.local/internal/plugin"
)

// Kinds are the shelves of the market, in the order in which the page has them.
// Nobody sorts plugins by hand: words in their name and description decide, the
// first shelf that has one. So it is a help for looking around and no more.
var Kinds = []string{"design", "media", "web", "docs", "data", "chat", "dev", "ai", "system", "other"}

// Words that begin a word of the text. A dot at the end asks for the whole word,
// and _ stands for a space.
var kindWords = map[string]string{
	"design": "blender 3d cad. figma photoshop illustrator unity unreal godot freecad openscad solidworks svg design sketchup canva",
	"media":  "video audio music premiere aftereffects after_effects davinci ffmpeg youtube podcast speech tts. voice transcri subtitle image openchatcut 视频",
	"web":    "browser chrome playwright puppeteer selenium scrap crawl web. website webpage search fetch 网页 网址",
	"docs":   "pdf word. excel spreadsheet notion obsidian document docx markdown note. notes. powerpoint",
	"data":   "database postgres mysql sqlite sql. mongodb redis supabase bigquery snowflake clickhouse duckdb",
	"chat":   "slack telegram discord email gmail whatsapp teams. mail sms. wechat feishu lark. outlook",
	"dev":    "git. github gitlab code. coding docker kubernetes k8s terraform api. apis. devops test. tests. testing debug ci. sdk developer compil lint repositor npm. pypi",
	"ai":     "memory agent agents. llm prompt context embedding rag. knowledge",
	"system": "file. files. filesystem folder desktop shell. terminal windows macos clipboard sandbox 文件夹",
}

var kindOf = func() map[string][]string { // by word
	out := map[string][]string{}
	for k, words := range kindWords {
		for _, w := range strings.Fields(words) {
			out[k] = append(out[k], strings.ReplaceAll(w, "_", " "))
		}
	}
	return out
}()

// Kind puts a plugin on a shelf.
func Kind(m *plugin.Manifest) string {
	// What it is called says more than how it is described.
	name := strings.ToLower(m.ID + " " + m.Name)
	about := name
	for _, t := range m.Description {
		about += " " + strings.ToLower(t)
	}
	for _, text := range []string{name, about} {
		for _, k := range Kinds {
			for _, w := range kindOf[k] {
				if begins(text, w) {
					return k
				}
			}
		}
	}
	return "other"
}

// begins says whether a word of s starts with w, or is it when w ends in a dot.
func begins(s, w string) bool {
	word, all := strings.CutSuffix(w, ".")
	letter := func(i int) bool { return i >= 0 && i < len(s) && s[i] >= 'a' && s[i] <= 'z' }
	for at := 0; ; {
		i := strings.Index(s[at:], word)
		if i < 0 {
			return false
		}
		if i += at; !letter(i-1) && !(all && letter(i+len(word))) {
			return true
		}
		at = i + 1
	}
}
