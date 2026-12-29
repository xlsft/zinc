package main

import "golang.org/x/sys/windows"

func isTerminal(fd uintptr) bool {
	var mode uint32
	return windows.GetConsoleMode(windows.Handle(fd), &mode) == nil
}

func helpColor(fd uintptr) (bool, func()) {
	handle := windows.Handle(fd)
	var mode uint32
	noOp := func() {}
	if windows.GetConsoleMode(handle, &mode) != nil {
		return false, noOp
	}
	const vt = windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING
	if mode&vt != 0 {
		return true, noOp
	}
	if windows.SetConsoleMode(handle, mode|vt) != nil {
		return false, noOp
	}
	return true, func() { _ = windows.SetConsoleMode(handle, mode) }
}
