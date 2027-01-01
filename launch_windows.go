package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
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
	cmd := exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", "http://127.0.0.1:8765/?v=0.3.1")
	if cmd.Run() != nil {
		startupError("后台已运行。请在浏览器打开 http://127.0.0.1:8765/?v=0.3.1")
	}
}
func portOwner() string {
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", `[Console]::OutputEncoding=[Text.Encoding]::UTF8; Get-NetTCPConnection -LocalPort 8765 -State Listen -ErrorAction SilentlyContinue | ForEach-Object { $p=Get-Process -Id $_.OwningProcess; Write-Output ("PID "+$p.Id+"  "+$p.ProcessName+"  "+$p.Path) }`)
	hideCLI(cmd)
	out, _ := cmd.Output()
	return "\n" + strings.TrimSpace(string(out)) + "\n若是旧版 WEX-Grid，请保存工程，在对应目录运行 Stop.cmd 后再启动新版。若本版已运行，可访问 http://127.0.0.1:8765/ 查看版本。"
}
func startupError(msg string) {
	title, _ := syscall.UTF16PtrFromString("WEX-Grid 0.3.1 · 启动提示")
	body, _ := syscall.UTF16PtrFromString(msg)
	syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(body)), uintptr(unsafe.Pointer(title)), 0x30)
}

func hideCLI(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true} }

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
