package cage

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Fits says whether the drive of a folder can hold rights for single files.
func Fits(dir string) error {
	vol := filepath.VolumeName(dir) + `\`
	p, err := windows.UTF16PtrFromString(vol)
	if err != nil {
		return err
	}
	if t := windows.GetDriveType(p); t != windows.DRIVE_FIXED && t != windows.DRIVE_REMOVABLE {
		return errors.New("not a drive of this computer")
	}
	var flags uint32
	if err := windows.GetVolumeInformation(p, nil, 0, nil, nil, &flags, nil, 0); err != nil {
		return err
	}
	const persistentACLs = 8
	if flags&persistentACLs == 0 {
		return errors.New("this drive keeps no rights for single files")
	}
	return nil
}

// Open lets the cage use the folder and what is in it now. What is made in it
// later gets the same rights from Windows. It is safe to call again, also
// while a program in the cage runs: that adds what was moved in since. It
// returns the names, relative to dir, of what is not the user's to open, such
// as files that an administrator put there.
func (id ID) Open(dir string) (left []string, err error) { return id.walk(dir, true) }

// Close takes the rights back.
func (id ID) Close(dir string) error { _, err := id.walk(dir, false); return err }

// Add does what Open does for a few names in the folder, with / between them.
// Of a folder it takes only the folder itself.
func (id ID) Add(dir string, names []string) error {
	if len(names) == 0 {
		return nil
	}
	sid, real, err := id.top(dir)
	if err != nil {
		return err
	}
	for _, n := range names {
		p := filepath.Join(dir, filepath.FromSlash(n))
		i, err := os.Lstat(p)
		if err != nil || i.Mode()&(fs.ModeSymlink|fs.ModeIrregular) != 0 {
			continue
		}
		if err := one(p, real, sid, i.IsDir(), true); err != nil && !passing(err) {
			return fmt.Errorf("%s: %w", p, err)
		}
	}
	return nil
}

func (id ID) top(dir string) (*windows.SID, string, error) {
	sid, err := windows.StringToSid(string(id))
	if err != nil {
		return nil, "", err
	}
	h, _, err := hold(dir, 0)
	if err != nil {
		return nil, "", err
	}
	defer windows.CloseHandle(h)
	real, err := where(h)
	return sid, real, err
}

// passing means that a file is gone meanwhile, in use, or not the user's to give.
func passing(err error) bool {
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrPermission) || errors.Is(err, windows.ERROR_SHARING_VIOLATION)
}

func (id ID) walk(dir string, open bool) (left []string, err error) {
	sid, real, err := id.top(dir)
	if err != nil {
		return nil, err
	}
	leave := func(p string, err error) {
		if rel, e := filepath.Rel(dir, p); e == nil && errors.Is(err, fs.ErrPermission) {
			left = append(left, filepath.ToSlash(rel))
		}
	}
	err = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if p != dir && passing(err) {
				leave(p, err)
				return nil
			}
			return err
		}
		if d.Type()&(fs.ModeSymlink|fs.ModeIrregular) != 0 {
			return nil // it leads elsewhere
		}
		if err := one(p, real, sid, d.IsDir(), open); err != nil {
			if p == dir || !passing(err) {
				return fmt.Errorf("%s: %w", p, err)
			}
			leave(p, err)
		}
		return nil
	})
	slices.Sort(left)
	return slices.Compact(left), err // a folder can be met twice
}

// hold opens p itself, also when it is a link, for a look at its rights and
// for the changes that access names.
func hold(p string, access uint32) (windows.Handle, *windows.ByHandleFileInformation, error) {
	name, err := windows.UTF16PtrFromString(long(p))
	if err != nil {
		return 0, nil, err
	}
	h, err := windows.CreateFile(name, windows.READ_CONTROL|access, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil,
		windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return 0, nil, err
	}
	var i windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(h, &i); err != nil {
		windows.CloseHandle(h)
		return 0, nil, err
	}
	return h, &i, nil
}

func long(p string) string {
	if len(p) < 240 || strings.HasPrefix(p, `\\`) {
		return p
	}
	return `\\?\` + filepath.Clean(p)
}

// where is the full name of an open file, with every link on the way followed.
func where(h windows.Handle) (string, error) {
	b := make([]uint16, 1024)
	for {
		n, err := windows.GetFinalPathNameByHandle(h, &b[0], uint32(len(b)), 0)
		if err != nil {
			return "", err
		}
		if int(n) < len(b) {
			return windows.UTF16ToString(b[:n]), nil
		}
		b = make([]uint16, n+1)
	}
}

// one gives or takes the rights for one file or folder. It works on an open
// handle that was checked to be under real, so that a folder that is swapped
// for a link meanwhile cannot lead it elsewhere.
func one(p, real string, sid *windows.SID, dir, open bool) error {
	h, info, err := hold(p, 0)
	if err != nil {
		return err
	}
	has, low, err := rights(h, sid)
	windows.CloseHandle(h)
	if err != nil {
		return err
	}
	if open && has && low || !open && !has && !low {
		return nil
	}
	if !dir && info.NumberOfLinks > 1 {
		return nil // the same file has a name somewhere else, too
	}
	if h, info, err = hold(p, windows.WRITE_DAC); err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	at, err := where(h)
	if err != nil {
		return err
	}
	if !under(at, real) {
		return fs.ErrPermission
	}
	if info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 || !dir && info.NumberOfLinks > 1 {
		return nil
	}
	if has != open {
		if err := allow(h, sid, dir, open); err != nil {
			return err
		}
	}
	if low != open {
		return relabel(h, info, p, dir, open)
	}
	return nil
}

func fold(p string) string { return strings.ToLower(strings.TrimRight(p, `\`)) }

// under says whether p is dir or in it, both as where gives them.
func under(p, dir string) bool {
	return fold(p) == fold(dir) || strings.HasPrefix(fold(p), fold(dir)+`\`)
}

// relabel changes the integrity level, for which Windows wants the right to
// change the owner. On a second drive people often may only change the files
// they made. But whoever owns a file may always change its rights, so the
// owner lends that one to themselves for the moment. h was opened for that.
func relabel(h windows.Handle, info *windows.ByHandleFileInformation, p string, dir, low bool) error {
	o, _, err := hold(p, windows.WRITE_OWNER)
	if errors.Is(err, fs.ErrPermission) {
		sd, err := windows.GetSecurityInfo(h, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
		if err != nil {
			return err
		}
		old, _, err := sd.DACL()
		if err != nil {
			return err
		}
		me, err := windows.GetCurrentProcessToken().GetTokenUser()
		if err != nil {
			return err
		}
		more, err := windows.ACLFromEntries([]windows.EXPLICIT_ACCESS{{AccessPermissions: windows.WRITE_OWNER, AccessMode: windows.GRANT_ACCESS,
			Trustee: windows.TRUSTEE{TrusteeForm: windows.TRUSTEE_IS_SID, TrusteeType: windows.TRUSTEE_IS_USER, TrusteeValue: windows.TrusteeValueFromSID(me.User.Sid)}}}, old)
		if err != nil {
			return err
		}
		if err := put(h, sd, more); err != nil {
			return err
		}
		defer put(h, sd, old)
		o, _, err = hold(p, windows.WRITE_OWNER)
		if err != nil {
			return err
		}
		defer windows.CloseHandle(o)
	} else if err != nil {
		return err
	} else {
		defer windows.CloseHandle(o)
	}
	var i windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(o, &i); err != nil {
		return err
	}
	if i.VolumeSerialNumber != info.VolumeSerialNumber || i.FileIndexHigh != info.FileIndexHigh || i.FileIndexLow != info.FileIndexLow {
		return fs.ErrPermission // something else has that name by now
	}
	return label(o, dir, low)
}

// rights says whether the cage's identity has rights of its own on a file, and
// whether the file is at low integrity.
func rights(h windows.Handle, sid *windows.SID) (has, low bool, err error) {
	sd, err := windows.GetSecurityInfo(h, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.LABEL_SECURITY_INFORMATION)
	if err != nil {
		return false, false, err
	}
	if acl, _, err := sd.DACL(); err == nil && acl != nil {
		for i := range uint32(acl.AceCount) {
			var ace *windows.ACCESS_ALLOWED_ACE
			if windows.GetAce(acl, i, &ace) == nil && ace.Header.AceType == windows.ACCESS_ALLOWED_ACE_TYPE && aceSid(ace).Equals(sid) {
				has = true
			}
		}
	}
	if acl, _, err := sd.SACL(); err == nil && acl != nil {
		for i := range uint32(acl.AceCount) {
			var ace *windows.ACCESS_ALLOWED_ACE
			const labelAce = 0x11
			if windows.GetAce(acl, i, &ace) == nil && ace.Header.AceType == labelAce && aceSid(ace).String() == lowLevel {
				low = true
			}
		}
	}
	return has, low, nil
}

func aceSid(a *windows.ACCESS_ALLOWED_ACE) *windows.SID {
	return (*windows.SID)(unsafe.Pointer(&a.SidStart))
}

const lowLevel = "S-1-16-4096"

// allow adds or removes the entry of the cage and leaves all others alone.
func allow(h windows.Handle, sid *windows.SID, dir, open bool) error {
	sd, err := windows.GetSecurityInfo(h, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return err
	}
	old, _, err := sd.DACL()
	if err != nil {
		return err
	}
	const all = 0x1301ff | windows.READ_CONTROL // everything but the rights themselves and the owner
	e := windows.EXPLICIT_ACCESS{AccessPermissions: all, AccessMode: windows.SET_ACCESS,
		Trustee: windows.TRUSTEE{TrusteeForm: windows.TRUSTEE_IS_SID, TrusteeType: windows.TRUSTEE_IS_UNKNOWN, TrusteeValue: windows.TrusteeValueFromSID(sid)}}
	if dir {
		e.Inheritance = windows.SUB_CONTAINERS_AND_OBJECTS_INHERIT
	}
	var acl *windows.ACL
	if open {
		if denies(old) { // it was in a folder that Shut closed
			if old, err = without(old, everyCage); err != nil {
				return err
			}
		}
		acl, err = windows.ACLFromEntries([]windows.EXPLICIT_ACCESS{e}, old)
	} else {
		acl, err = without(old, sid)
	}
	if err != nil {
		return err
	}
	return put(h, sd, acl)
}

// put gives a file another list of rights, and keeps what its descriptor sd
// says about those that come from the folder above.
func put(h windows.Handle, sd *windows.SECURITY_DESCRIPTOR, acl *windows.ACL) error {
	ctl, _, err := sd.Control()
	if err != nil {
		return err
	}
	next, err := windows.NewSecurityDescriptor()
	if err != nil {
		return err
	}
	if err := next.SetDACL(acl, true, false); err != nil {
		return err
	}
	const inherits, asked, shut = windows.SE_DACL_AUTO_INHERITED, windows.SE_DACL_AUTO_INHERIT_REQ, windows.SE_DACL_PROTECTED
	keep := ctl & (inherits | shut)
	if keep&inherits != 0 {
		keep |= asked
	}
	if err := next.SetControl(inherits|asked|shut, keep); err != nil {
		return err
	}
	return windows.SetKernelObjectSecurity(h, windows.DACL_SECURITY_INFORMATION, next)
}

var (
	advapi  = windows.NewLazySystemDLL("advapi32.dll")
	initACL = advapi.NewProc("InitializeAcl")
	addAce  = advapi.NewProc("AddAce")
)

// without copies an ACL and leaves out the entries of sid.
func without(old *windows.ACL, sid *windows.SID) (*windows.ACL, error) {
	size := int(*(*uint16)(unsafe.Add(unsafe.Pointer(old), 2))) // AclSize
	b := make([]uint32, (size+3)/4)
	acl := (*windows.ACL)(unsafe.Pointer(&b[0]))
	const revision = 2
	if r, _, err := initACL.Call(uintptr(unsafe.Pointer(acl)), uintptr(size), revision); r == 0 {
		return nil, err
	}
	for i := range uint32(old.AceCount) {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(old, i, &ace); err != nil {
			return nil, err
		}
		if (ace.Header.AceType == windows.ACCESS_ALLOWED_ACE_TYPE || ace.Header.AceType == windows.ACCESS_DENIED_ACE_TYPE) && aceSid(ace).Equals(sid) {
			continue
		}
		if r, _, err := addAce.Call(uintptr(unsafe.Pointer(acl)), revision, uintptr(^uint32(0)), uintptr(unsafe.Pointer(ace)), uintptr(ace.Header.AceSize)); r == 0 {
			return nil, err
		}
	}
	return acl, nil
}

// label puts a file at low integrity, or back to the usual one.
func label(h windows.Handle, dir, low bool) error {
	text := "S:(ML;;NW;;;LW)"
	switch {
	case low && dir:
		text = "S:(ML;OICI;NW;;;LW)"
	case !low && dir:
		text = "S:(ML;OICI;NW;;;ME)"
	case !low:
		text = "S:(ML;;NW;;;ME)"
	}
	sd, err := windows.SecurityDescriptorFromString(text)
	if err != nil {
		return err
	}
	return windows.SetKernelObjectSecurity(h, windows.LABEL_SECURITY_INFORMATION, sd)
}

// own lists the folders that Windows gives every user for themselves.
func own() (out []string) {
	for _, id := range []*windows.KNOWNFOLDERID{windows.FOLDERID_Profile, windows.FOLDERID_Desktop, windows.FOLDERID_Documents, windows.FOLDERID_Downloads, windows.FOLDERID_Pictures, windows.FOLDERID_Videos, windows.FOLDERID_RoamingAppData, windows.FOLDERID_LocalAppData} {
		if d, err := windows.KnownFolderPath(id, windows.KF_FLAG_DONT_VERIFY); err == nil {
			out = append(out, d)
		}
	}
	return
}
