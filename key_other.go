//go:build !windows

package main

func protectKey(data []byte, decrypt bool) []byte { return nil }
