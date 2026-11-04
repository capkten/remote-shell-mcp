package journal

import (
	"bytes"
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"
)

func TestDiskRotationAndByteExactCursor(t *testing.T) {
	path := filepath.Join(t.TempDir(), "out.log")
	b, e := Open(1024, path)
	if e != nil {
		t.Fatal(e)
	}
	b.Append(bytes.Repeat([]byte("a"), 8*1024*1024))
	b.Append([]byte("末尾"))
	p := b.Read(0)
	raw, e := base64.StdEncoding.DecodeString(p.Base64)
	if e != nil || !bytes.HasSuffix(raw, []byte("末尾")) || !p.Truncated {
		t.Fatal(p, e)
	}
	b.Close()
	first, e := os.Stat(path + ".1")
	if e != nil || first.Size() != 8*1024*1024 {
		t.Fatal(first, e)
	}
	last, e := os.ReadFile(path)
	if e != nil || string(last) != "末尾" {
		t.Fatal(string(last), e)
	}
}
