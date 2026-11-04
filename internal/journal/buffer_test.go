package journal

import "testing"

func TestIndependentReadersAndTruncation(t *testing.T) {
	b := New(5)
	b.Append([]byte("abc"))
	a := b.Read(0)
	other := b.Read(0)
	if a.Data != "abc" || other.Data != a.Data {
		t.Fatal(a, other)
	}
	b.Append([]byte("def"))
	p := b.Read(a.Next)
	if p.Data != "def" || p.Truncated {
		t.Fatal(p)
	}
	old := b.Read(0)
	if !old.Truncated || old.Data != "bcdef" || old.Next != 6 {
		t.Fatal(old)
	}
}
