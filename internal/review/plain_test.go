package review

import (
	"strings"
	"testing"
)

func TestPlainly(t *testing.T) {
	d := Disk{Windows: true}
	for _, c := range []struct {
		code   string
		level  Level
		unsure bool
		do     string // what the first line says
		files  string
	}{
		{"import bpy\nbpy.ops.mesh.primitive_cube_add()", Plain, false, "在现在打开的场景里改东西", "没看到它动你的文件"},
		{"import bpy\nbpy.ops.wm.save_as_mainfile(filepath='C:/a/new.blend')", Plain, false, "新建文件「new.blend」", "只放新文件，不动你原来的文件"},
		{"import bpy\nbpy.ops.wm.open_mainfile(filepath='C:/a/b.blend')", Care, false, "打开模型文件「b.blend」", "只打开，不改动文件本身"},
		{"import os\nos.remove('C:/a/b.txt')", Danger, false, "删掉文件「b.txt」", "会被删掉，不进回收站，找不回来"},
		{"import bpy\nbpy.ops.wm.save_mainfile()", Danger, false, "保存，盖掉现在打开的 Blender 文件", "原来那份会被换掉，找不回来"},
		{"exec(x)", Danger, true, "运行一段代码，软件看不到它要做什么", "看不出会不会改动或删掉你的文件"},
		{"import foo", Care, true, "用到软件不认识的功能「foo」", "看不出会不会改动或删掉你的文件"},
		// The weightiest thing comes first and sets the level.
		{"import bpy, os\nbpy.ops.wm.save_as_mainfile(filepath='C:/a/new.blend')\nos.remove('C:/a/b.txt')", Danger, false, "删掉文件「b.txt」", "会被删掉，不进回收站，找不回来"},
	} {
		r := Python(c.code, d)
		s := Plainly(r.Findings, r.Long)
		if s.Level != c.level || s.Unsure != c.unsure || s.Do[0]["zh"] != c.do || s.Files["zh"] != c.files {
			t.Errorf("%q: %+v", c.code, s)
		}
		for _, l := range append(s.Do, append(s.Care, s.Files, s.Net)...) {
			if l["zh"] == "" || l["en"] == "" || strings.Contains(l["zh"]+l["en"], "%") {
				t.Errorf("%q: %q", c.code, l)
			}
		}
	}
	for a := Hidden; a <= Models; a++ {
		if w := acts[a]; w.zh == "" || w.en == "" || (w.care == "") != (w.mind == "") {
			t.Errorf("act %d lacks words", a)
		}
	}
	// What nobody has judged counts as the worst.
	if s := Plainly([]Finding{{Kind: "new:x"}}, nil); s.Level != Danger || !s.Unsure || Quiet([]Finding{{Kind: "new:x"}}) {
		t.Errorf("%+v", s)
	}
}
