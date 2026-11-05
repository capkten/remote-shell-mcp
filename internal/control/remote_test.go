package control

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/jaenster/remote-shell-mcp/internal/journal"
	"github.com/jaenster/remote-shell-mcp/internal/sshx"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Opt-in acceptance: writes ONLY newly-created /tmp/remote-shell-accept-* directories.
func TestRemoteAcceptance(t *testing.T) {
	host := os.Getenv("REMOTE_SHELL_TEST_HOST")
	if host == "" {
		t.Skip("set REMOTE_SHELL_TEST_HOST to opt in")
	}
	user := os.Getenv("REMOTE_SHELL_TEST_USER")
	key := os.Getenv("REMOTE_SHELL_TEST_KEY")
	container := os.Getenv("REMOTE_SHELL_TEST_CONTAINER")
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	m := sshx.NewManager()
	defer m.CloseAll()
	dir := t.TempDir()
	s, e := New(dir, m)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	call(t, s, "save_target", map[string]any{"target": Target{ID: "accept", Host: host, User: user, Key: key}})
	ss, e := s.connect("accept")
	if e != nil {
		t.Fatal(e)
	}
	hostTmp, e := ss.Exec(ctx, "mktemp -d /tmp/remote-shell-accept-XXXXXX", sshx.ExecOptions{})
	if e != nil || hostTmp.ExitCode != 0 {
		t.Fatal(hostTmp, e)
	}
	hdir := strings.TrimSpace(hostTmp.Stdout)
	if !strings.HasPrefix(hdir, "/tmp/remote-shell-accept-") {
		t.Fatal(hdir)
	}
	defer func() {
		_, e := ss.Exec(context.Background(), "rm -rf -- "+quote(hdir), sshx.ExecOptions{})
		if e != nil {
			t.Log("host cleanup:", e)
		}
	}()
	call(t, s, "save_workspace", map[string]any{"workspace": Workspace{ID: "host", Target: "accept", Cwd: hdir, Shell: "/bin/sh"}})
	job := call(t, s, "run", map[string]string{"id": "host", "owner": "accept", "command": "hostname; pwd; uname -s; printf before > probe.txt; sed -i s/before/after/ probe.txt; cat probe.txt; rm probe.txt; exit 7"}).(Run)
	waitRun(t, s, job.ID)
	log, e := s.Log(job.ID)
	if e != nil || !strings.Contains(string(log), "after") || !strings.Contains(string(log), hdir) || !strings.Contains(string(log), "Linux") {
		t.Fatal(string(log), e)
	}
	s.mu.Lock()
	exit := s.runs[job.ID].ExitCode
	s.mu.Unlock()
	if exit == nil || *exit != 7 {
		t.Fatal("exit not preserved", exit)
	}
	t.Logf("HOST_JOB_OK cwd=%s exit=7 output=%q", hdir, string(log))
	shA := call(t, s, "open", map[string]string{"id": "host", "owner": "A"}).(Run)
	shB := call(t, s, "open", map[string]string{"id": "host", "owner": "B"}).(Run)
	call(t, s, "write", map[string]string{"id": shA.ID, "owner": "A", "data": "cd /tmp; export RS_OWNER=A; printf 'STATE:%s:%s\\n' \"$PWD\" \"$RS_OWNER\"\n"})
	call(t, s, "write", map[string]string{"id": shB.ID, "owner": "B", "data": "cd /; export RS_OWNER=B; printf 'STATE:%s:%s\\n' \"$PWD\" \"$RS_OWNER\"\n"})
	waitOutput(t, s, shA.ID, "STATE:/tmp:A")
	waitOutput(t, s, shB.ID, "STATE:/:B")
	p1 := call(t, s, "read", map[string]any{"id": shA.ID, "cursor": 0}).(journal.Page)
	p2 := call(t, s, "read", map[string]any{"id": shA.ID, "cursor": 0}).(journal.Page)
	if p1.Data != p2.Data {
		t.Fatal("independent cursor mismatch")
	}
	t.Log("MULTI_SHELL_STATE_AND_CURSOR_OK")
	call(t, s, "close", map[string]string{"id": shA.ID, "owner": "A"})
	call(t, s, "close", map[string]string{"id": shB.ID, "owner": "B"})
	waitRun(t, s, shA.ID)
	waitRun(t, s, shB.ID)
	call(t, s, "save_workspace", map[string]any{"workspace": Workspace{ID: "bad", Target: "accept", Cwd: hdir + "/missing", Shell: "/bin/sh"}})
	raw, _ := json.Marshal(map[string]string{"id": "bad", "command": "hostname", "owner": "accept"})
	if _, e = s.Call(ctx, "run", raw); e == nil {
		t.Fatal("missing cwd accepted")
	}
	t.Log("MISSING_CWD_NO_FALLBACK_OK")
	if container != "" {
		res, e := ss.Exec(ctx, "docker exec "+quote(container)+" mktemp -d /tmp/remote-shell-accept-XXXXXX", sshx.ExecOptions{})
		if e != nil || res.ExitCode != 0 {
			t.Fatal(res, e)
		}
		cdir := strings.TrimSpace(res.Stdout)
		if !strings.HasPrefix(cdir, "/tmp/remote-shell-accept-") {
			t.Fatal(cdir)
		}
		defer func() {
			_, e := ss.Exec(context.Background(), "docker exec "+quote(container)+" rm -rf -- "+quote(cdir), sshx.ExecOptions{})
			if e != nil {
				t.Log("container cleanup:", e)
			}
		}()
		call(t, s, "save_workspace", map[string]any{"workspace": Workspace{ID: "docker", Target: "accept", Container: container, Cwd: cdir, Shell: "/bin/sh"}})
		dj := call(t, s, "run", map[string]string{"id": "docker", "owner": "accept", "command": "hostname; pwd; uname -s; printf docker-before > probe; sed -i s/before/after/ probe; cat probe; rm probe"}).(Run)
		waitRun(t, s, dj.ID)
		out, e := s.Log(dj.ID)
		if e != nil || !strings.Contains(string(out), cdir) || !strings.Contains(string(out), "docker-after") || !strings.Contains(string(out), dj.ContainerID[:12]) {
			t.Fatal(string(out), e, dj.ContainerID)
		}
		t.Logf("DOCKER_JOB_OK container=%s cwd=%s output=%q", dj.ContainerID, cdir, string(out))
		ds := call(t, s, "open", map[string]string{"id": "docker", "owner": "interactive"}).(Run)
		call(t, s, "write", map[string]string{"id": ds.ID, "owner": "interactive", "data": "export RS_DOCKER=kept; printf 'DOCKER:%s:%s\\n' \"$PWD\" \"$RS_DOCKER\"\n"})
		waitOutput(t, s, ds.ID, "DOCKER:"+cdir+":kept")
		hs := call(t, s, "open", map[string]string{"id": "host", "owner": "parallel-host"}).(Run)
		errs := make(chan error, 2)
		for _, input := range []map[string]string{{"id": hs.ID, "owner": "parallel-host", "data": "printf HOST_PARALLEL; pwd; hostname\n"}, {"id": ds.ID, "owner": "interactive", "data": "printf CONTAINER_PARALLEL; pwd; hostname\n"}} {
			input := input
			go func() { b, _ := json.Marshal(input); _, e := s.Call(ctx, "write", b); errs <- e }()
		}
		for i := 0; i < 2; i++ {
			if e := <-errs; e != nil {
				t.Fatal(e)
			}
		}
		waitOutput(t, s, hs.ID, "HOST_PARALLEL"+hdir)
		waitOutput(t, s, ds.ID, "CONTAINER_PARALLEL"+cdir)
		call(t, s, "close", map[string]string{"id": hs.ID, "owner": "parallel-host"})
		waitRun(t, s, hs.ID)
		t.Log("HOST_AND_DOCKER_WORKSPACES_CONCURRENT_OK")
		call(t, s, "close", map[string]string{"id": ds.ID, "owner": "interactive"})
		waitRun(t, s, ds.ID)
		t.Log("DOCKER_PTY_STATE_OK")
	}
	// Fresh service instance has saved bindings and archive, never a fake restored shell.
	s2, e := New(dir, sshx.NewManager())
	if e != nil {
		t.Fatal(e)
	}
	arch, e := s2.Log(job.ID)
	if e != nil || string(arch) != string(log) {
		t.Fatal("archive changed", e)
	}
	t.Log("RESTART_LOG_PERSISTENCE_OK", filepath.Base(dir))
	// Dedicated extra connection; closing it must make the old shell fail.
	call(t, s, "save_target", map[string]any{"target": Target{ID: "drop", Host: host, User: user, Key: key}})
	call(t, s, "save_workspace", map[string]any{"workspace": Workspace{ID: "drop", Target: "drop", Cwd: "/tmp", Shell: "/bin/sh"}})
	dr := call(t, s, "open", map[string]string{"id": "drop", "owner": "disconnect-test"}).(Run)
	call(t, s, "disconnect", map[string]string{"id": "drop"})
	raw, _ = json.Marshal(map[string]string{"id": dr.ID, "owner": "disconnect-test", "data": "hostname\n"})
	if _, e = s.Call(ctx, "write", raw); e == nil {
		t.Fatal("write succeeded after disconnect")
	}
	t.Log("DISCONNECT_FAILS_CLOSED_OK")
}
func waitRun(t *testing.T, s *Service, id string) {
	t.Helper()
	until := time.Now().Add(20 * time.Second)
	for time.Now().Before(until) {
		s.mu.Lock()
		r := s.runs[id]
		done := r.Status != "running"
		s.mu.Unlock()
		if done {
			return
		}
		time.Sleep(30 * time.Millisecond)
	}
	t.Fatal("run did not end", id)
}
func waitOutput(t *testing.T, s *Service, id, want string) {
	t.Helper()
	until := time.Now().Add(12 * time.Second)
	for time.Now().Before(until) {
		b, e := s.Log(id)
		if e != nil {
			t.Fatal(e)
		}
		if strings.Contains(string(b), want) {
			return
		}
		time.Sleep(60 * time.Millisecond)
	}
	b, _ := s.Log(id)
	t.Fatal(fmt.Sprintf("output missing %q: %q", want, string(b)))
}

