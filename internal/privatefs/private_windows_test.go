//go:build windows

package privatefs

import (
	"golang.org/x/sys/windows"
	"path/filepath"
	"testing"
	"unsafe"
)

func TestOwnerOnlyACL(t *testing.T) {
	p := filepath.Join(t.TempDir(), "private", "token")
	if e := Write(p, []byte("secret")); e != nil {
		t.Fatal(e)
	}
	token, e := windows.OpenCurrentProcessToken()
	if e != nil {
		t.Fatal(e)
	}
	defer token.Close()
	user, e := token.GetTokenUser()
	if e != nil {
		t.Fatal(e)
	}
	for _, path := range []string{p, filepath.Dir(p)} {
		sd, e := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
		if e != nil {
			t.Fatal(e)
		}
		acl, _, e := sd.DACL()
		if e != nil {
			t.Fatal(e)
		}
		control, _, e := sd.Control()
		if e != nil {
			t.Fatal(e)
		}
		if acl == nil || acl.AceCount != 1 || control&windows.SE_DACL_PROTECTED == 0 {
			t.Fatalf("ACL not owner-only: %s", sd.String())
		}
		// SDDL abbreviates well-known RIDs (for example the runner's local
		// Administrator SID as LA), so compare actual SIDs rather than text.
		var header *windows.ACCESS_ALLOWED_ACE
		if e := windows.GetAce(acl, 0, &header); e != nil {
			t.Fatal(e)
		}
		sid := (*windows.SID)(unsafe.Pointer(&header.SidStart))
		if header.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE || !sid.Equals(user.User.Sid) || header.Mask != windows.GENERIC_ALL && header.Mask != 0x1f01ff {
			t.Fatalf("ACL grants unexpected access: %s", sd.String())
		}
	}
}
