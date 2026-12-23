// Package fetch brings the files of a plugin into an empty folder: from a zip,
// from files sent by the page, or from a Git address. It only writes files and
// never runs anything from them.
package fetch

import (
	"archive/zip"
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"hub.local/internal/dial"
	"hub.local/internal/plugin"
	"hub.local/internal/proc"
)

const (
	MaxFiles = 20000
	MaxSize  = 300 << 20
	maxZip   = 200 << 20
)

// Folder takes files in, one by one, and keeps each of them inside.
type Folder struct {
	Dir   string
	files int
	size  int64
	seen  map[string]bool
}

func NewFolder(dir string) *Folder { return &Folder{Dir: dir, seen: map[string]bool{}} }

// Left out: other people's history and caches, which nobody would look at.
var skip = []string{".git", ".venv", "__pycache__"}

func tooBig() error {
	return plugin.NewProblem("文件太多或太大了，插件最多 2000 个文件、64 MB。", "There are too many files. A plugin holds at most 2000 files and 64 MB.")
}

func badName(name string) error {
	return plugin.NewProblem("里面有一个名字不对的文件，没有放进来："+name, "It holds a file with a name that is not allowed: "+name)
}

// clean turns a name from outside into a path inside the folder.
func clean(name string) (string, bool) {
	name = strings.ReplaceAll(name, `\`, "/")
	if !fs.ValidPath(name) || strings.ContainsAny(name, ":*?\"<>|\x00\r\n") {
		return "", false
	}
	for _, p := range strings.Split(name, "/") {
		if strings.HasSuffix(p, ".") || strings.HasSuffix(p, " ") {
			return "", false // Windows would drop the end and mean another file
		}
	}
	p := filepath.FromSlash(name)
	return p, filepath.IsLocal(p)
}

// Add writes one file. name uses slashes and is relative.
func (f *Folder) Add(name string, r io.Reader) error {
	p, ok := clean(name)
	if !ok {
		return badName(name)
	}
	if slices.ContainsFunc(strings.Split(filepath.ToSlash(p), "/"), func(x string) bool { return slices.Contains(skip, strings.ToLower(x)) }) {
		return nil
	}
	if k := strings.ToLower(p); f.seen[k] {
		return badName(name)
	} else {
		f.seen[k] = true
	}
	if f.files++; f.files > MaxFiles {
		return tooBig()
	}
	to := filepath.Join(f.Dir, p)
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	w, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	n, err := io.Copy(w, io.LimitReader(r, MaxSize-f.size+1))
	if err2 := w.Close(); err == nil {
		err = err2
	}
	if f.size += n; f.size > MaxSize {
		return tooBig()
	}
	return err
}

// Zip unpacks an archive. Links are left out. It returns the archive's
// comment, in which GitHub puts the commit.
func (f *Folder) Zip(r io.ReaderAt, size int64) (string, error) {
	z, err := zip.NewReader(r, size)
	if err != nil {
		return "", plugin.NewProblem("这个压缩包打不开，要 .zip 格式的。", "This archive cannot be opened. It has to be a .zip file.")
	}
	for _, e := range z.File {
		if !e.Mode().IsRegular() {
			continue
		}
		if e.Flags&1 != 0 {
			return "", plugin.NewProblem("这个压缩包有密码，先解压再选文件夹。", "This archive has a password. Unpack it and choose the folder.")
		}
		rc, err := e.Open()
		if err != nil {
			return "", err
		}
		err = f.Add(strings.TrimSuffix(e.Name, "/"), rc)
		rc.Close()
		if err != nil {
			return "", err
		}
	}
	return z.Comment, nil
}

// Address is where a plugin comes from.
type Address struct {
	URL  string // https://host/owner/repo
	Ref  string // branch, tag or commit; empty for the usual one
	Path string // folder inside
}

var (
	refRe  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]*$`)
	hashRe = regexp.MustCompile(`^[0-9a-f]{40}([0-9a-f]{24})?$`)
)

