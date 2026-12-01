// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 ALIALAB

//go:build !windows

package main

import (
	"os/exec"
	"runtime"
)

func setupConsole() {}

// openFile abre un archivo con el programa predeterminado del sistema.
func openFile(path string) error {
	if runtime.GOOS == "darwin" {
		return exec.Command("open", path).Start()
	}
	return exec.Command("xdg-open", path).Start()
}
