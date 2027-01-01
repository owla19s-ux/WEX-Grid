//go:build !windows

package main

import "os/exec"
import "fmt"

func hideCLI(cmd *exec.Cmd) {}

func pickDirectory() string     { return "" }
func openDirectory(path string) { panic("仅 Windows 支持打开目录") }

func openWorkbench()          {}
func startupError(msg string) { fmt.Println(msg) }
func portOwner() string       { return "" }
