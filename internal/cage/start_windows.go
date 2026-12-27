package cage

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const Supported = true

func must(s string) *windows.SID {
	sid, err := windows.StringToSid(s)
	if err != nil {
		panic(err)
	}
	return sid
}

var (
	createRestricted = advapi.NewProc("CreateRestrictedToken")
	everyone         = must("S-1-1-0")
	users            = must("S-1-5-32-545")
	restricted       = must("S-1-5-12")
	theSystem        = must("S-1-5-18")
)

// token makes the token that a program in the cage runs with.
func (id ID) token() (windows.Token, error) {
	own, err := windows.StringToSid(string(id))
	if err != nil {
		return 0, err
	}
	var base windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_ALL_ACCESS, &base); err != nil {
		return 0, err
	}
	defer base.Close()
	user, err := base.GetTokenUser()
	if err != nil {
		return 0, err
	}
	groups, err := base.GetTokenGroups()
	if err != nil {
		return 0, err
	}
	sids := []windows.SIDAndAttributes{{Sid: own}, {Sid: everyCage}, {Sid: everyone}, {Sid: users}, {Sid: restricted}}
	keep := []*windows.SID{user.User.Sid, theSystem, own}
	for _, g := range groups.AllGroups() {
		if g.Attributes&windows.SE_GROUP_LOGON_ID == windows.SE_GROUP_LOGON_ID { // the windows of this sign-in
			sids = append(sids, windows.SIDAndAttributes{Sid: g.Sid})
			keep = append(keep, g.Sid)
		}
	}
	const noPrivileges, noAdmin = 1, 4
	var t windows.Token
	if r, _, err := createRestricted.Call(uintptr(base), noPrivileges|noAdmin, 0, 0, 0, 0,
		uintptr(len(sids)), uintptr(unsafe.Pointer(&sids[0])), uintptr(unsafe.Pointer(&t))); r == 0 {
		return 0, fmt.Errorf("CreateRestrictedToken: %w", err)
	}
	fail := func(err error) (windows.Token, error) { t.Close(); return 0, err }
	// Who may use what the program itself makes, such as its threads and events.
	var list []windows.EXPLICIT_ACCESS
	for _, s := range keep {
		list = append(list, windows.EXPLICIT_ACCESS{AccessPermissions: windows.GENERIC_ALL, AccessMode: windows.GRANT_ACCESS,
			Trustee: windows.TRUSTEE{TrusteeForm: windows.TRUSTEE_IS_SID, TrusteeType: windows.TRUSTEE_IS_UNKNOWN, TrusteeValue: windows.TrusteeValueFromSID(s)}})
	}
	acl, err := windows.ACLFromEntries(list, nil)
	if err != nil {
		return fail(err)
	}
	if err := windows.SetTokenInformation(t, windows.TokenDefaultDacl, (*byte)(unsafe.Pointer(&acl)), uint32(unsafe.Sizeof(acl))); err != nil {
		return fail(err)
	}
	level := windows.Tokenmandatorylabel{Label: windows.SIDAndAttributes{Sid: must(lowLevel), Attributes: windows.SE_GROUP_INTEGRITY}}
	if err := windows.SetTokenInformation(t, windows.TokenIntegrityLevel, (*byte)(unsafe.Pointer(&level)), level.Size()); err != nil {
		return fail(err)
	}
	return t, nil
}

// environment is this program's own with some names changed.
func environment(set map[string]string) ([]uint16, error) {
	upper := map[string]bool{}
	for k := range set {
		upper[strings.ToUpper(k)] = true
	}
	var all []string
	for _, e := range os.Environ() {
		if k, _, _ := strings.Cut(e, "="); k == "" || !upper[strings.ToUpper(k)] {
			all = append(all, e)
		}
	}
	for _, k := range slices.Sorted(maps.Keys(set)) {
		all = append(all, k+"="+set[k])
	}
	var out []uint16
	for _, e := range all {
		u, err := syscall.UTF16FromString(e)
		if err != nil {
			return nil, err
		}
		out = append(out, u...)
	}
	return append(out, 0), nil
}

