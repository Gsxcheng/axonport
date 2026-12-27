package cage

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

// Fits says whether a folder can be held. The rules go by names, so any drive
// will do.
func Fits(dir string) error {
	_, err := canonical(dir)
	return err
}

// canonical is the name that the system itself has for a folder, with every
// link followed and in the letters it was made with. The rules compare those.
func canonical(dir string) (string, error) {
	f, err := os.Open(dir)
	if err != nil {
		return "", err
	}
	defer f.Close()
	if i, err := f.Stat(); err != nil || !i.IsDir() {
		return "", fmt.Errorf("%s is not a folder", dir)
	}
	return named(f)
}

func named(f *os.File) (string, error) {
	b := make([]byte, 1024)
	const getPath = 50 // F_GETPATH
	if _, _, e := syscall.Syscall(syscall.SYS_FCNTL, f.Fd(), getPath, uintptr(unsafe.Pointer(&b[0]))); e != 0 {
		return "", e
	}
	s, _, _ := strings.Cut(string(b), "\x00")
	if !filepath.IsAbs(s) || s == "/" {
		return "", fmt.Errorf("%s has no name", f.Name())
	}
	return s, nil
}

// Open lets the cage use the folder and all that is ever in it. It returns
// what this user cannot change either, such as files of an administrator.
func (id ID) Open(dir string) (left []string, err error) {
	real, err := canonical(dir)
	if err != nil {
		return nil, err
	}
	folders.Lock()
	if folders.of[id] == nil {
		folders.of[id] = map[string]bool{}
	}
	folders.of[id][real] = true
	folders.Unlock()
	me := uint32(os.Getuid())
	filepath.WalkDir(real, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		if i, err := d.Info(); err == nil {
			if s, ok := i.Sys().(*syscall.Stat_t); ok && s.Uid != me && syscall.Access(p, 2) != nil {
				rel, _ := filepath.Rel(real, p)
				left = append(left, rel)
				if d.IsDir() {
					return fs.SkipDir
				}
			}
		}
		return nil
	})
	return left, nil
}

// Lend lets the cage read a program that lies in the user's own folders: a
// file, or a folder with all that is in it.
func (id ID) Lend(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	real, err := named(f)
	if err != nil {
		return err
	}
	folders.Lock()
	defer folders.Unlock()
	if folders.lent[id] == nil {
		folders.lent[id] = map[string]bool{}
	}
	folders.lent[id][real] = true
	return nil
}

// Close shuts the folder again for what is started from now on.
func (id ID) Close(dir string) error {
	real, err := canonical(dir)
	if errors.Is(err, fs.ErrNotExist) {
		real = dir
	} else if err != nil {
		return err
	}
	folders.Lock()
	defer folders.Unlock()
	delete(folders.of[id], real)
	return nil
}

// Add has nothing to do: a folder is open with all that comes into it.
func (ID) Add(string, []string) error { return nil }

// Room is a folder that only the user and the cage can open, for what programs
// in it need beside the project.
func (id ID) Room() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(id))
	dir := filepath.Join(home, "Library", "Application Support", "axonport-rooms", hex.EncodeToString(sum[:6]))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	if i, err := os.Lstat(dir); err != nil || !i.IsDir() {
		return "", fmt.Errorf("%s is not a folder", dir)
	}
	_, err = id.Open(dir)
	return dir, err
}

// own lists the folders that the system gives every user for themselves.
func own() (out []string) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	for _, d := range []string{"Desktop", "Documents", "Downloads", "Pictures", "Movies", "Music", "Library"} {
		out = append(out, filepath.Join(home, d))
	}
	return out
}
