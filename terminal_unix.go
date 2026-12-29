//go:build !windows

package main

import (
	"syscall"
	"unsafe"
)

func isTerminal(fd uintptr) bool {
	var ws struct {
		Row    uint16
		Col    uint16
		Xpixel uint16
		Ypixel uint16
	}
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, syscall.TIOCGWINSZ, uintptr(unsafe.Pointer(&ws)))
	return errno == 0
}

func helpColor(fd uintptr) (bool, func()) {
	return isTerminal(fd), func() {}
}
