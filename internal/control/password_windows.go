//go:build windows

package control

import (
	"encoding/base64"
	"errors"
	"golang.org/x/sys/windows"
	"unsafe"
)

func protectPassword(password string) (string, error) {
	b := []byte(password)
	if len(b) == 0 {
		return "", nil
	}
	defer clear(b)
	in := windows.DataBlob{Size: uint32(len(b)), Data: &b[0]}
	var out windows.DataBlob
	if err := windows.CryptProtectData(&in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out); err != nil {
		return "", errors.New("无法使用 Windows 用户凭据加密密码")
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	return base64.StdEncoding.EncodeToString(unsafe.Slice(out.Data, int(out.Size))), nil
}
func unprotectPassword(cipher string) (string, error) {
	b, err := base64.StdEncoding.DecodeString(cipher)
	if err != nil || len(b) == 0 {
		return "", errors.New("已保存密码损坏，请重新填写")
	}
	in := windows.DataBlob{Size: uint32(len(b)), Data: &b[0]}
	var out windows.DataBlob
	if err := windows.CryptUnprotectData(&in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out); err != nil {
		return "", errors.New("无法解密已保存密码，请使用原 Windows 用户或重新填写密码")
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	plain := unsafe.Slice(out.Data, int(out.Size))
	defer clear(plain)
	return string(plain), nil
}
