package control

import (
	"context"
	"encoding/json"
	"github.com/jaenster/remote-shell-mcp/internal/sshx"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func call(t *testing.T, s *Service, op string, a any) any {
	t.Helper()
	b, e := json.Marshal(a)
	if e != nil {
		t.Fatal(e)
	}
	v, e := s.Call(context.Background(), op, b)
	if e != nil {
		t.Fatalf("%s: %v", op, e)
	}
	return v
}
func TestBindingsSurviveRestartAndRejectInvalid(t *testing.T) {
	dir := t.TempDir()
	s, e := New(dir, sshx.NewManager())
	if e != nil {
		t.Fatal(e)
	}
	call(t, s, "save_target", map[string]any{"target": Target{ID: "gpu", Host: "127.0.0.1"}})
	call(t, s, "save_workspace", map[string]any{"workspace": Workspace{ID: "project", Target: "gpu", Cwd: "/app/a' b", Shell: "/bin/bash", Container: "ocr"}})
	s2, e := New(dir, sshx.NewManager())
	if e != nil {
		t.Fatal(e)
	}
	w, e := s2.workspace("project")
	if e != nil || w.Cwd != "/app/a' b" || w.Container != "ocr" {
		t.Fatal(w, e)
	}
	for _, w := range []Workspace{{ID: "bad", Target: "gpu", Cwd: "C:/local"}, {ID: "bad", Target: "missing", Cwd: "/app"}, {ID: "../bad", Target: "gpu", Cwd: "/app"}, {ID: "bad", Target: "gpu", Cwd: "/app", Shell: "/bin/sh;whoami"}} {
		b, _ := json.Marshal(map[string]any{"workspace": w})
		if _, e = s.Call(context.Background(), "save_workspace", b); e == nil {
			t.Fatalf("accepted invalid binding: %+v", w)
		}
	}
	b, _ := json.Marshal(map[string]string{"id": "gpu"})
	if _, e = s.Call(context.Background(), "delete_target", b); e == nil {
		t.Fatal("deleted referenced server")
	}
}
func TestRestartDoesNotPretendShellRestored(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "logs")
	os.MkdirAll(p, 0700)
	b, _ := json.Marshal(Run{ID: "a", Status: "running"})
	os.WriteFile(filepath.Join(p, "a.json"), b, 0600)
	os.WriteFile(filepath.Join(p, "a.log"), []byte("old output"), 0600)
	s, e := New(dir, sshx.NewManager())
	if e != nil {
		t.Fatal(e)
	}
	if s.runs["a"].Status != "interrupted" {
		t.Fatal(s.runs["a"])
	}
	b = []byte(`{"id":"a","data":"hostname"}`)
	if _, e = s.Call(context.Background(), "write", b); e == nil {
		t.Fatal("write should fail on archived run")
	}
	log, e := s.Log("a")
	if e != nil || string(log) != "old output" {
		t.Fatal(string(log), e)
	}
	if _, e = s.Log("../x"); e == nil {
		t.Fatal("path traversal")
	}
}
func TestShellQuote(t *testing.T) {
	if got := quote("a'b;$(id)"); got != `'a'"'"'b;$(id)'` {
		t.Fatal(got)
	}
	if strings.Contains(quote("abc"), "\n") {
		t.Fatal("unexpected newline")
	}
}

func TestOwnerMismatchCannotWrite(t *testing.T) {
	s, e := New(t.TempDir(), sshx.NewManager())
	if e != nil {
		t.Fatal(e)
	}
	s.runs["x"] = &Run{ID: "x", Owner: "worker-a", Status: "running"}
	_, e = s.Call(context.Background(), "write", []byte(`{"id":"x","owner":"worker-b","data":"hostname"}`))
	if e == nil || !strings.Contains(e.Error(), "owner") {
		t.Fatal(e)
	}
}
