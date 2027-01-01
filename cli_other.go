//go:build !windows

package main

import "os/exec"
import "fmt"
import "net"

func hideCLI(cmd *exec.Cmd) {}

func pickDirectory() string     { return "" }
func openDirectory(path string) { panic("仅 Windows 支持打开目录") }

func openWorkbench()                        {}
func startupError(msg string)               { fmt.Println(msg) }
func watchStop(net.Listener)                {}
func controlExisting(stop bool) bool        { panic("8765 已占用，未启动重复服务") }
func dialog(msg string, flags uintptr) bool { fmt.Println(msg); return false }
