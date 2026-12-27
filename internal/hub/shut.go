package hub

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"hub.local/internal/blender"
)

// Windows lets a program in the cage read what every user of the computer may
// read. Usually the user's own folders are not like that, but some are: one
// that was shared, moved to another drive, or opened up by another program.
// The trial before each start finds them, and this closes them to the cage
// when the user says so.

func same(a, b string) bool { return within(a, b) && within(b, a) }

// ShutSeen closes the folders that the last trial could look into, or takes
// that back. The work goes on after it returns.
func (h *Hub) ShutSeen(id string, on bool) error {
	p := h.store.Plugin(id).Project
	if p == nil || h.opt.Fence == nil {
		return problem("还没选项目文件夹。", "No project folder is chosen yet.")
	}
	if on && len(p.Sees) == 0 || !on && len(p.Shut) == 0 {
		return nil
	}
	what := "shut"
	if !on {
		what = "unshut"
	}
	return h.work(id, what, func() error {
		now := *p
		if !on {
			if err := h.unshut(p.Shut); err != nil {
				return err
			}
			// They are closed to all plugins, or to none.
			for other, q := range h.projectsNow() {
				if other != id {
					h.keepShut(other, slices.DeleteFunc(slices.Clone(q.Shut), func(d string) bool { return has(p.Shut, d) }), q.Sees)
				}
			}
			now.Shut = nil
			return h.tryAgain(id, &now)
		}
		asked := now.Sees
		if err := h.shut(asked); err != nil {
			h.unshut(asked)
			return err
		}
		for _, d := range asked {
			if !has(now.Shut, d) {
				now.Shut = append(slices.Clip(now.Shut), d)
			}
		}
		err := h.tryAgain(id, &now)
		if err != nil { // such as when the plugin's own program lies in there
			h.unshut(asked)
			return err
		}
		if slices.ContainsFunc(asked, func(d string) bool { return has(now.Sees, d) }) {
			return problem("有的文件夹没挡住，它还是看得到，列在下面。原因在日志里。", "Some of the folders could not be closed, and it can still look into them. They are listed below, and the log has the reason.")
		}
		return nil
	})
}

func has(l []string, d string) bool {
	return slices.ContainsFunc(l, func(e string) bool { return same(e, d) })
}

func (h *Hub) keepShut(id string, shut, sees []string) error {
	return h.store.Update(id, func(c *PluginConfig) {
		if c.Project != nil {
			now := *c.Project
			now.Shut, now.Sees = shut, sees
			c.Project = &now
		}
	})
}

// tryAgain makes the trial with the folders as they are now, and keeps what it
// found.
func (h *Hub) tryAgain(id string, p *Project) error {
	var err error
	if h.projectable(id) {
		var need []string
		if exe := h.program(id, p, false); exe != "" {
			need = []string{exe}
		}
		err = h.check(id, p, need)
	} else if pl := h.plug(id); pl != nil {
		err = h.readyHeld(pl, p)
	}
	if err != nil {
		return err
	}
	return h.keepShut(id, p.Shut, p.Sees)
}

// shut closes folders to every cage, but not what the programs in one need.
func (h *Hub) shut(dirs []string) error {
	but := []string{filepath.Join(h.opt.DataDir, "cage"), filepath.Join(h.opt.DataDir, "data")}
	for id, p := range h.projectsNow() {
		but = append(but, p.Folder)
		if h.projectable(id) {
			if exe := h.program(id, p, false); exe != "" {
				but = append(but, blender.Home(exe))
			}
		}
	}
	home, _ := os.UserHomeDir()
	for _, d := range dirs {
		h.Log.Print(fmt.Sprintf("closing %s to programs in a project folder; its rights were %s", d, h.opt.Fence.Rights(d)))
		if err := h.opt.Fence.Shut(d, !same(d, home), but); err != nil && !errors.Is(err, fs.ErrNotExist) {
			if errors.Is(err, fs.ErrPermission) {
				return problem("“"+d+"”的权限不归你改，多半是管理员设的，所以挡不住。", d+" is not yours to change, most likely because an administrator set it up, so it cannot be closed.")
			}
			return err
		}
	}
	return nil
}

// shutToo is for a plugin that has another project folder now: what was in the
// old one is an ordinary part of the user's folders again.
func (h *Hub) shutToo(id string, p *Project) {
	if len(p.Shut) > 0 {
		if err := h.shut(p.Shut); err != nil {
			h.Log.Print(id + ": project folder: " + err.Error())
		}
	}
}

func (h *Hub) unshut(dirs []string) error {
	var all []error
	for _, d := range dirs {
		if err := h.opt.Fence.Unshut(d); err != nil && !errors.Is(err, fs.ErrNotExist) {
			all = append(all, err)
		}
	}
	return errors.Join(all...)
}

// afterwards is for when a plugin stops using a project folder: folders that
// no other plugin wants closed are as before.
func (h *Hub) afterwards(id string, p *Project) error {
	open := slices.Clone(p.Shut)
	for other, q := range h.projectsNow() {
		if other != id {
			open = slices.DeleteFunc(open, func(d string) bool { return has(q.Shut, d) })
		}
	}
	return h.unshut(open)
}

// about tells the AI what it cannot read.
func about(p *Project) string {
	if len(p.Sees) == 0 {
		return " and to read the user's own folders"
	}
	return " and to read most of the user's own folders (it can read " + strings.Join(p.Sees, ", ") + ")"
}
