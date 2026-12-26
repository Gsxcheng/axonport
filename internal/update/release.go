// Package update brings this program up to date from the releases of its
// repository: it looks for a new version, checks where it comes from, puts it
// in place of the running one, and goes back when the new one does not start.
package update

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"hub.local/internal/brand"
	"hub.local/internal/plugin"
)

// The files of a release that this package reads.
const (
	ReleaseFile = "update.json"
	ProofFile   = "provenance.json"
	File        = brand.ID + "-windows-amd64.exe"
	MacFile     = brand.ID + "-macos.zip"
)

// Page is where people find the releases.
const Page = repository + "/releases"

// Release is update.json.
type Release struct {
	Version string      `json:"version"`
	Date    string      `json:"date"`
	Notes   plugin.Text `json:"notes"`
	File    string      `json:"file"`
	Size    int64       `json:"size"`
	SHA256  string      `json:"sha256"`
	Mac     *Part       `json:"mac,omitempty"` // the above is for Windows
}

// Part is the file for another system.
type Part struct {
	File   string `json:"file"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

var versionRe = regexp.MustCompile(`^(\d{1,6})\.(\d{1,6})\.(\d{1,6})$`)

// newer says whether a is a later version than b.
func newer(a, b string) bool {
	x, y := versionRe.FindStringSubmatch(a), versionRe.FindStringSubmatch(b)
	if x == nil || y == nil {
		return false
	}
	for i := 1; i < 4; i++ {
		m, _ := strconv.Atoi(x[i])
		n, _ := strconv.Atoi(y[i])
		if m != n {
			return m > n
		}
	}
	return false
}

// Notes takes what changed in a version out of CHANGELOG.md.
func Notes(log, version string) (plugin.Text, error) {
	_, rest, ok := strings.Cut("\n"+strings.ReplaceAll(log, "\r\n", "\n"), "\n## "+version+"\n")
	if !ok {
		return nil, errors.New("CHANGELOG.md says nothing about " + version)
	}
	rest, _, _ = strings.Cut(rest, "\n## ")
	out := plugin.Text{}
	for _, part := range strings.Split("\n"+rest, "\n### ")[1:] {
		head, text, _ := strings.Cut(part, "\n")
		if l := map[string]string{"中文": "zh", "English": "en"}[strings.TrimSpace(head)]; l != "" {
			out[l] = strings.TrimSpace(text)
		}
	}
	if out["zh"] == "" || out["en"] == "" {
		return nil, errors.New("CHANGELOG.md needs both languages for " + version)
	}
	return out, nil
}

var errNone = errors.New("no release")

// get reads a small file, through the user's mirror first when there is one.
func (u *Updater) get(ctx context.Context, path string, max int64) ([]byte, error) {
	r, err := u.open(ctx, path)
	if err != nil {
		return nil, err
	}
	defer r.Body.Close()
	b, err := io.ReadAll(io.LimitReader(r.Body, max+1))
	if err != nil {
		return nil, errNet{err}
	}
	if int64(len(b)) > max {
		return nil, errors.New(path + " is too large")
	}
	return b, nil
}

func (u *Updater) open(ctx context.Context, path string) (*http.Response, error) {
	try := func(prefix string) (*http.Response, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, prefix+u.opt.From+path, nil)
		if err != nil {
			return nil, err
		}
		r, err := u.opt.Client().Do(req)
		if err != nil {
			return nil, errNet{err}
		}
		if r.StatusCode == http.StatusOK {
			return r, nil
		}
		r.Body.Close()
		if r.StatusCode == http.StatusNotFound {
			return nil, errNone
		}
		return nil, errNet{fmt.Errorf("%s: %s", req.URL.Host, r.Status)}
	}
	if p := u.opt.Prefix(); p != "" {
		if r, err := try(p); err == nil || ctx.Err() != nil {
			return r, err
		} else {
			u.opt.Log("update: the mirror did not answer: " + err.Error())
		}
	}
	return try("")
}

// errNet means that something on the way did not answer.
type errNet struct{ error }

func (e errNet) Unwrap() error { return e.error }

// errProof means that a file is there but nothing shows that it is ours.
type errProof struct{ error }

func (e errProof) Unwrap() error { return e.error }

// latest finds the newest release and checks that it is what it says. nil means
// that there is none that is newer than this program.
func (u *Updater) latest(ctx context.Context) (*Release, []byte, error) {
	b, err := u.get(ctx, "/latest/download/"+ReleaseFile, 1<<20)
	if errors.Is(err, errNone) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	var r Release
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, nil, errors.New(ReleaseFile + ": " + err.Error()) // a page of the mirror, perhaps
	}
	if !newer(r.Version, u.opt.Version) {
		return nil, nil, nil
	}
	proof, err := u.get(ctx, "/download/v"+r.Version+"/"+ProofFile, 4<<20)
	if errors.Is(err, errNone) {
		return nil, nil, errProof{errors.New("the release has no proof")}
	}
	if err != nil {
		return nil, nil, err
	}
	// The proof is for the tag of this very version, so an old release cannot
	// pass as a new one.
	if err := u.opt.Prove(proof, fmt.Sprintf("%x", sha256.Sum256(b)), refOf(r.Version)); err != nil {
		return nil, nil, errProof{err}
	}
	if !r.part() {
		return nil, nil, nil // nothing for this system in it
	}
	if r.File != mine || r.Size <= 0 || r.Size > 200<<20 || len(r.SHA256) != 64 {
		return nil, nil, errors.New(ReleaseFile + " does not fit this program")
	}
	return &r, proof, nil
}