// ParseAddress reads what people copy from a browser: the address of a
// repository or of a folder in one, with or without .git, and owner/repo.
func ParseAddress(s string) (Address, error) {
	bad := plugin.NewProblem("这个地址读不懂，要像 https://github.com/作者/仓库 这样。", "The address must look like https://github.com/owner/repo.")
	s = strings.TrimSpace(s)
	if rest, ok := strings.CutPrefix(s, "git@"); ok { // git@host:owner/repo
		s = "https://" + strings.Replace(rest, ":", "/", 1)
	}
	if strings.Count(s, "/") == 1 && !strings.Contains(s, ":") {
		s = "github.com/" + s
	}
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" || !strings.Contains(u.Host, ".") || u.RawQuery != "" {
		return Address{}, bad
	}
	if u.User != nil {
		return Address{}, plugin.NewProblem("地址里别带账号或 token，去掉再试。", "Leave the account or token out of the address.")
	}
	parts := strings.FieldsFunc(u.Path, func(r rune) bool { return r == '/' })
	a := Address{Path: strings.Trim(u.Fragment, "/")}
	for i, p := range parts {
		// …/tree/<ref>/<folder> on GitHub, …/-/tree/… on GitLab, …/src/branch/… on Gitea
		if i >= 2 && (p == "tree" || p == "blob" || p == "src") && i+1 < len(parts) {
			rest := parts[i+1:]
			if p == "src" && rest[0] == "branch" && len(rest) > 1 {
				rest = rest[1:]
			}
			a.Ref, a.Path = rest[0], strings.Join(rest[1:], "/")
			if parts[i-1] == "-" {
				i--
			}
			parts = parts[:i]
			break
		}
	}
	if len(parts) < 2 {
		return Address{}, bad
	}
	parts[len(parts)-1] = strings.TrimSuffix(parts[len(parts)-1], ".git")
	a.Path = strings.TrimSuffix(strings.TrimSuffix(a.Path, plugin.ManifestName), "/")
	if a.Ref != "" && !refRe.MatchString(a.Ref) {
		return Address{}, bad
	}
	if a.Path != "" {
		if _, ok := clean(a.Path); !ok {
			return Address{}, bad
		}
	}
	a.URL = "https://" + strings.ToLower(u.Host) + "/" + strings.Join(parts, "/")
	return a, nil
}

func (a Address) String() string {
	s := a.URL
	if a.Ref != "" {
		s += "/tree/" + a.Ref
		if a.Path != "" {
			s += "/" + a.Path
		}
	} else if a.Path != "" {
		s += "#" + a.Path
	}
	return s
}

// GitHub is replaced by tests.
var GitHub = "https://github.com"

var errMissing = errors.New("not found")

// Get downloads the files at an address and returns the commit they are from.
// Public repositories on GitHub need no Git on this computer.
func Get(ctx context.Context, a Address, dir string) (string, error) {
	return GetVia(ctx, "", a, dir)
}

// GetVia is Get through a mirror whose address goes before the usual one. Only
// for files that are checked afterwards.
func GetVia(ctx context.Context, mirror string, a Address, dir string) (string, error) {
	if repo, ok := strings.CutPrefix(a.URL, "https://github.com/"); ok {
		commit, err := archive(ctx, mirror, repo, a.Ref, dir)
		if mirror != "" {
			return commit, err
		}
		if !errors.Is(err, errMissing) {
			return commit, err
		}
		// A private one, perhaps, which Git may have the login for.
		if _, err := proc.Look("git"); err != nil {
			return "", plugin.NewProblem("找不到这个仓库。地址写对了吗？如果是私有仓库，要先装 Git 并登录。",
				"There is no such repository. A private one needs Git, signed in, on this computer.")
		}
	}
	return clone(ctx, a, dir)
}

func offline(err error) error {
	return plugin.NewProblem("下载不下来，检查一下网络，或在设置里填代理："+err.Error(), "The download failed. Check the network or proxy: "+err.Error())
}

