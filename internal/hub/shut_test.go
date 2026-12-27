package hub

import (
	"slices"
	"strings"
	"testing"
)

// A folder of the user's own that a program in the cage can look into is
// closed by one click, to all plugins, and open again when none needs it.
func TestShut(t *testing.T) {
	r, f, dir := projectRig(t)
	if err := r.h.ShutSeen("blender", true); err == nil {
		t.Error("there is no project folder yet")
	}
	if err := r.h.SetProject("blender", dir); err != nil {
		t.Fatal(err)
	}
	if v := r.idle(); !slices.Equal(v.Sees, []string{theirs}) || len(v.Shut) != 0 || f.closed() {
		t.Fatalf("%+v", v)
	}
	change := func(on bool) *ProjectView {
		t.Helper()
		if err := r.h.ShutSeen("blender", on); err != nil {
			t.Fatal(err)
		}
		v := r.idle()
		if v.Problem != nil {
			t.Error(v.Problem)
		}
		return v
	}
	if v := change(true); len(v.Sees) != 0 || !slices.Equal(v.Shut, []string{theirs}) || !f.closed() {
		t.Errorf("%+v", v)
	}
	if v := change(false); len(v.Shut) != 0 || !slices.Equal(v.Sees, []string{theirs}) || f.closed() {
		t.Errorf("%+v", v)
	}
	change(true)
	// Another folder for the project changes nothing about it.
	if err := r.h.SetProject("blender", t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if v := r.idle(); !slices.Equal(v.Shut, []string{theirs}) || !f.closed() {
		t.Errorf("%+v", v)
	}
	if err := r.h.SetProject("blender", ""); err != nil {
		t.Fatal(err)
	}
	if r.idle(); f.closed() {
		t.Error("it stays closed when nobody has a project folder any more")
	}
}

func TestAbout(t *testing.T) {
	if s := about(&Project{Sees: []string{theirs}}); !strings.Contains(s, theirs) {
		t.Error(s)
	}
}
