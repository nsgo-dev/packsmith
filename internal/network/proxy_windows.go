package network

import (
	"errors"
	"fmt"
	"syscall"
	"unsafe"
)

const internetSettings = `Software\Microsoft\Windows\CurrentVersion\Internet Settings`

func readSystem() (system, error) {
	fail := func(err error) (system, error) { return system{}, fmt.Errorf("read the system proxy: %w", err) }
	path, err := syscall.UTF16PtrFromString(internetSettings)
	if err != nil {
		return fail(err)
	}
	var key syscall.Handle
	if err := syscall.RegOpenKeyEx(syscall.HKEY_CURRENT_USER, path, 0, syscall.KEY_QUERY_VALUE, &key); err != nil {
		return fail(err)
	}
	defer syscall.RegCloseKey(key)
	enabled, err := value(key, "ProxyEnable", syscall.REG_DWORD)
	if err != nil {
		return fail(err)
	}
	var text [3]string
	for i, name := range []string{"ProxyServer", "ProxyOverride", "AutoConfigURL"} {
		raw, err := value(key, name, syscall.REG_SZ)
		if err != nil {
			return fail(err)
		}
		if len(raw) >= 2 {
			text[i] = syscall.UTF16ToString(unsafe.Slice((*uint16)(unsafe.Pointer(&raw[0])), len(raw)/2))
		}
	}
	return parseRegistry(len(enabled) == 4 && enabled[0] != 0, text[0], text[1], text[2]), nil
}

// value returns the bytes of a value, or nothing if it is not set or has another type.
func value(key syscall.Handle, name string, want uint32) ([]byte, error) {
	n, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return nil, err
	}
	buf := make([]byte, 1024)
	for {
		kind, size := uint32(0), uint32(len(buf))
		err := syscall.RegQueryValueEx(key, n, nil, &kind, &buf[0], &size)
		switch {
		case errors.Is(err, syscall.ERROR_MORE_DATA):
			// The value may grow between two reads, so the buffer never stays the same size.
			buf = make([]byte, max(int(size), 2*len(buf)))
		case errors.Is(err, syscall.ERROR_FILE_NOT_FOUND):
			return nil, nil
		case err != nil:
			return nil, err
		case kind != want:
			return nil, nil
		default:
			return buf[:size], nil
		}
	}
}