func archive(ctx context.Context, mirror, repo, ref, dir string) (string, error) {
	if ref == "" {
		ref = "HEAD"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, mirror+GitHub+"/"+repo+"/archive/"+ref+".zip", nil)
	if err != nil {
		return "", err
	}
	resp, err := dial.Client().Do(req)
	if err != nil {
		return "", offline(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return "", errMissing
	}
	if resp.StatusCode != http.StatusOK {
		return "", offline(errors.New(resp.Status))
	}
	tmp, err := os.CreateTemp("", "plugin-*.zip")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	n, err := io.Copy(tmp, io.LimitReader(resp.Body, maxZip+1))
	if err != nil {
		return "", offline(err)
	}
	if n > maxZip {
		return "", tooBig()
	}
	commit, err := NewFolder(dir).Zip(tmp, n)
	if !hashRe.MatchString(commit) {
		commit = ""
	}
	return commit, err
}

// clone uses the Git of this computer, with everything switched off that a
// repository could use to run something.
func clone(ctx context.Context, a Address, dir string) (string, error) {
	git, err := proc.Look("git")
	if err != nil {
		return "", plugin.NewProblem("这个地址要用 Git 下载，电脑上还没有装 Git。", "This address needs Git, which is not on this computer.")
	}
	to := filepath.Join(dir, "repo")
	run := func(args ...string) ([]byte, error) {
		c := exec.CommandContext(ctx, git, append([]string{"-c", "core.symlinks=false", "-c", "core.autocrlf=false", "-c", "core.hooksPath=" + filepath.Join(dir, "none"),
			"-c", "protocol.allow=never", "-c", "protocol.https.allow=always"}, args...)...)
		c.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_LFS_SKIP_SMUDGE=1")
		for k, v := range dial.Env() {
			c.Env = append(c.Env, k+"="+v)
		}
		c.WaitDelay = 5 * time.Second
		proc.Hide(c)
		return c.CombinedOutput()
	}
	args := []string{"clone", "--quiet", "--depth", "1", "--no-recurse-submodules"}
	if a.Ref != "" {
		args = append(args, "--branch", a.Ref)
	}
	if out, err := run(append(args, "--", a.URL, to)...); err != nil {
		lines := strings.Split(strings.TrimSpace(string(out)), "\n")
		last := lines[len(lines)-1]
		return "", plugin.NewProblem("Git 下载失败："+last, "Git could not fetch it: "+last)
	}
	out, _ := run("-C", to, "rev-parse", "HEAD")
	commit := strings.TrimSpace(string(out))
	if !hashRe.MatchString(commit) {
		commit = ""
	}
	return commit, os.RemoveAll(filepath.Join(to, ".git"))
}

// Plugins lists the folders below dir that hold a plugin, as paths with
// slashes. When dir is a plugin itself, or holds nothing but one folder that
// is, that is the only one.
func Plugins(dir, only string) ([]string, error) {
	var out []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		rel = filepath.ToSlash(rel)
		if !d.IsDir() {
			return nil
		}
		if rel != "." && (strings.HasPrefix(d.Name(), ".") || d.Name() == "node_modules" || strings.Count(rel, "/") > 5) {
			return filepath.SkipDir
		}
		if info, err := os.Lstat(filepath.Join(p, plugin.ManifestName)); err == nil && info.Mode().IsRegular() {
			out = append(out, rel)
			return filepath.SkipDir
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if only = strings.Trim(only, "/"); only != "" {
		out = slices.DeleteFunc(out, func(p string) bool {
			// The first folder is the one that archives are packed in.
			_, inner, _ := strings.Cut(p+"/", "/")
			inner = strings.TrimSuffix(inner, "/")
			return inner != only && !strings.HasPrefix(inner+"/", only+"/")
		})
	}
	if len(out) == 0 {
		return nil, plugin.NewProblem(fmt.Sprintf("里面没有 %s，这不是 AxonPort 的插件。如果是普通的 MCP，用「填一条命令」，照它的说明填。", plugin.ManifestName),
			fmt.Sprintf("There is no %s in it, so it is no AxonPort plugin. For an ordinary MCP server use \"Enter a command\" with the command from its instructions.", plugin.ManifestName))
	}
	return out, nil
}

// Head asks which commit an address is at, without downloading it. An empty
// answer means that this cannot be told, or that the address names a commit.
func Head(ctx context.Context, a Address) (string, error) {
	if hashRe.MatchString(a.Ref) {
		return a.Ref, nil
	}
	at := a.URL
	if repo, ok := strings.CutPrefix(a.URL, "https://github.com/"); ok {
		at = GitHub + "/" + repo
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, at+".git/info/refs?service=git-upload-pack", nil)
	if err != nil {
		return "", err
	}
	resp, err := dial.Client().Do(req)
	if err != nil {
		return "", offline(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK { // private, perhaps: the download asks Git
		return "", nil
	}
	return head(io.LimitReader(resp.Body, 32<<20), a.Ref)
}

// head reads the list of references that a Git server gives first: lines that
// begin with their length as four hex digits, and hold a commit and a name.
func head(r io.Reader, ref string) (string, error) {
	want := map[string]int{"refs/heads/" + ref: 2, "refs/tags/" + ref + "^{}": 3, "refs/tags/" + ref: 1}
	if ref == "" {
		want = map[string]int{"HEAD": 3}
	}
	found, best := "", 0
	b := bufio.NewReader(r)
	size := make([]byte, 4)
	for {
		if _, err := io.ReadFull(b, size); err != nil {
			break
		}
		n, err := strconv.ParseUint(string(size), 16, 16)
		if err != nil {
			return "", nil // no Git server
		}
		if n < 4 {
			continue // a pause between two parts
		}
		line := make([]byte, n-4)
		if _, err := io.ReadFull(b, line); err != nil {
			break
		}
		text, _, _ := strings.Cut(strings.TrimRight(string(line), "\n"), "\x00")
		commit, name, _ := strings.Cut(text, " ")
		if w := want[name]; w > best && hashRe.MatchString(commit) {
			if found, best = commit, w; w == 3 {
				break
			}
		}
	}
	return found, nil
}
