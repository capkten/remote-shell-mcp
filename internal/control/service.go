// Package control owns saved targets, explicit workspace bindings and managed runs.
package control

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"github.com/jaenster/remote-shell-mcp/internal/privatefs"
	"github.com/jaenster/remote-shell-mcp/internal/sshx"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

type Target struct {
	MaxActiveRuns  int    `json:"max_active_runs,omitempty"`
	PasswordCipher string `json:"password_cipher,omitempty"`
	HasPassword    bool   `json:"has_password,omitempty"`
	AuthType       string `json:"auth_type,omitempty"`
	ID             string `json:"id"`
	Name           string `json:"name"`
	Host           string `json:"host"`
	User           string `json:"user"`
	Key            string `json:"key"`
	KnownHosts     string `json:"known_hosts"`
}
type Workspace struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Target    string `json:"target"`
	Container string `json:"container"`
	Cwd       string `json:"cwd"`
	Shell     string `json:"shell"`
}
type Config struct {
	MaxActiveRuns int         `json:"max_active_runs,omitempty"`
	Version       int         `json:"version"`
	Targets       []Target    `json:"targets"`
	Workspaces    []Workspace `json:"workspaces"`
}
type Run struct {
	ID          string    `json:"id"`
	Workspace   Workspace `json:"workspace"`
	Owner       string    `json:"owner"`
	Kind        string    `json:"kind"`
	Command     string    `json:"command,omitempty"`
	Title       string    `json:"title,omitempty"`
	ContainerID string    `json:"container_id,omitempty"`
	Started     time.Time `json:"started"`
	Status      string    `json:"status"`
	ExitCode    *int      `json:"exit_code,omitempty"`
	Error       string    `json:"error,omitempty"`
	LastInput   time.Time `json:"last_input,omitempty"`
	sh          *sshx.Shell
	cancelled   bool
}
type Service struct {
	mu        sync.Mutex
	ssh       *sshx.Manager
	dir       string
	config    Config
	runs      map[string]*Run
	gates     map[string]chan struct{}
	connectMu sync.Mutex
}

func publicTarget(t Target) Target {
	t.HasPassword = t.PasswordCipher != ""
	t.PasswordCipher = ""
	return t
}
func publicTargets(ts []Target) []Target {
	out := make([]Target, len(ts))
	for i, t := range ts {
		out[i] = publicTarget(t)
	}
	return out
}

