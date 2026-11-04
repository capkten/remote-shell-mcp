package privatefs

import (
	"os"
	"path/filepath"
)

// Dir creates a directory accessible only to the current account.
func Dir(path string) error {
	if e := os.MkdirAll(path, 0700); e != nil {
		return e
	}
	return protect(path, true)
}
func Write(path string, data []byte) error {
	if e := Dir(filepath.Dir(path)); e != nil {
		return e
	}
	f, e := os.CreateTemp(filepath.Dir(path), ".private-*")
	if e != nil {
		return e
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if e = protect(tmp, false); e != nil {
		f.Close()
		return e
	}
	if _, e = f.Write(data); e != nil {
		f.Close()
		return e
	}
	if e = f.Sync(); e != nil {
		f.Close()
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	return os.Rename(tmp, path)
}
