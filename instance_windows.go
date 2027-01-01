package main

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

var kernel = syscall.NewLazyDLL("kernel32.dll")

func eventName(pid int) *uint16 {
	name, _ := syscall.UTF16PtrFromString(fmt.Sprintf(`Local\WEXGrid.Stop.%d`, pid))
	return name
}

func watchStop(listener net.Listener) {
	h, _, err := kernel.NewProc("CreateEventW").Call(0, 0, 0, uintptr(unsafe.Pointer(eventName(os.Getpid()))))
	if h == 0 {
		panic(err)
	}
	go func() {
		defer syscall.CloseHandle(syscall.Handle(h))
		if state, e := syscall.WaitForSingleObject(syscall.Handle(h), syscall.INFINITE); e == nil && state == 0 {
			// All project reads/writes and exports are serialized on lock.
			lock.Lock()
			listener.Close()
		}
	}()
}

func ownerPID() uint32 {
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", `$ErrorActionPreference='Stop'; (Get-NetTCPConnection -LocalAddress 127.0.0.1 -LocalPort 8765 -State Listen).OwningProcess`)
	hideCLI(cmd)
	out, e := cmd.Output()
	check(e == nil, "无法确认本机监听进程。未停止任何程序。请检查权限或稍后重试。")
	n, e := strconv.ParseUint(strings.TrimSpace(string(out)), 10, 32)
	check(e == nil && n > 0, "无法唯一识别运行实例，未停止任何程序。")
	return uint32(n)
}

func imagePath(h syscall.Handle) string {
	buf := make([]uint16, 32768)
	n := uint32(len(buf))
	ok, _, _ := kernel.NewProc("QueryFullProcessImageNameW").Call(uintptr(h), 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n)))
	check(ok != 0, "无法读取运行程序的路径。请检查是否由其他账户或管理员启动。")
	return syscall.UTF16ToString(buf[:n])
}

func controlExisting(stop bool) bool {
	pid := ownerPID()
	h, e := syscall.OpenProcess(0x1000|syscall.SYNCHRONIZE, false, pid)
	check(e == nil, fmt.Sprintf("无法查询 PID %d。请用启动原服务的账户及权限运行。", pid))
	defer syscall.CloseHandle(h)
	path := imagePath(h)
	check(strings.EqualFold(filepath.Base(path), "WEX-Grid.exe"), "端口由其他程序使用，未停止该程序。\n"+path)
	v := runningVersion(endpoint)
	check(v != "" && ownerPID() == pid, "未通过 WEX-Grid 身份检查，未停止任何程序。\n"+path)
	self, _ := os.Executable()
	if !stop && v == version && strings.EqualFold(path, self) {
		openWorkbench()
		return false
	}
	action := "停止正在运行的实例并切换到当前目录的 " + version
	if stop {
		action = "停止正在运行的实例"
	}
	prompt := fmt.Sprintf("正在运行 WEX-Grid（服务报告版本 %s）\nPID %d\n%s\n\n当前程序\n%s\n\n请先保存所有工程，暂停 AI 写入。停止后远程授权将失效。\n", v, pid, path, self)
	event, _, _ := kernel.NewProc("OpenEventW").Call(2, 0, uintptr(unsafe.Pointer(eventName(int(pid)))))
	if event != 0 {
		defer syscall.CloseHandle(syscall.Handle(event))
	} else {
		check(strings.HasPrefix(v, "0.2.") || v == "0.3.0" || v == "0.3.1", "无法向当前实例发送停止请求，请检查运行账户和权限。")
		prompt += "旧版不支持正常退出请求，确认后将强制结束该进程，可能中断未完成的写入。\n"
	}
	if !dialog(prompt+"\n是否"+action+"？", 0x134) {
		return false
	}
	state, e := syscall.WaitForSingleObject(h, 0)
	check(e == nil && state == syscall.WAIT_TIMEOUT && ownerPID() == pid && runningVersion(endpoint) == v, "运行实例已变化，已取消操作。请重试。")
	if event != 0 {
		ok, _, _ := kernel.NewProc("SetEvent").Call(event)
		check(ok != 0, "无法发送停止请求。")
	} else {
		old, err := syscall.OpenProcess(syscall.PROCESS_TERMINATE|0x1000, false, pid)
		check(err == nil, "无权停止旧版。请使用原启动账户；若旧版以管理员运行，请以管理员权限运行 Stop.cmd。")
		defer syscall.CloseHandle(old)
		check(imagePath(old) == path && ownerPID() == pid && syscall.TerminateProcess(old, 0) == nil, "无法停止旧版，未启动新实例。")
	}
	state, e = syscall.WaitForSingleObject(h, 10000)
	check(e == nil && state == 0, "后台仍在退出或写入，请稍后重试。")
	if stop {
		dialog("WEX-Grid 已停止。", 0x40)
	}
	return !stop
}
func dialog(msg string, flags uintptr) bool {
	title, _ := syscall.UTF16PtrFromString("WEX-Grid " + version + " · 实例管理")
	body, _ := syscall.UTF16PtrFromString(msg)
	button, _, _ := syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(body)), uintptr(unsafe.Pointer(title)), flags)
	return button == 6
}
