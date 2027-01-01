//go:build !windows

package main

import "os/exec"

func hideCLI(cmd *exec.Cmd) {}

func pickDirectory() string     { return "" }
func openDirectory(path string) { panic("仅 Windows 支持打开目录") }
