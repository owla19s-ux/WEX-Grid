package main

import (
	"syscall"
	"unsafe"
)

// User-scoped DPAPI, with interactive prompts disabled.
func protectKey(data []byte, decrypt bool) []byte {
	if len(data) == 0 {
		return nil
	}
	type blob struct {
		Size uint32
		Data *byte
	}
	name := "CryptProtectData"
	if decrypt {
		name = "CryptUnprotectData"
	}
	proc := syscall.NewLazyDLL("crypt32.dll").NewProc(name)
	if proc.Find() != nil {
		return nil
	}
	in := blob{uint32(len(data)), &data[0]}
	var out blob
	ok, _, _ := proc.Call(uintptr(unsafe.Pointer(&in)), 0, 0, 0, 0, 1, uintptr(unsafe.Pointer(&out)))
	if ok == 0 {
		return nil
	}
	defer syscall.LocalFree(syscall.Handle(unsafe.Pointer(out.Data)))
	return append([]byte(nil), unsafe.Slice(out.Data, out.Size)...)
}
