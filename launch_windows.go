package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

func init() {
	path, err := os.Executable()
	if err != nil || os.Chdir(filepath.Dir(path)) != nil {
		panic("无法定位程序目录")
	}
}
func openWorkbench() {
	if len(os.Args) > 1 && os.Args[1] == "--background" {
		return
	}
	cmd := exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", "http://127.0.0.1:8765/?v=0.6.2")
	if cmd.Run() != nil {
		startupError("后台已运行。请在浏览器打开 http://127.0.0.1:8765/?v=0.6.2")
	}
}
func startupError(msg string) { dialog(msg, 0x30) }
func hideCLI(cmd *exec.Cmd)   { cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true} }

func pickDirectory() string {
	cmd := exec.Command("powershell.exe", "-NoProfile", "-STA", "-Command", `[Console]::OutputEncoding=[System.Text.Encoding]::UTF8; Add-Type -AssemblyName System.Windows.Forms; $dialog=New-Object System.Windows.Forms.FolderBrowserDialog; if($dialog.ShowDialog() -eq 'OK'){[Console]::Write($dialog.SelectedPath)}`)
	hideCLI(cmd)
	b, e := cmd.Output()
	check(e == nil, "无法打开目录选择器，请手动输入路径")
	return strings.TrimSpace(string(b))
}

func openDirectory(path string) {
	cmd := exec.Command("explorer.exe", path)
	check(cmd.Start() == nil, "无法打开资源管理器")
	go cmd.Wait()
}
