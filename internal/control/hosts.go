package control

import (
	"context"
	"errors"
	"fmt"
	"github.com/jaenster/remote-shell-mcp/internal/privatefs"
	"github.com/jaenster/remote-shell-mcp/internal/sshx"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func (s *Service) knownHosts(t Target) string {
	if t.KnownHosts != "" {
		return t.KnownHosts
	}
	return filepath.Join(s.dir, "known_hosts")
}
func (s *Service) initHosts() error {
	p := filepath.Join(s.dir, "known_hosts")
	if _, e := os.Stat(p); e == nil {
		return nil
	} else if !os.IsNotExist(e) {
		return e
	}
	home, e := os.UserHomeDir()
	if e != nil {
		return e
	}
	b, e := os.ReadFile(filepath.Join(home, ".ssh", "known_hosts"))
	if e != nil && !os.IsNotExist(e) {
		return e
	}
	return privatefs.Write(p, b)
}
func (s *Service) scan(ctx context.Context, id string) (any, error) {
	t, e := s.target(id)
	if e != nil {
		return nil, e
	}
	addr := t.Host
	if !strings.Contains(addr, ":") {
		addr = net.JoinHostPort(addr, "22")
	}
	if _, _, e = net.SplitHostPort(addr); e != nil {
		return nil, errors.New("指纹扫描请使用明确主机地址及端口（不支持 SSH 别名）")
	}
	d := net.Dialer{Timeout: 10 * time.Second}
	conn, e := d.DialContext(ctx, "tcp", addr)
	if e != nil {
		return nil, e
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(12 * time.Second))
	var key ssh.PublicKey
	conf := &ssh.ClientConfig{User: t.User, HostKeyCallback: func(_ string, _ net.Addr, k ssh.PublicKey) error {
		key = k
		return errors.New("fingerprint probe only")
	}}
	if algs := sshx.HostKeyAlgorithmsFor(s.knownHosts(t), addr); len(algs) > 0 {
		conf.HostKeyAlgorithms = algs
	}
	_, _, _, handshakeErr := ssh.NewClientConn(conn, addr, conf)
	if key == nil {
		return nil, fmt.Errorf("未能取得主机公钥: %w", handshakeErr)
	}
	return map[string]string{"address": addr, "fingerprint": ssh.FingerprintSHA256(key), "key": strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key)))}, nil
}
func (s *Service) trust(ctx context.Context, id, data string) (any, error) {
	t, e := s.target(id)
	if e != nil {
		return nil, e
	}
	if t.KnownHosts != "" {
		return nil, errors.New("自定义 known_hosts 只读，请自行管理或留空使用应用内信任列表")
	}
	v, e := s.scan(ctx, id)
	if e != nil {
		return nil, e
	}
	scan := v.(map[string]string)
	if scan["key"] != data {
		return nil, errors.New("服务器指纹已变化，请重新核对")
	}
	key, _, _, _, e := ssh.ParseAuthorizedKey([]byte(data))
	if e != nil {
		return nil, e
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	path := s.knownHosts(t)
	check, e := knownhosts.New(path)
	if e != nil {
		return nil, e
	}
	addr := scan["address"]
	remote, e := net.ResolveTCPAddr("tcp", addr)
	if e != nil {
		return nil, e
	}
	e = check(addr, remote, key)
	if e == nil {
		return true, nil
	}
	var ke *knownhosts.KeyError
	if !errors.As(e, &ke) || len(ke.Want) > 0 {
		return nil, fmt.Errorf("拒绝替换已有主机密钥: %w", e)
	}
	b, e := os.ReadFile(path)
	if e != nil {
		return nil, e
	}
	if len(b) > 0 && b[len(b)-1] != '\n' {
		b = append(b, '\n')
	}
	b = append(b, []byte(knownhosts.Line([]string{knownhosts.Normalize(addr)}, key)+"\n")...)
	return true, privatefs.Write(path, b)
}