// Read-only direct SSH / Docker acceptance, no saved remote workspace.
func TestDirectTargetRemote(t *testing.T) {
	host := os.Getenv("REMOTE_SHELL_TEST_HOST")
	if host == "" {
		t.Skip("set REMOTE_SHELL_TEST_HOST")
	}
	m := sshx.NewManager()
	defer m.CloseAll()
	s, err := New(t.TempDir(), m)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	call(t, s, "save_target", map[string]any{"target": Target{ID: "accept", Host: host, User: os.Getenv("REMOTE_SHELL_TEST_USER"), Key: os.Getenv("REMOTE_SHELL_TEST_KEY")}})
	for _, container := range []string{"", os.Getenv("REMOTE_SHELL_TEST_CONTAINER")} {
		if container == "" && len(s.runs) > 0 {
			continue
		}
		args := map[string]string{"target_id": "accept", "owner": "direct-test", "command": "hostname; pwd; uname -s", "container": container}
		r := call(t, s, "run", args).(Run)
		waitRun(t, s, r.ID)
		data, err := s.Log(r.ID)
		if err != nil || !strings.Contains(string(data), "Linux") || !strings.HasPrefix(r.Workspace.Cwd, "/") {
			t.Fatal(r, string(data), err)
		}
		t.Logf("direct container=%q cwd=%q output=%q", container, r.Workspace.Cwd, string(data))
	}
	if len(s.config.Workspaces) != 0 {
		t.Fatal("created saved workspace")
	}
	raw, _ := json.Marshal(map[string]string{"target_id": "accept", "owner": "direct-test", "cwd": "/tmp/remote-shell-nonexistent-direct-9edbca", "command": "hostname"})
	if _, err := s.Call(context.Background(), "run", raw); err == nil {
		t.Fatal("invalid cwd did not fail")
	}
}
