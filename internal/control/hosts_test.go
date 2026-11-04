package control

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"github.com/jaenster/remote-shell-mcp/internal/privatefs"
	"github.com/jaenster/remote-shell-mcp/internal/sshx"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
	"net"
	"strings"
	"testing"
)

func TestHostTrustRejectsReplacement(t *testing.T) {
	_, k, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	signer, e := ssh.NewSignerFromKey(k)
	if e != nil {
		t.Fatal(e)
	}
	ln, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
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
				cfg := &ssh.ServerConfig{NoClientAuth: true}
				cfg.AddHostKey(signer)
				sc, _, _, _ := ssh.NewServerConn(c, cfg)
				if sc != nil {
					sc.Close()
				}
			}()
		}
	}()
	s, e := New(t.TempDir(), sshx.NewManager())
	if e != nil {
		t.Fatal(e)
	}
	target := Target{ID: "trust", Host: ln.Addr().String(), User: "test"}
	call(t, s, "save_target", map[string]any{"target": target})
	v, e := s.scan(context.Background(), "trust")
	if e != nil {
		t.Fatal(e)
	}
	scan := v.(map[string]string)
	if _, e = s.trust(context.Background(), "trust", scan["key"]); e != nil {
		t.Fatal(e)
	}
	_, other, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	otherSigner, _ := ssh.NewSignerFromKey(other)
	if e = privatefs.Write(s.knownHosts(target), []byte(knownhosts.Line([]string{knownhosts.Normalize(target.Host)}, otherSigner.PublicKey())+"\n")); e != nil {
		t.Fatal(e)
	}
	if _, e = s.trust(context.Background(), "trust", scan["key"]); e == nil || !strings.Contains(e.Error(), "拒绝替换") {
		t.Fatal("changed key not rejected", e)
	}
}
