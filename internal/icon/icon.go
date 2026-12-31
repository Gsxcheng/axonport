// Package icon finds the pictures by which people know a program: the one that
// the program itself brought to this computer, and the one that an account on
// GitHub shows. They belong to their makers, so none of them is kept in our
// repository, and they are only made smaller, never drawn over.
package icon

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"hub.local/internal/dial"
)

const (
	Side    = 96 // pixels, twice what the page shows
	most    = 2 << 20
	mostPix = 2048 // on one side: a small file can unpack to a huge picture
)

// Program is what to look for on this computer. The first that has a picture
// counts: Files, then Names, then the Extension.
type Program struct {
	Names     []string // as the start menu, the Dock or the desktop show it; may hold *
	Files     []string // the program itself
	Extension string   // publisher.name in VS Code and the editors made from it
	Own       string   // or a picture that lies here; nothing else is looked at then
}

// app is an installed program. picture may only be called while the list is there.
type app struct {
	name    string
	picture func() []byte // nil when it has none
}

// Look gives the picture of each program as soon as it has it, and in the end
// nil for those without one.
func Look(list []Program, give func(i int, b []byte)) {
	done := make([]bool, len(list))
	take := func(i int, b []byte) bool {
		if !done[i] && b != nil {
			if b, err := Clean(b); err == nil {
				done[i] = true
				give(i, b)
			}
		}
		return done[i]
	}
	for i, p := range list {
		if p.Own != "" {
			take(i, read(p.Own))
		}
		for _, f := range p.Files {
			if s, err := os.Stat(f); err == nil && !s.IsDir() && take(i, ofFile(f)) {
				break
			}
		}
	}
	apps(func(have []app) {
		// The newest of several comes first: Photoshop 2026 before 2025.
		slices.SortFunc(have, func(a, b app) int { return strings.Compare(b.name, a.name) })
		for i, p := range list {
			for _, n := range p.Names {
				for _, a := range have {
					if ok, _ := path.Match(strings.ToLower(n), strings.ToLower(a.name)); ok && !done[i] {
						take(i, a.picture())
					}
				}
			}
		}
	})
	for i, p := range list {
		if !done[i] && p.Extension != "" {
			take(i, extension(p.Extension))
		}
		if !done[i] {
			give(i, nil)
		}
	}
}

// extension reads the icon of an editor's extension, which its maker packed
// with it.
func extension(id string) []byte {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	found, _ := filepath.Glob(filepath.Join(home, ".*", "extensions", id+"-*"))
	slices.Reverse(found)
	for _, dir := range found {
		var m struct {
			Icon string `json:"icon"`
		}
		b, err := os.ReadFile(filepath.Join(dir, "package.json"))
		if err != nil || json.Unmarshal(b, &m) != nil || !filepath.IsLocal(filepath.FromSlash(m.Icon)) {
			continue
		}
		if b := read(filepath.Join(dir, filepath.FromSlash(m.Icon))); b != nil {
			return b
		}
	}
	return nil
}

func read(name string) []byte {
	f, err := os.Open(name)
	if err != nil {
		return nil
	}
	defer f.Close()
	if s, err := f.Stat(); err != nil || !s.Mode().IsRegular() || s.Size() > most {
		return nil
	}
	b, _ := io.ReadAll(io.LimitReader(f, most))
	return b
}

var errPicture = errors.New("this is no picture that can be shown")

// Clean reads a PNG, JPEG or GIF and writes it again, no larger than needed.
// What comes out holds nothing but the picture. Drawings with code in them
// (SVG) are not read.
func Clean(b []byte) ([]byte, error) {
	c, _, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	if len(b) > most || c.Width < 8 || c.Height < 8 || c.Width > mostPix || c.Height > mostPix {
		return nil, errPicture
	}
	m, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	return pack(m)
}

func pack(m image.Image) ([]byte, error) {
	m = shrink(m)
	if empty(m) {
		return nil, errPicture
	}
	var out bytes.Buffer
	err := png.Encode(&out, m)
	return out.Bytes(), err
}

func empty(m image.Image) bool {
	r := m.Bounds()
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if _, _, _, a := m.At(x, y).RGBA(); a > 0 {
				return false
			}
		}
	}
	return true
}

// shrink takes the mean of the pixels that fall together, and keeps the shape.
func shrink(m image.Image) image.Image {
	r := m.Bounds()
	w, h := r.Dx(), r.Dy()
	if w <= Side && h <= Side {
		return m
	}
	by := float64(max(w, h)) / Side
	tw, th := max(int(float64(w)/by+.5), 1), max(int(float64(h)/by+.5), 1)
	out := image.NewRGBA64(image.Rect(0, 0, tw, th))
	for y := range th {
		y0, y1 := y*h/th, max((y+1)*h/th, y*h/th+1)
		for x := range tw {
			x0, x1 := x*w/tw, max((x+1)*w/tw, x*w/tw+1)
			var sum [4]uint64
			for sy := y0; sy < y1; sy++ {
				for sx := x0; sx < x1; sx++ {
					cr, cg, cb, ca := m.At(r.Min.X+sx, r.Min.Y+sy).RGBA()
					sum[0], sum[1], sum[2], sum[3] = sum[0]+uint64(cr), sum[1]+uint64(cg), sum[2]+uint64(cb), sum[3]+uint64(ca)
				}
			}
			n := uint64((y1 - y0) * (x1 - x0))
			out.SetRGBA64(x, y, color.RGBA64{R: uint16(sum[0] / n), G: uint16(sum[1] / n), B: uint16(sum[2] / n), A: uint16(sum[3] / n)})
		}
	}
	return out
}

// ErrNone means that there is no such picture, not that it cannot be had now.
var ErrNone = errors.New("no such picture")

// Get loads a picture from GitHub, and from nowhere else: it follows no address
// that leads away from there.
func Get(ctx context.Context, address string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	first := req.URL.Hostname()
	c := dial.Client()
	c.CheckRedirect = func(r *http.Request, via []*http.Request) error {
		if n := r.URL.Hostname(); len(via) > 3 || n != first && (r.URL.Scheme != "https" || !strings.HasSuffix(n, ".githubusercontent.com")) {
			return errors.New("leads to " + n)
		}
		return nil
	}
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, ErrNone
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", req.URL.Host, resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, most+1))
	if err != nil {
		return nil, err
	}
	if b, err = Clean(b); err != nil {
		return nil, ErrNone
	}
	return b, nil
}
