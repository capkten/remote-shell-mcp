//go:build windows

package privatefs

import (
	"golang.org/x/sys/windows"
	"path/filepath"
	"strings"
	"testing"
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
		if acl == nil || acl.AceCount != 1 || control&windows.SE_DACL_PROTECTED == 0 || !strings.Contains(sd.String(), user.User.Sid.String()) {
			t.Fatalf("ACL not owner-only: %s", sd.String())
		}
	}
}
