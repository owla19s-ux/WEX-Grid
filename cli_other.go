//go:build !windows

package main

import "os/exec"

func hideCLI(cmd *exec.Cmd) {}

func pickDirectory() string { return "" }
