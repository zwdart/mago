//go:build windows

package i18n

import (
	"syscall"
	"unsafe"
)

// systemLocale 通过 Win32 API 读取用户默认区域名（如 "zh-CN"、"en-US"）。
// Windows 通常不设置 LANG / LC_* 环境变量，因此单独探测。
func systemLocale() string {
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	proc := kernel32.NewProc("GetUserDefaultLocaleName")
	buf := make([]uint16, 85) // LOCALE_NAME_MAX_LENGTH
	ret, _, _ := proc.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if ret == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf)
}
