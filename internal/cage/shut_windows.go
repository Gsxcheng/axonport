package cage

import (
	"fmt"
	"io/fs"
	"path/filepath"

	"golang.org/x/sys/windows"
)

// everyCage is an identity that every program in any cage has, and nobody
// else. A folder that is refused to it stays as it is for all others.
var everyCage = must("S-1-5-21-1096306757-1348564548-1919903301-4241")

// look is what Shut refuses: to list a folder and to read a file. The rest is
// refused anyhow, and the way to a project folder further in stays open.
const look = windows.FILE_READ_DATA | windows.FILE_READ_EA

// Shut keeps every cage from looking into a folder of the user's own, also
// where Windows lets every user of the computer read it. The folders in but,
// and what is in them, stay open. Without deep it is about the names in this
// one folder only.
func Shut(dir string, deep bool, but []string) error { return eachIn(dir, deep, but, true) }

// Unshut takes that back.
func Unshut(dir string) error { return eachIn(dir, true, nil, false) }

func eachIn(dir string, deep bool, but []string, shut bool) error {
	h, _, err := hold(dir, 0)
	if err != nil {
		return err
	}
	real, err := where(h)
	windows.CloseHandle(h)
	if err != nil {
		return err
	}
	skip := map[string]bool{}
	for _, b := range but {
		if h, _, err := hold(b, 0); err == nil {
			if r, err := where(h); err == nil {
				skip[fold(r)] = true
			}
			windows.CloseHandle(h)
		}
	}
	return filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if p != dir && passing(err) {
				return nil
			}
			return err
		}
		if p != dir && d.Type()&(fs.ModeSymlink|fs.ModeIrregular) != 0 {
			return nil // it leads elsewhere
		}
		err = refuse(p, real, d.IsDir(), deep, skip, shut)
		if err == errSkip || p == dir && !deep {
			return fs.SkipDir
		}
		if err != nil && (p == dir || !passing(err)) {
			return fmt.Errorf("%s: %w", p, err)
		}
		return nil
	})
}

var errSkip = fmt.Errorf("skipped")

// refuse adds or removes the entry for one file or folder, on an open handle
// that was checked as in one.
func refuse(p, real string, dir, deep bool, skip map[string]bool, shut bool) error {
	h, info, err := hold(p, 0)
	if err != nil {
		return err
	}
	has, err := refused(h)
	at, err2 := where(h)
	windows.CloseHandle(h)
	switch {
	case err != nil:
		return err
	case err2 != nil:
		return err2
	case dir && skip[fold(at)]:
		return errSkip
	case has == shut:
		return nil
	}
	if h, info, err = hold(p, windows.WRITE_DAC); err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	if at, err = where(h); err != nil {
		return err
	}
	if !under(at, real) {
		return fs.ErrPermission
	}
	if info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 && !under(real, at) || !dir && info.NumberOfLinks > 1 {
		return nil
	}
	sd, err := windows.GetSecurityInfo(h, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return err
	}
	old, _, err := sd.DACL()
	if err != nil {
		return err
	}
	var next *windows.ACL
	if shut {
		e := windows.EXPLICIT_ACCESS{AccessPermissions: look, AccessMode: windows.DENY_ACCESS,
			Trustee: windows.TRUSTEE{TrusteeForm: windows.TRUSTEE_IS_SID, TrusteeType: windows.TRUSTEE_IS_UNKNOWN, TrusteeValue: windows.TrusteeValueFromSID(everyCage)}}
		if dir && deep {
			e.Inheritance = windows.SUB_CONTAINERS_AND_OBJECTS_INHERIT
		}
		next, err = windows.ACLFromEntries([]windows.EXPLICIT_ACCESS{e}, old)
	} else {
		next, err = without(old, everyCage)
	}
	if err != nil {
		return err
	}
	return put(h, sd, next)
}

// refused says whether a file has an entry that Shut made, or one that came
// from the folder above.
func refused(h windows.Handle) (bool, error) {
	sd, err := windows.GetSecurityInfo(h, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return false, err
	}
	acl, _, err := sd.DACL()
	if err != nil || acl == nil {
		return false, err
	}
	return denies(acl), nil
}

func denies(acl *windows.ACL) bool {
	for i := range uint32(acl.AceCount) {
		var ace *windows.ACCESS_ALLOWED_ACE
		if windows.GetAce(acl, i, &ace) == nil && ace.Header.AceType == windows.ACCESS_DENIED_ACE_TYPE && aceSid(ace).Equals(everyCage) {
			return true
		}
	}
	return false
}

// Rights describes who may use a folder, for the log.
func Rights(dir string) string {
	sd, err := windows.GetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return err.Error()
	}
	return sd.String()
}
