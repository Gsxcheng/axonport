package pair

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"hub.local/internal/proc"
)

// Runner is how a helper starts commands: in its folder, held there.
type Runner struct {
	Folder string                          // where they run
	Temp   string                          // open to them too; scripts go here
	Logs   string                          // where their output is kept, outside
	Env    map[string]string               // what the cage needs, such as another home
	Enter  func(*exec.Cmd) (func(), error) // into the cage; nil only in tests
	Log    func(string)
}

// Job is one command and what became of it.
type Job struct {
	ID       string    `json:"job"`
	Command  string    `json:"command"`
	Shell    string    `json:"shell"`
	Dir      string    `json:"dir,omitempty"` // under the folder
	From     string    `json:"from"`          // the computer that asked
	State    string    `json:"state"`         // running, done, failed, stopped, timeout
	Exit     *int      `json:"exitCode,omitempty"`
	Started  time.Time `json:"started"`
	Ended    time.Time `json:"ended,omitzero"`
	Took     float64   `json:"seconds,omitempty"`
	Problem  string    `json:"problem,omitempty"`
	log      string
	p        *proc.Proc
	finished chan struct{}
}

type Jobs struct {
	r    Runner
	mu   sync.Mutex
	list []*Job
	n    int
}

const maxJobs = 200 // kept, the oldest go first

func NewJobs(r Runner) *Jobs { return &Jobs{r: r} }

// Shells are those that a command may be given to here, the default first.
func Shells() []string {
	if runtime.GOOS == "windows" {
		return []string{"cmd", "powershell"}
	}
	return []string{"sh"}
}

// script writes the command as a file, so that nothing on the way changes how
// it is read, and says how to run it.
func script(dir, id, shell, command string) ([]string, error) {
	var name, body string
	var run []string
	switch shell {
	case "cmd":
		// Code page 65001 makes the output UTF-8 also on a Chinese Windows.
		name, body = id+".cmd", "@echo off\r\nchcp 65001 >nul\r\n"+strings.ReplaceAll(command, "\n", "\r\n")+"\r\n"
		run = []string{"cmd.exe", "/d", "/c", filepath.Join(dir, name)}
	case "powershell":
		// With the mark in front, Windows PowerShell 5 reads the file as UTF-8.
		name, body = id+".ps1", "\ufeff[Console]::OutputEncoding = [Text.Encoding]::UTF8\r\n$ProgressPreference = 'SilentlyContinue'\r\n"+command+"\r\nexit $LASTEXITCODE\r\n"
		run = []string{"powershell.exe", "-NoLogo", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", filepath.Join(dir, name)}
	case "sh":
		name, body = id+".sh", command+"\n"
		run = []string{"/bin/sh", filepath.Join(dir, name)}
	default:
		return nil, fmt.Errorf("the shell %q does not exist here; use one of %s", shell, strings.Join(Shells(), ", "))
	}
	return run, os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644)
}

// Start begins a command. It does not wait for it.
func (j *Jobs) Start(command, shell, dir, from string, most time.Duration) (*Job, error) {
	if strings.TrimSpace(command) == "" {
		return nil, errors.New("the command is empty")
	}
	if shell == "" {
		shell = Shells()[0]
	}
	if !slices.Contains(Shells(), shell) {
		return nil, fmt.Errorf("the shell %q does not exist on this computer; use one of %s", shell, strings.Join(Shells(), ", "))
	}
	where := j.r.Folder
	if dir != "" {
		rel, err := inside(dir)
		if err != nil {
			return nil, err
		}
		where = filepath.Join(j.r.Folder, rel)
		if i, err := os.Stat(where); err != nil || !i.IsDir() {
			return nil, fmt.Errorf("the folder %s is not in the work folder", dir)
		}
	}
	j.mu.Lock()
	j.n++
	id := fmt.Sprintf("j%d-%d", time.Now().Unix()%100000, j.n)
	j.mu.Unlock()
	if err := os.MkdirAll(j.r.Logs, 0o700); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(j.r.Temp, 0o700); err != nil {
		return nil, err
	}
	run, err := script(j.r.Temp, id, shell, command)
	if err != nil {
		return nil, err
	}
	logFile := filepath.Join(j.r.Logs, id+".log")
	out, err := os.OpenFile(logFile, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return nil, err
	}
	env := map[string]string{"SSH_AUTH_SOCK": "", "DBUS_SESSION_BUS_ADDRESS": "", "AXONPORT_JOB": id}
	for k, v := range j.r.Env {
		env[k] = v
	}
	s := proc.Spec{Command: run[0], Args: run[1:], Dir: where, Env: env, Stdout: out, Stderr: out, Enter: j.r.Enter}
	if runtime.GOOS == "windows" {
		if c := os.Getenv("ComSpec"); c != "" && shell == "cmd" {
			s.Command = c
		}
	}
	p, err := proc.Start(s)
	if err != nil {
		out.Close()
		return nil, err
	}
	p.Stdin.Close() // nobody types into it
	job := &Job{ID: id, Command: command, Shell: shell, Dir: dir, From: from, State: "running", Started: time.Now(), log: logFile, p: p, finished: make(chan struct{})}
	j.mu.Lock()
	j.list = append(j.list, job)
	if len(j.list) > maxJobs {
		old := j.list[0]
		if old.State != "running" {
			j.list = j.list[1:]
			os.Remove(old.log)
		}
	}
	j.mu.Unlock()
	if j.r.Log != nil {
		j.r.Log(fmt.Sprintf("job %s for %s: %s", id, from, firstLine(command)))
	}
	go func() {
		var timer <-chan time.Time
		if most > 0 {
			timer = time.After(most)
		}
		timedOut := false
		select {
		case <-p.Done():
		case <-timer:
			timedOut = true
			p.Stop(0)
		}
		<-p.Done()
		out.Close()
		code := -1
		var ee *exec.ExitError
		if err := p.Err(); err == nil {
			code = 0
		} else if errors.As(err, &ee) {
			code = ee.ExitCode()
		}
		j.mu.Lock()
		job.Ended = time.Now()
		job.Took = job.Ended.Sub(job.Started).Round(100 * time.Millisecond).Seconds()
		switch {
		case job.State == "stopped":
		case timedOut:
			job.State = "timeout"
		case code == 0:
			job.State = "done"
		default:
			job.State = "failed"
		}
		if job.State != "stopped" && code >= 0 {
			job.Exit = &code
		}
		job.p = nil
		j.mu.Unlock()
		os.Remove(filepath.Join(j.r.Temp, filepath.Base(run[len(run)-1])))
		close(job.finished)
	}()
	return job, nil
}

