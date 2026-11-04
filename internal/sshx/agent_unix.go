//go:build !windows

package sshx

import (
	"errors"
	"net"
	"time"
)

func dialAgent(socket string) (net.Conn, error) {
	if socket == "" {
		return nil, errors.New("ssh-agent requested but neither agent_socket nor SSH_AUTH_SOCK is set")
	}
	return net.DialTimeout("unix", socket, 5*time.Second)
}