var identifier = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$`)

func New(dir string, m *sshx.Manager) (*Service, error) {
	if e := privatefs.Dir(dir); e != nil {
		return nil, e
	}
	if e := privatefs.Dir(filepath.Join(dir, "logs")); e != nil {
		return nil, e
	}
	s := &Service{dir: dir, ssh: m, runs: map[string]*Run{}, gates: map[string]chan struct{}{}}
	b, e := os.ReadFile(filepath.Join(dir, "control.json"))
	if e == nil {
		if e = json.Unmarshal(b, &s.config); e != nil {
			return nil, e
		}
	} else if !os.IsNotExist(e) {
		return nil, e
	}
	if e := s.initHosts(); e != nil {
		return nil, e
	}
	s.config.Version = 1
	entries, _ := filepath.Glob(filepath.Join(dir, "logs", "*.json"))
	for _, p := range entries {
		b, e := os.ReadFile(p)
		if e != nil {
			return nil, e
		}
		var r Run
		if e = json.Unmarshal(b, &r); e != nil {
			return nil, e
		}
		if r.Status == "running" {
			r.Status = "interrupted"
			r.Error = "管理服务重启，原终端不可恢复；请显式创建新 Shell"
		}
		s.runs[r.ID] = &r
	}
	return s, nil
}
func quote(v string) string { return "'" + strings.ReplaceAll(v, "'", `'"'"'`) + "'" }
func (s *Service) saveLocked() error {
	b, e := json.MarshalIndent(s.config, "", "  ")
	if e != nil {
		return e
	}
	return privatefs.Write(filepath.Join(s.dir, "control.json"), b)
}
func (s *Service) recordLocked(r *Run) error {
	b, e := json.MarshalIndent(r, "", "  ")
	if e != nil {
		return e
	}
	return privatefs.Write(filepath.Join(s.dir, "logs", r.ID+".json"), b)
}
func (s *Service) target(id string) (Target, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, t := range s.config.Targets {
		if t.ID == id {
			return t, nil
		}
	}
	return Target{}, errors.New("服务器不存在: " + id)
}
func (s *Service) workspace(id string) (Workspace, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, w := range s.config.Workspaces {
		if w.ID == id {
			return w, nil
		}
	}
	return Workspace{}, errors.New("工作区不存在: " + id)
}
func sessionID(id string) string                            { return "managed-" + id }
func (s *Service) connect(id string) (*sshx.Session, error) { return s.connectPassword(id, "") }
func (s *Service) connectPassword(id, password string) (*sshx.Session, error) {
	s.connectMu.Lock()
	defer s.connectMu.Unlock()
	t, e := s.target(id)
	if e != nil {
		return nil, e
	}
	if ss, e := s.ssh.Get(sessionID(id)); e == nil {
		if ss.Info().State == string(sshx.StateConnected) {
			return ss, nil
		}
		return nil, errors.New("连接已断开，请先断开再重新连接；原 Shell 不会自动重建")
	}
	auth := sshx.AuthSpec{KeyPath: t.Key, UseAgent: t.Key == ""}
	switch t.AuthType {
	case "password":
		if password == "" && t.PasswordCipher != "" {
			password, e = unprotectPassword(t.PasswordCipher)
			if e != nil {
				return nil, e
			}
		}
		if password == "" {
			return nil, errors.New("此服务器尚未保存密码，请编辑服务器填写密码；不会回退到私钥或本地执行")
		}
		auth = sshx.AuthSpec{Password: password}
	case "agent":
		auth = sshx.AuthSpec{UseAgent: true}
	case "key":
		auth = sshx.AuthSpec{KeyPath: t.Key}
	}
	return s.ssh.Connect(sessionID(id), sshx.ConnectSpec{User: t.User, Addresses: []string{t.Host}, Auth: auth, KnownHostsPath: s.knownHosts(t), DisableSSHConfig: false, Keepalive: sshx.Duration(15 * time.Second), Timeout: sshx.Duration(15 * time.Second)})
}
func (s *Service) gate(ctx context.Context, id string) (func(), error) {
	s.mu.Lock()
	g := s.gates[id]
	if g == nil {
		g = make(chan struct{}, 2)
		s.gates[id] = g
	}
	s.mu.Unlock()
	select {
	case g <- struct{}{}:
		return func() { <-g }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
func (s *Service) exec(ctx context.Context, t, cmd string) (*sshx.ExecResult, error) {
	release, e := s.gate(ctx, t)
	if e != nil {
		return nil, e
	}
	defer release()
	ss, e := s.connect(t)
	if e != nil {
		return nil, e
	}
	return ss.Exec(ctx, cmd, sshx.ExecOptions{})
}
func (s *Service) Call(ctx context.Context, op string, b json.RawMessage) (any, error) {
	var a struct {
		MaxActiveRuns int       `json:"max_active_runs"`
		Password      string    `json:"password"`
		TargetID      string    `json:"target_id"`
		Cwd           string    `json:"cwd"`
		Container     string    `json:"container"`
		Shell         string    `json:"shell"`
		ID            string    `json:"id"`
		Title         string    `json:"title"`
		Target        Target    `json:"target"`
		Workspace     Workspace `json:"workspace"`
		Owner         string    `json:"owner"`
		Command       string    `json:"command"`
		Data          string    `json:"data"`
		Cursor        int64     `json:"cursor"`
		Rows          int       `json:"rows"`
		Cols          int       `json:"cols"`
	}
	if len(b) > 0 {
		if e := json.Unmarshal(b, &a); e != nil {
			return nil, e
		}
	}
	switch op {
	case "scan_host":
		return s.scan(ctx, a.ID)
	case "trust_host":
		return s.trust(ctx, a.ID, a.Data)
	case "delete_run":
		s.mu.Lock()
		defer s.mu.Unlock()
		r := s.runs[a.ID]
		if r == nil {
			return nil, errors.New("记录不存在")
		}
		if r.Status == "running" {
			return nil, errors.New("请先关闭运行中的 Shell/任务")
		}
		for _, suffix := range []string{".log.1", ".log", ".json"} {
			if e := os.Remove(filepath.Join(s.dir, "logs", r.ID+suffix)); e != nil && !os.IsNotExist(e) {
				return nil, e
			}
		}
		if ss, e := s.ssh.Get(sessionID(r.Workspace.Target)); e == nil {
			_ = ss.CloseShell(r.ID)
		}
		delete(s.runs, a.ID)
		return true, nil
	case "list":
		s.mu.Lock()
		defer s.mu.Unlock()
		runs := make([]Run, 0, len(s.runs))
		for _, r := range s.runs {
			c := *r
			if r.sh != nil {
				info := r.sh.Info()
				c.ExitCode = info.ExitCode
				if info.ExitError != "" {
					c.Error = info.ExitError
				}
			}
			runs = append(runs, c)
		}
		return struct {
			DirectTargets bool               `json:"direct_targets"`
			Config        Config             `json:"config"`
			Runs          []Run              `json:"runs"`
			Connections   []sshx.SessionInfo `json:"connections"`
		}{true, Config{MaxActiveRuns: s.defaultLimitLocked(), Version: s.config.Version, Targets: publicTargets(s.config.Targets), Workspaces: append([]Workspace(nil), s.config.Workspaces...)}, runs, s.ssh.List()}, nil
	case "save_limits":
		if a.MaxActiveRuns < 0 || a.MaxActiveRuns > 64 || (a.ID == "" && a.MaxActiveRuns == 0) {
			return nil, errors.New("全局上限须为 1–64；服务器可设为 0 继承全局")
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		old := s.config.MaxActiveRuns
		index := -1
		if a.ID != "" {
			for i := range s.config.Targets {
				if s.config.Targets[i].ID == a.ID {
					index = i
					break
				}
			}
			if index < 0 {
				return nil, errors.New("服务器不存在")
			}
			old = s.config.Targets[index].MaxActiveRuns
			s.config.Targets[index].MaxActiveRuns = a.MaxActiveRuns
		} else {
			s.config.MaxActiveRuns = a.MaxActiveRuns
		}
		if e := s.saveLocked(); e != nil {
			if index < 0 {
				s.config.MaxActiveRuns = old
			} else {
				s.config.Targets[index].MaxActiveRuns = old
			}
			return nil, e
		}
		return true, nil
	case "save_target":
		t := a.Target
		if t.MaxActiveRuns < 0 || t.MaxActiveRuns > 64 {
			return nil, errors.New("服务器上限须为 0–64")
		}
		t.PasswordCipher = ""
		t.HasPassword = false
		switch t.AuthType {
		case "", "auto", "password", "key", "agent":
		default:
			return nil, errors.New("不支持的登录方式")
		}
		if t.AuthType == "password" && t.User == "" {
			return nil, errors.New("密码登录需要填写 SSH 用户名")
		}
		if t.AuthType == "key" && t.Key == "" {
			return nil, errors.New("私钥登录需要填写私钥路径")
		}
		if !identifier.MatchString(t.ID) || t.Host == "" {
			return nil, errors.New("需要有效服务器标识和主机地址")
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		if _, e := s.ssh.Get(sessionID(t.ID)); e == nil {
			return nil, errors.New("编辑服务器前请先断开连接")
		}
		if t.AuthType == "password" {
			t.Key = ""
			if a.Password != "" {
				var err error
				t.PasswordCipher, err = protectPassword(a.Password)
				if err != nil {
					return nil, err
				}
			} else {
				for _, old := range s.config.Targets {
					if old.ID == t.ID && old.Host == t.Host && old.User == t.User {
						t.PasswordCipher = old.PasswordCipher
					}
				}
			}
		} else if t.AuthType == "agent" {
			t.Key = ""
		}
		for i, v := range s.config.Targets {
			if v.ID == t.ID {
				old := s.config.Targets[i]
				s.config.Targets[i] = t
				if e := s.saveLocked(); e != nil {
					s.config.Targets[i] = old
					return nil, e
				}
				return publicTarget(t), nil
			}
		}
		s.config.Targets = append(s.config.Targets, t)
		if e := s.saveLocked(); e != nil {
			s.config.Targets = s.config.Targets[:len(s.config.Targets)-1]
			return nil, e
		}
		return publicTarget(t), nil
	case "delete_target":
		s.mu.Lock()
		defer s.mu.Unlock()
		if _, e := s.ssh.Get(sessionID(a.ID)); e == nil {
			return nil, errors.New("删除前请先断开连接")
		}
		for _, w := range s.config.Workspaces {
			if w.Target == a.ID {
				return nil, errors.New("请先删除此服务器绑定的工作区")
			}
		}
		old := append([]Target(nil), s.config.Targets...)
		for i, t := range s.config.Targets {
			if t.ID == a.ID {
				s.config.Targets = append(s.config.Targets[:i], s.config.Targets[i+1:]...)
				break
			}
		}
		if e := s.saveLocked(); e != nil {
			s.config.Targets = old
			return nil, e
		}
		return true, nil
	case "save_workspace":
		w := a.Workspace
		if !identifier.MatchString(w.ID) || !strings.HasPrefix(w.Cwd, "/") || strings.ContainsAny(w.Cwd, "\x00\r\n") {
			return nil, errors.New("工作区需要有效标识与远程绝对目录（以 / 开始）")
		}
		if w.Shell == "" {
			w.Shell = "/bin/sh"
		}
		if w.Shell != "/bin/sh" && w.Shell != "/bin/bash" {
			return nil, errors.New("Shell 请选择 /bin/sh 或 /bin/bash")
		}
		if _, e := s.target(w.Target); e != nil {
			return nil, e
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		for i, v := range s.config.Workspaces {
			if v.ID == w.ID {
				old := s.config.Workspaces[i]
				s.config.Workspaces[i] = w
				if e := s.saveLocked(); e != nil {
					s.config.Workspaces[i] = old
					return nil, e
				}
				return w, nil
			}
		}
		s.config.Workspaces = append(s.config.Workspaces, w)
		if e := s.saveLocked(); e != nil {
			s.config.Workspaces = s.config.Workspaces[:len(s.config.Workspaces)-1]
			return nil, e
		}
		return w, nil
	case "delete_workspace":
		s.mu.Lock()
		defer s.mu.Unlock()
		old := append([]Workspace(nil), s.config.Workspaces...)
		for i, w := range s.config.Workspaces {
			if w.ID == a.ID {
				s.config.Workspaces = append(s.config.Workspaces[:i], s.config.Workspaces[i+1:]...)
				break
			}
		}
		if e := s.saveLocked(); e != nil {
			s.config.Workspaces = old
			return nil, e
		}
		return true, nil
	case "connect":
		ss, e := s.connectPassword(a.ID, a.Password)
		if e != nil {
			return nil, e
		}
		return ss.Info(), nil
	case "disconnect":
		if e := s.ssh.Disconnect(sessionID(a.ID)); e != nil {
			return nil, e
		}
		return true, nil
	case "containers":
		r, e := s.exec(ctx, a.ID, "docker ps --no-trunc --format '{{json .}}'")
		if e != nil {
			return nil, e
		}
		if r.ExitCode != 0 {
			return nil, errors.New(r.Stderr)
		}
		rows := []map[string]any{}
		for _, line := range strings.Split(strings.TrimSpace(r.Stdout), "\n") {
			if line == "" {
				continue
			}
			var row map[string]any
			if e = json.Unmarshal([]byte(line), &row); e != nil {
				return nil, e
			}
			rows = append(rows, row)
		}
		return rows, nil
	case "open", "run":
		if a.TargetID != "" {
			if a.ID != "" {
				return nil, errors.New("id 与 target_id 不能同时指定")
			}
			w, err := s.directWorkspace(a.TargetID, a.Cwd, a.Container, a.Shell)
			if err != nil {
				return nil, err
			}
			return s.openDestination(ctx, w, a.Owner, a.Title, a.Command, op == "run")
		}
		if a.Cwd != "" || a.Container != "" || a.Shell != "" {
			return nil, errors.New("目录和容器参数需要 target_id，不能覆盖已保存工作区")
		}
		return s.open(ctx, a.ID, a.Owner, a.Title, a.Command, op == "run")
	case "read", "write", "resize", "close":
		s.mu.Lock()
		stored := s.runs[a.ID]
		var r *Run
		if stored != nil {
			copy := *stored
			r = &copy
		}
		s.mu.Unlock()
		if r == nil {
			return nil, errors.New("Shell/任务不存在")
		}
		if op == "read" {
			if a.Cursor < 0 {
				return nil, errors.New("cursor 必须非负")
			}
			if r.sh == nil {
				return nil, errors.New("历史会话请使用下载日志；服务重启后不能恢复终端")
			}
			return r.sh.ReadCursor(a.Cursor), nil
		}
		if a.Owner == "" || a.Owner != r.Owner {
			return nil, errors.New("owner 必须与此 Shell/任务的所有者标签一致，未发送任何输入")
		}
		if r.sh == nil {
			return nil, errors.New("Shell 已结束，不能恢复或回退本地")
		}
		switch op {
		case "write":
			if len(a.Data) > 65536 {
				return nil, errors.New("单次输入超过 64 KiB")
			}
			n, e := r.sh.Write([]byte(a.Data))
			if e != nil {
				return nil, e
			}
			s.mu.Lock()
			if current := s.runs[a.ID]; current != nil {
				current.LastInput = time.Now()
			}
			s.mu.Unlock()
			return n, nil
		case "resize":
			if a.Rows < 1 || a.Rows > 500 || a.Cols < 1 || a.Cols > 1000 {
				return nil, errors.New("无效终端尺寸")
			}
			return true, r.sh.Resize(a.Rows, a.Cols)
		case "close":
			s.mu.Lock()
			if current := s.runs[a.ID]; current != nil {
				current.cancelled = true
			}
			s.mu.Unlock()
			return true, r.sh.Close()
		}
	}
	return nil, fmt.Errorf("未知操作 %q", op)
}
func (s *Service) open(ctx context.Context, id, owner, title, command string, job bool) (any, error) {
	w, e := s.workspace(id)
	if e != nil {
		return nil, e
	}
	return s.openDestination(ctx, w, owner, title, command, job)
}

// directWorkspace is ephemeral: saved targets supply credentials; no config is written.
func (s *Service) directWorkspace(target, cwd, container, shell string) (Workspace, error) {
	if _, err := s.target(target); err != nil {
		return Workspace{}, err
	}
	if cwd != "" && (!strings.HasPrefix(cwd, "/") || strings.ContainsAny(cwd, "\x00\r\n")) {
		return Workspace{}, errors.New("cwd 必须是远程绝对目录")
	}
	if strings.HasPrefix(container, "-") || strings.ContainsAny(container, "\x00\r\n") {
		return Workspace{}, errors.New("无效容器标识")
	}
	if shell == "" {
		shell = "/bin/sh"
	}
	if shell != "/bin/sh" && shell != "/bin/bash" {
		return Workspace{}, errors.New("Shell 请选择 /bin/sh 或 /bin/bash")
	}
	return Workspace{ID: "server-" + target, Name: target, Target: target, Cwd: cwd, Container: container, Shell: shell}, nil
}
func (s *Service) openDestination(ctx context.Context, w Workspace, owner, title, command string, job bool) (any, error) {
	if strings.TrimSpace(owner) == "" {
		return nil, errors.New("请提供 owner 标签，用于防止误操作其他 Shell")
	}
	if job && strings.TrimSpace(command) == "" {
		return nil, errors.New("任务命令不能为空")
	}
	if len(command) > 65536 {
		return nil, errors.New("任务命令过长")
	}
	release, e := s.gate(ctx, w.Target)
	if e != nil {
		return nil, e
	}
	defer release()
	ss, e := s.connect(w.Target)
	if e != nil {
		return nil, e
	}
	containerID := ""
	if w.Container != "" {
		if strings.HasPrefix(w.Container, "-") || strings.ContainsAny(w.Container, "\x00\r\n") {
			return nil, errors.New("无效容器标识")
		}
		res, e := ss.Exec(ctx, "docker inspect --type container --format '{{.Id}} {{.State.Running}}' "+quote(w.Container), sshx.ExecOptions{})
		if e != nil {
			return nil, e
		}
		parts := strings.Fields(res.Stdout)
		if res.ExitCode != 0 || len(parts) != 2 || parts[1] != "true" || len(parts[0]) != 64 {
			return nil, fmt.Errorf("容器不可用: %s %s", res.Stdout, res.Stderr)
		}
		containerID = parts[0]
	}
	if w.Cwd == "" {
		probe := "pwd -P"
		if containerID != "" {
			probe = "docker exec " + quote(containerID) + " /bin/sh -c " + quote(probe)
		}
		result, err := ss.Exec(ctx, probe, sshx.ExecOptions{})
		if err != nil {
			return nil, err
		}
		cwd := strings.TrimRight(result.Stdout, "\r\n")
		if result.ExitCode != 0 || !strings.HasPrefix(cwd, "/") || strings.ContainsAny(cwd, "\x00\r\n") {
			return nil, errors.New("无法确定远端默认目录，不会回退本地")
		}
		w.Cwd = cwd
	}
	inner := "cd " + quote(w.Cwd) + " && test -x " + quote(w.Shell) + " && pwd -P"
	check := inner
	if containerID != "" {
		check = "docker exec " + quote(containerID) + " /bin/sh -c " + quote(inner)
	}
	res, e := ss.Exec(ctx, check, sshx.ExecOptions{})
	if e != nil {
		return nil, e
	}
	if res.ExitCode != 0 {
		return nil, fmt.Errorf("工作目录或 Shell 无法访问，不会切换目标: %s", res.Stderr)
	}
	cmd := "cd " + quote(w.Cwd) + " && exec " + quote(w.Shell) + " -l"
	if job {
		cmd = "cd " + quote(w.Cwd) + " && exec " + quote(w.Shell) + " -c " + quote(command)
	}
	if containerID != "" {
		cmd = "docker exec -it -w " + quote(w.Cwd) + " " + quote(containerID) + " " + quote(w.Shell)
		if job {
			cmd += " -c " + quote(command)
		} else {
			cmd += " -l"
		}
	}
	s.mu.Lock()
	if len(s.runs) >= 100 {
		s.mu.Unlock()
		return nil, errors.New("已保留 100 条运行记录，请删除不需要的历史日志后继续")
	}
	if e := s.checkLimitLocked(w.Target); e != nil {
		s.mu.Unlock()
		return nil, e
	}
	rid := uuid.NewString()
	r := &Run{Title: title, ID: rid, Workspace: w, Owner: owner, Kind: "shell", Command: command, ContainerID: containerID, Started: time.Now(), Status: "running"}
	if job {
		r.Kind = "job"
	}
	s.runs[rid] = r
	if e = s.recordLocked(r); e != nil {
		delete(s.runs, rid)
		s.mu.Unlock()
		return nil, e
	}
	s.mu.Unlock()
	sh, e := ss.OpenShell(rid, sshx.ShellOptions{Command: cmd, Rows: 30, Cols: 120, LogPath: filepath.Join(s.dir, "logs", rid+".log")})
	s.mu.Lock()
	if e != nil {
		r.Status = "failed"
		r.Error = e.Error()
		_ = s.recordLocked(r)
		copy := *r
		s.mu.Unlock()
		return copy, e
	}
	r.sh = sh
	copy := *r
	s.mu.Unlock()
	go func() {
		<-sh.Done()
		s.mu.Lock()
		defer s.mu.Unlock()
		info := sh.Info()
		r.ExitCode = info.ExitCode
		r.Error = info.ExitError
		r.Status = "exited"
		if info.ExitError != "" || (info.ExitCode != nil && *info.ExitCode != 0) {
			r.Status = "failed"
		}
		if r.cancelled {
			r.Status = "closed"
		}
		if e := s.recordLocked(r); e != nil {
			r.Error += "; 无法保存状态: " + e.Error()
		}
	}()
	return copy, nil
}
func (s *Service) Log(id string) ([]byte, error) {
	if !identifier.MatchString(id) {
		return nil, errors.New("无效日志标识")
	}
	s.mu.Lock()
	stored := s.runs[id]
	var r *Run
	if stored != nil {
		copy := *stored
		r = &copy
	}
	s.mu.Unlock()
	if r == nil {
		return nil, errors.New("日志不存在")
	}
	if r.sh != nil {
		return r.sh.LogSnapshot()
	}
	p := filepath.Join(s.dir, "logs", id+".log")
	prev, e := os.ReadFile(p + ".1")
	if e != nil && !os.IsNotExist(e) {
		return nil, e
	}
	b, e := os.ReadFile(p)
	if e != nil {
		return nil, e
	}
	return append(prev, b...), nil
}

func (s *Service) Close() {
	s.mu.Lock()
	shells := []*sshx.Shell{}
	for _, r := range s.runs {
		if r.sh != nil && r.Status == "running" {
			shells = append(shells, r.sh)
		}
	}
	s.mu.Unlock()
	for _, sh := range shells {
		_ = sh.Close()
	}
	deadline := time.After(4 * time.Second)
	for _, sh := range shells {
		select {
		case <-sh.Done():
		case <-deadline:
			return
		}
	}
}

// Limit helpers require s.mu; admission and reservation hold the same lock.
func (s *Service) defaultLimitLocked() int {
	if s.config.MaxActiveRuns > 0 {
		return s.config.MaxActiveRuns
	}
	return 4
}
func (s *Service) checkLimitLocked(target string) error {
	limit := s.defaultLimitLocked()
	for _, t := range s.config.Targets {
		if t.ID == target && t.MaxActiveRuns > 0 {
			limit = t.MaxActiveRuns
			break
		}
	}
	active := 0
	for _, r := range s.runs {
		if r.Workspace.Target == target && r.Status == "running" {
			active++
		}
	}
	if active >= limit {
		return fmt.Errorf("服务器 %s 活动 Shell/任务已达上限（%d/%d），请关闭空闲终端或调整连接上限", target, active, limit)
	}
	return nil
}