func (id ID) start(args []string, dir string, env map[string]string, out *os.File, job windows.Handle) (*windows.ProcessInformation, error) {
	exe, err := windows.UTF16PtrFromString(args[0])
	if err != nil {
		return nil, err
	}
	line, err := windows.UTF16PtrFromString(windows.ComposeCommandLine(args))
	if err != nil {
		return nil, err
	}
	cwd, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return nil, err
	}
	block, err := environment(env)
	if err != nil {
		return nil, err
	}
	t, err := id.token()
	if err != nil {
		return nil, err
	}
	defer t.Close()
	attrs, err := windows.NewProcThreadAttributeList(1)
	if err != nil {
		return nil, err
	}
	defer attrs.Delete()
	si := windows.StartupInfoEx{}
	si.Cb = uint32(unsafe.Sizeof(si))
	flags := uint32(windows.CREATE_UNICODE_ENVIRONMENT | windows.CREATE_SUSPENDED | windows.EXTENDED_STARTUPINFO_PRESENT)
	if out != nil { // and nothing else of this program is passed on
		var h windows.Handle
		me := windows.CurrentProcess()
		if err := windows.DuplicateHandle(me, windows.Handle(out.Fd()), me, &h, 0, true, windows.DUPLICATE_SAME_ACCESS); err != nil {
			return nil, err
		}
		defer windows.CloseHandle(h)
		si.Flags, si.StdOutput, si.StdErr = windows.STARTF_USESTDHANDLES, h, h
		if err := attrs.Update(windows.PROC_THREAD_ATTRIBUTE_HANDLE_LIST, unsafe.Pointer(&h), unsafe.Sizeof(h)); err != nil {
			return nil, err
		}
		flags |= windows.CREATE_NO_WINDOW
	}
	si.ProcThreadAttributeList = attrs.List()
	var pi windows.ProcessInformation
	if err := windows.CreateProcessAsUser(t, exe, line, nil, nil, out != nil, flags, &block[0], cwd, &si.StartupInfo, &pi); err != nil {
		return nil, err
	}
	defer windows.CloseHandle(pi.Thread)
	if job != 0 {
		err = windows.AssignProcessToJobObject(job, pi.Process)
	}
	if err == nil {
		_, err = windows.ResumeThread(pi.Thread)
	}
	if err != nil {
		windows.TerminateProcess(pi.Process, 1)
		windows.CloseHandle(pi.Process)
		return nil, err
	}
	return &pi, nil
}

// Start runs a program in the cage. It goes on when this program ends, so that
// nobody loses work.
func (id ID) Start(args []string, dir string, env map[string]string) (int, error) {
	pi, err := id.start(args, dir, env, nil, 0)
	if err != nil {
		return 0, err
	}
	windows.CloseHandle(pi.Process)
	return int(pi.ProcessId), nil
}

// Run runs a program in the cage to its end and returns what it wrote.
func (id ID) Run(args []string, dir string, env map[string]string, most time.Duration) (string, int, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return "", 0, err
	}
	defer windows.CloseHandle(job)
	defer windows.TerminateJobObject(job, 1)
	r, w, err := os.Pipe()
	if err != nil {
		return "", 0, err
	}
	defer r.Close()
	pi, err := id.start(args, dir, env, w, job)
	w.Close()
	if err != nil {
		return "", 0, err
	}
	defer windows.CloseHandle(pi.Process)
	var b bytes.Buffer
	done := make(chan bool)
	go func() { io.Copy(&b, io.LimitReader(r, 1<<20)); close(done) }()
	if ev, _ := windows.WaitForSingleObject(pi.Process, uint32(most.Milliseconds())); ev != windows.WAIT_OBJECT_0 {
		return "", 0, errors.New("it took too long")
	}
	windows.TerminateJobObject(job, 1)
	<-done
	var code uint32
	err = windows.GetExitCodeProcess(pi.Process, &code)
	return b.String(), int(code), err
}

// inside says whether a process carries a cage's identity: this one, or any
// when id is empty.
func inside(pid uint32, id ID) bool {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	var t windows.Token
	if err := windows.OpenProcessToken(h, windows.TOKEN_QUERY, &t); err != nil {
		return false
	}
	defer t.Close()
	var n uint32
	windows.GetTokenInformation(t, windows.TokenRestrictedSids, nil, 0, &n)
	if n == 0 {
		return false
	}
	b := make([]uint64, (n+7)/8)
	if err := windows.GetTokenInformation(t, windows.TokenRestrictedSids, (*byte)(unsafe.Pointer(&b[0])), n, &n); err != nil {
		return false
	}
	for _, g := range (*windows.Tokengroups)(unsafe.Pointer(&b[0])).AllGroups() {
		if s := g.Sid.String(); id != "" && s == string(id) || id == "" && strings.HasPrefix(s, "S-1-5-21-") && strings.HasSuffix(s, "-4242") {
			return true
		}
	}
	return false
}
