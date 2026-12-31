package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
)

func init() {
	path, err := os.Executable()
	if err != nil || os.Chdir(filepath.Dir(path)) != nil {
		panic("无法定位程序目录")
	}
	if len(os.Args) == 1 {
		go func() {
			time.Sleep(450 * time.Millisecond)
			exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", "http://127.0.0.1:8765").Run()
		}()
	}
}

func hideCLI(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true} }
