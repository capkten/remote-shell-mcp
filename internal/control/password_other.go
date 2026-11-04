//go:build !windows

package control

import "errors"

func protectPassword(string) (string, error) {
	return "", errors.New("当前平台尚未支持加密保存密码")
}
func unprotectPassword(string) (string, error) {
	return "", errors.New("当前平台无法解密 Windows 保存的密码")
}