func firstLine(s string) string {
	s, _, _ = strings.Cut(strings.TrimSpace(s), "\n")
	if len(s) > 120 {
		s = s[:120] + "…"
	}
	return s
}

// Wait waits for a job to end, at most for a while, and says whether it did.
func (j *Jobs) Wait(id string, d time.Duration) bool {
	job := j.find(id)
	if job == nil {
		return true
	}
	select {
	case <-job.finished:
		return true
	case <-time.After(d):
		return false
	}
}

func (j *Jobs) find(id string) *Job {
	j.mu.Lock()
	defer j.mu.Unlock()
	for _, job := range j.list {
		if job.ID == id {
			return job
		}
	}
	return nil
}

// Get is a copy of a job as it is now.
func (j *Jobs) Get(id string) (Job, bool) {
	job := j.find(id)
	if job == nil {
		return Job{}, false
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	c := *job
	if c.State == "running" {
		c.Took = time.Since(c.Started).Round(time.Second).Seconds()
	}
	return c, true
}

// List is every job kept, the newest first.
func (j *Jobs) List() []Job {
	j.mu.Lock()
	ids := make([]string, 0, len(j.list))
	for i := len(j.list) - 1; i >= 0; i-- {
		ids = append(ids, j.list[i].ID)
	}
	j.mu.Unlock()
	out := []Job{}
	for _, id := range ids {
		if c, ok := j.Get(id); ok {
			out = append(out, c)
		}
	}
	return out
}

// Running counts the jobs that have not ended.
func (j *Jobs) Running() int {
	j.mu.Lock()
	defer j.mu.Unlock()
	n := 0
	for _, job := range j.list {
		if job.State == "running" {
			n++
		}
	}
	return n
}

// Stop ends a job and everything it started.
func (j *Jobs) Stop(id string) error {
	job := j.find(id)
	if job == nil {
		return fmt.Errorf("there is no job %s", id)
	}
	j.mu.Lock()
	p := job.p
	if p != nil {
		job.State = "stopped"
	}
	j.mu.Unlock()
	if p != nil {
		p.Stop(0)
		<-job.finished
	}
	return nil
}

// StopAll ends every job that runs.
func (j *Jobs) StopAll() int {
	j.mu.Lock()
	var ids []string
	for _, job := range j.list {
		if job.State == "running" {
			ids = append(ids, job.ID)
		}
	}
	j.mu.Unlock()
	for _, id := range ids {
		j.Stop(id)
	}
	return len(ids)
}

// Tail is the end of a job's output, at most this many lines.
func (j *Jobs) Tail(id string, lines int) (string, bool) {
	job := j.find(id)
	if job == nil {
		return "", false
	}
	f, err := os.Open(job.log)
	if err != nil {
		return "", true
	}
	defer f.Close()
	const most = 64 << 10
	i, _ := f.Stat()
	start := int64(0)
	if i != nil && i.Size() > most {
		start = i.Size() - most
	}
	f.Seek(start, io.SeekStart)
	b, _ := io.ReadAll(f)
	s := strings.ToValidUTF8(string(b), "\uFFFD")
	if start > 0 { // the first line is cut
		if _, rest, ok := strings.Cut(s, "\n"); ok {
			s = rest
		}
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	all := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if lines <= 0 {
		lines = 60
	}
	if len(all) > lines {
		all = append([]string{fmt.Sprintf("[%d earlier lines left out]", len(all)-lines)}, all[len(all)-lines:]...)
	}
	s = strings.Join(all, "\n")
	for len(s) > 16<<10 { // the AI reads all of it
		_, size := utf8.DecodeRuneInString(s)
		s = s[size:]
	}
	return s, true
}

// inside makes a name relative to the folder, and refuses one that goes out.
func inside(p string) (string, error) {
	p = strings.ReplaceAll(p, "\\", "/")
	if p == "" || p == "." || p == "/" {
		return ".", nil
	}
	if strings.HasPrefix(p, "/") || filepath.IsAbs(p) || filepath.VolumeName(p) != "" || strings.Contains(p, ":") {
		return "", fmt.Errorf("%s: give a name inside the work folder, not a whole path", p)
	}
	c := filepath.Clean(filepath.FromSlash(p))
	if c == ".." || strings.HasPrefix(c, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("%s goes out of the work folder", p)
	}
	return c, nil
}
