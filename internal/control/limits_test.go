package control

import (
	"context"
	"encoding/json"
	"github.com/jaenster/remote-shell-mcp/internal/sshx"
	"os"
	"path/filepath"
	"testing"
)

func TestConfigurableLimits(t *testing.T) {
	dir := t.TempDir()
	s, e := New(dir, sshx.NewManager())
	if e != nil {
		t.Fatal(e)
	}
	call(t, s, "save_target", map[string]any{"target": Target{ID: "gpu", Host: "localhost"}})
	if s.defaultLimitLocked() != 4 {
		t.Fatal("legacy default")
	}
	for _, id := range []string{"a", "b", "c", "d"} {
		s.runs[id] = &Run{Status: "running", Workspace: Workspace{Target: "gpu", Container: id}}
	}
	s.runs["other"] = &Run{Status: "running", Workspace: Workspace{Target: "other"}}
	if s.checkLimitLocked("gpu") == nil {
		t.Fatal("host/container quota not enforced")
	}
	call(t, s, "save_limits", map[string]any{"max_active_runs": 8})
	if s.checkLimitLocked("gpu") != nil {
		t.Fatal("global limit ignored")
	}
	call(t, s, "save_limits", map[string]any{"id": "gpu", "max_active_runs": 2})
	if s.checkLimitLocked("gpu") == nil || s.checkLimitLocked("other") != nil {
		t.Fatal("override isolation")
	}
	if len(s.runs) != 5 || s.runs["a"].Status != "running" {
		t.Fatal("lowering terminated runs")
	}
	for _, a := range []any{map[string]any{"max_active_runs": 0}, map[string]any{"max_active_runs": 65}, map[string]any{"id": "gpu", "max_active_runs": -1}, map[string]any{"id": "missing", "max_active_runs": 3}, map[string]any{"max_active_runs": 1.5}, map[string]any{"max_active_runs": "8"}} {
		b, _ := json.Marshal(a)
		if _, e := s.Call(context.Background(), "save_limits", b); e == nil {
			t.Fatalf("accepted %v", a)
		}
	}
	s2, e := New(dir, sshx.NewManager())
	if e != nil {
		t.Fatal(e)
	}
	if s2.config.MaxActiveRuns != 8 || s2.config.Targets[0].MaxActiveRuns != 2 {
		t.Fatal("persistence/invalid mutation")
	}
	for _, id := range []string{"b", "c", "d"} {
		s.runs[id].Status = "done"
	}
	if s.checkLimitLocked("gpu") != nil {
		t.Fatal("completed tasks count")
	}
	call(t, s, "save_limits", map[string]any{"id": "gpu", "max_active_runs": 0})
	if s.config.Targets[0].MaxActiveRuns != 0 || s.defaultLimitLocked() != 8 {
		t.Fatal("inherit")
	}
}

func TestLimitsSaveFailureRollsBack(t *testing.T) {
	s, e := New(t.TempDir(), sshx.NewManager())
	if e != nil {
		t.Fatal(e)
	}
	s.config.Targets = []Target{{ID: "gpu", MaxActiveRuns: 3}}
	// A directory at the destination forces atomic replacement to fail.
	if e := os.Mkdir(filepath.Join(s.dir, "control.json"), 0700); e != nil {
		t.Fatal(e)
	}
	for _, a := range []any{map[string]any{"max_active_runs": 9}, map[string]any{"id": "gpu", "max_active_runs": 7}} {
		b, _ := json.Marshal(a)
		if _, e := s.Call(context.Background(), "save_limits", b); e == nil {
			t.Fatal("expected persistence error")
		}
		if s.config.MaxActiveRuns != 0 || s.config.Targets[0].MaxActiveRuns != 3 {
			t.Fatal("failed save changed live quota")
		}
	}
}
