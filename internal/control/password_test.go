package control

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/jaenster/remote-shell-mcp/internal/privatefs"
	"github.com/jaenster/remote-shell-mcp/internal/sshx"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

func TestPasswordConnectionLifecycle(t *testing.T) {
	const secret = "test-only-password-!42"
	_, key, _ := ed25519.GenerateKey(rand.Reader)
	signer, _ := ssh.NewSignerFromKey(key)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, e := ln.Accept()
			if e != nil {
				return
			}
			go func() {
				defer c.Close()
				cfg := &ssh.ServerConfig{PasswordCallback: func(c ssh.ConnMetadata, p []byte) (*ssh.Permissions, error) {
					if c.User() == "test" && string(p) == secret {
						return nil, nil
					}
					return nil, fmt.Errorf("authentication rejected")
				}}
				cfg.AddHostKey(signer)
				sc, ch, req, e := ssh.NewServerConn(c, cfg)
				if e != nil {
					return
				}
				defer sc.Close()
				go ssh.DiscardRequests(req)
				for v := range ch {
					v.Reject(ssh.UnknownChannelType, "test server")
				}
			}()
		}
	}()
	dir := t.TempDir()
	s, e := New(dir, sshx.NewManager())
	if e != nil {
		t.Fatal(e)
	}
	target := Target{ID: "password", Host: ln.Addr().String(), User: "test", AuthType: "password", Key: "nonexistent-key-must-not-be-used"}
	call(t, s, "save_target", map[string]any{"target": target})
	if e = privatefs.Write(s.knownHosts(target), []byte(knownhosts.Line([]string{knownhosts.Normalize(target.Host)}, signer.PublicKey())+"\n")); e != nil {
		t.Fatal(e)
	}
	connect := func(p string) error {
		b, _ := json.Marshal(map[string]any{"id": target.ID, "password": p})
		_, e := s.Call(context.Background(), "connect", b)
		return e
	}
	if e = connect(""); e == nil {
		t.Fatal("missing password accepted")
	}
	if e = connect("incorrect-secret"); e == nil {
		t.Fatal("wrong password accepted")
	}
	if e = connect(secret); e != nil {
		t.Fatal(e)
	}
	ss, e := s.ssh.Get(sessionID(target.ID))
	if e != nil || ss.Spec.Persistent {
		t.Fatal("password session must not persist", e)
	}
	b, _ := json.Marshal(call(t, s, "list", map[string]any{}))
	if strings.Contains(string(b), secret) {
		t.Fatal("list leaks password")
	}
	call(t, s, "disconnect", map[string]any{"id": target.ID})
	if e = connect(""); e == nil {
		t.Fatal("reconnect reused password")
	}
	if e = connect(secret); e != nil {
		t.Fatal(e)
	}
	call(t, s, "disconnect", map[string]any{"id": target.ID})
	s, e = New(dir, sshx.NewManager())
	if e != nil {
		t.Fatal(e)
	}
	if e = connect(""); e == nil {
		t.Fatal("restart reused password")
	}
	if runtime.GOOS == "windows" {
		call(t, s, "save_target", map[string]any{"target": target, "password": secret})
		raw, err := os.ReadFile(filepath.Join(dir, "control.json"))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(raw), secret) || !strings.Contains(string(raw), "password_cipher") {
			t.Fatal("password was not encrypted")
		}
		listed, _ := json.Marshal(call(t, s, "list", map[string]any{}))
		if strings.Contains(string(listed), "password_cipher") || !strings.Contains(string(listed), `"has_password":true`) {
			t.Fatal("public credential metadata incorrect")
		}
		if err = connect(""); err != nil {
			t.Fatal("saved password not used", err)
		}
		call(t, s, "disconnect", map[string]any{"id": target.ID})
		s, err = New(dir, sshx.NewManager())
		if err != nil {
			t.Fatal(err)
		}
		// Editing metadata with an empty password retains the saved credential.
		call(t, s, "save_target", map[string]any{"target": target})
		if err = connect(""); err != nil {
			t.Fatal("saved password not retained after restart", err)
		}
		call(t, s, "disconnect", map[string]any{"id": target.ID})
	}
	_, other, _ := ed25519.GenerateKey(rand.Reader)
	otherSigner, _ := ssh.NewSignerFromKey(other)
	if e = privatefs.Write(s.knownHosts(target), []byte(knownhosts.Line([]string{knownhosts.Normalize(target.Host)}, otherSigner.PublicKey())+"\n")); e != nil {
		t.Fatal(e)
	}
	if e = connect(secret); e == nil {
		t.Fatal("host key mismatch accepted")
	}
	if err := filepath.WalkDir(dir, func(p string, d os.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if !d.IsDir() {
			b, e := os.ReadFile(p)
			if e != nil {
				return e
			}
			if strings.Contains(string(b), secret) || strings.Contains(string(b), "incorrect-secret") {
				t.Errorf("password persisted in %s", p)
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
