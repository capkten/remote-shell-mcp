package journal

import (
	"github.com/jaenster/remote-shell-mcp/internal/privatefs"
	"os"
	"path/filepath"
)

// Disk retains two bounded log segments; memory cursors remain independent.
func Open(limit int, path string) (*Buffer, error) {
	b := New(limit)
	if e := privatefs.Dir(filepath.Dir(path)); e != nil {
		return nil, e
	}
	if e := privatefs.Write(path, nil); e != nil {
		return nil, e
	}
	f, e := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0600)
	if e != nil {
		return nil, e
	}
	b.file = f
	b.path = path
	return b, nil
}
func (b *Buffer) diskAppend(p []byte) {
	if b.file == nil || b.logError != "" {
		return
	}
	if b.diskBytes+int64(len(p)) > 8*1024*1024 {
		if e := b.file.Close(); e != nil {
			b.logError = e.Error()
			return
		}
		b.file = nil
		if e := os.Remove(b.path + ".1"); e != nil && !os.IsNotExist(e) {
			b.logError = e.Error()
			return
		}
		if e := os.Rename(b.path, b.path+".1"); e != nil {
			b.logError = e.Error()
			return
		}
		if e := privatefs.Write(b.path, nil); e != nil {
			b.logError = e.Error()
			return
		}
		f, e := os.OpenFile(b.path, os.O_WRONLY|os.O_APPEND, 0600)
		if e != nil {
			b.logError = e.Error()
			return
		}
		b.file = f
		b.diskBytes = 0
	}
	n, e := b.file.Write(p)
	b.diskBytes += int64(n)
	if e != nil {
		b.logError = e.Error()
	}
}
func (b *Buffer) Close() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.file != nil {
		if e := b.file.Sync(); e != nil {
			b.logError = e.Error()
		}
		if e := b.file.Close(); e != nil {
			b.logError = e.Error()
		}
		b.file = nil
	}
}

// Snapshot is serialized with rotation so downloads cannot mix log generations.
func (b *Buffer) Snapshot() ([]byte, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.path == "" {
		return append([]byte(nil), b.data...), nil
	}
	prev, e := os.ReadFile(b.path + ".1")
	if e != nil && !os.IsNotExist(e) {
		return nil, e
	}
	cur, e := os.ReadFile(b.path)
	if e != nil {
		return nil, e
	}
	return append(prev, cur...), nil
}
