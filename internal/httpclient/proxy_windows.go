//go:build windows

package httpclient

import (
	"encoding/binary"
	"net/http"
	"net/url"
	"syscall"
	"unsafe"
)

const internetSettingsKey = `Software\Microsoft\Windows\CurrentVersion\Internet Settings`

func platformSystemProxy(req *http.Request) (*url.URL, error) {
	if req == nil || req.URL == nil {
		return nil, nil
	}
	enabled, server, override, ok := readWindowsInternetSettings()
	if !ok {
		return nil, nil
	}
	return resolveWindowsProxy(req.URL, enabled, server, override)
}

func readWindowsInternetSettings() (enabled bool, proxyServer string, proxyOverride string, ok bool) {
	subkey, err := syscall.UTF16PtrFromString(internetSettingsKey)
	if err != nil {
		return false, "", "", false
	}
	var handle syscall.Handle
	if err := syscall.RegOpenKeyEx(syscall.HKEY_CURRENT_USER, subkey, 0, syscall.KEY_READ, &handle); err != nil {
		return false, "", "", false
	}
	defer syscall.RegCloseKey(handle)

	val, found := regReadDWORD(handle, "ProxyEnable")
	if !found || val == 0 {
		return false, "", "", true
	}
	server, _ := regReadString(handle, "ProxyServer")
	override, _ := regReadString(handle, "ProxyOverride")
	return true, server, override, true
}

func regReadDWORD(h syscall.Handle, name string) (uint32, bool) {
	namePtr, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return 0, false
	}
	var valType uint32
	var buf [4]byte
	bufLen := uint32(len(buf))
	if err := syscall.RegQueryValueEx(h, namePtr, nil, &valType, &buf[0], &bufLen); err != nil {
		return 0, false
	}
	if valType != syscall.REG_DWORD || bufLen < 4 {
		return 0, false
	}
	return binary.LittleEndian.Uint32(buf[:]), true
}

func regReadString(h syscall.Handle, name string) (string, bool) {
	namePtr, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return "", false
	}
	var valType uint32
	var bufLen uint32
	if err := syscall.RegQueryValueEx(h, namePtr, nil, &valType, nil, &bufLen); err != nil || bufLen == 0 {
		return "", false
	}
	if valType != syscall.REG_SZ && valType != syscall.REG_EXPAND_SZ {
		return "", false
	}
	u16 := make([]uint16, (bufLen+1)/2)
	if err := syscall.RegQueryValueEx(h, namePtr, nil, &valType, (*byte)(unsafe.Pointer(&u16[0])), &bufLen); err != nil {
		return "", false
	}
	return syscall.UTF16ToString(u16), true
}
