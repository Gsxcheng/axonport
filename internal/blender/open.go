package blender

import "regexp"

// Open is a Blender that runs now.
type Open struct {
	PID  uint32
	Exe  string
	File string // the .blend file in it, as far as its window tells
}

// Blender writes "* house [D:\projects\house.blend] - Blender 5.2" there, with
// the star while something is not saved.
var title = regexp.MustCompile(`\[([A-Za-z]:[\\/][^\[\]]*(?:\[[^\[\]]*\][^\[\]]*)*\.(?i:blend)\d*)\]`)

func fileOf(s string) string {
	if m := title.FindStringSubmatch(s); m != nil {
		return m[1]
	}
	return ""
}
