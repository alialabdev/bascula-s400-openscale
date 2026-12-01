// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 ALIALAB

//go:build windows

package main

import (
	"os/exec"
	"syscall"
)

// setupConsole pone la consola en UTF-8 para que se vean bien las tildes.
func setupConsole() {
	k := syscall.NewLazyDLL("kernel32.dll")
	_, _, _ = k.NewProc("SetConsoleOutputCP").Call(65001)
	_, _, _ = k.NewProc("SetConsoleCP").Call(65001)
}

// openFile abre un archivo con el programa predeterminado de Windows.
func openFile(path string) error {
	return exec.Command("rundll32", "url.dll,FileProtocolHandler", path).Start()
}
