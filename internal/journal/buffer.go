package journal

import (
	"encoding/base64"
	"os"
	"sync"
)

// Buffer retains a bounded byte history independently of consumer cursors.
// Open optionally adds bounded disk logs. Cursor pages use retained memory.
type Buffer struct {
	mu        sync.Mutex
	data      []byte
	start     int64
	limit     int
	file      *os.File
	path      string
	diskBytes int64
	logError  string
}
type Page struct {
	Base64    string `json:"base64"`
	LogError  string `json:"log_error,omitempty"`
	Data      string `json:"data"`
	Next      int64  `json:"next"`
	Truncated bool   `json:"truncated"`
}

func New(limit int) *Buffer { return &Buffer{limit: limit} }
func (b *Buffer) Append(p []byte) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.diskAppend(p)
	b.data = append(b.data, p...)
	if b.limit > 0 && len(b.data) > b.limit {
		n := len(b.data) - b.limit
		b.data = b.data[n:]
		b.start += int64(n)
	}
}
func (b *Buffer) Read(cursor int64) Page {
	b.mu.Lock()
	defer b.mu.Unlock()
	end := b.start + int64(len(b.data))
	lost := cursor < b.start
	if cursor < b.start {
		cursor = b.start
	}
	if cursor > end {
		cursor = end
	}
	stop := end
	if stop-cursor > 64*1024 {
		stop = cursor + 64*1024
	}
	data := b.data[cursor-b.start : stop-b.start]
	return Page{Data: string(data), Base64: base64.StdEncoding.EncodeToString(data), LogError: b.logError, Next: stop, Truncated: lost}
}
