//go:build windows

package main

import "syscall"

// platHide marks a file or folder hidden (the loader does not care about attributes).
func platHide(path string) {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return
	}
	a, err := syscall.GetFileAttributes(p)
	if err != nil {
		return
	}
	_ = syscall.SetFileAttributes(p, a|syscall.FILE_ATTRIBUTE_HIDDEN)
}
