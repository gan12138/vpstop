//go:build windows

package tui

import (
	"unicode/utf16"
	"unicode/utf8"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	kernel32DLL         = windows.NewLazySystemDLL("kernel32.dll")
	procGetConsoleOutCP = kernel32DLL.NewProc("GetConsoleOutputCP")
	procGetOEMCP        = kernel32DLL.NewProc("GetOEMCP")
	procMultiByteToWide = kernel32DLL.NewProc("MultiByteToWideChar")
)

// decodeShellOutput converts Windows cmd/tool output bytes (e.g. GBK CP936 / Big5 CP950)
// into valid UTF-8 using the native Win32 MultiByteToWideChar API (zero binary bloat).
func decodeShellOutput(raw []byte) string {
	if len(raw) == 0 {
		return ""
	}
	if utf8.Valid(raw) {
		return string(raw)
	}

	cp, _, _ := procGetConsoleOutCP.Call()
	if cp == 0 || cp == 65001 {
		cp, _, _ = procGetOEMCP.Call()
	}
	if cp == 0 {
		cp = 936
	}

	if s, ok := multiByteToUTF8(uint32(cp), raw); ok {
		return s
	}
	return string(raw)
}

func multiByteToUTF8(codePage uint32, raw []byte) (string, bool) {
	if len(raw) == 0 {
		return "", true
	}
	n, _, _ := procMultiByteToWide.Call(
		uintptr(codePage),
		0,
		uintptr(unsafe.Pointer(&raw[0])),
		uintptr(len(raw)),
		0,
		0,
	)
	if n == 0 {
		return "", false
	}
	buf := make([]uint16, n)
	written, _, _ := procMultiByteToWide.Call(
		uintptr(codePage),
		0,
		uintptr(unsafe.Pointer(&raw[0])),
		uintptr(len(raw)),
		uintptr(unsafe.Pointer(&buf[0])),
		n,
	)
	if written == 0 {
		return "", false
	}
	return string(utf16.Decode(buf[:written])), true
}
