//go:build windows

package sshx

import (
	"github.com/Microsoft/go-winio"
	"net"
	"strings"
	"time"
)

func dialAgent(socket string) (net.Conn, error) {
	if socket == "" {
		socket = `\\.\pipe\openssh-ssh-agent`
	}
	if strings.HasPrefix(socket, `\\.\pipe\`) {
		timeout := 5 * time.Second
		return winio.DialPipe(socket, &timeout)
	}
	return net.DialTimeout("unix", socket, 5*time.Second)
}
