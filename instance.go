package main

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"
)

const version = "0.6.2"
const endpoint = "http://127.0.0.1:8765"

// Older builds also identify themselves via MCP initialize.
func runningVersion(base string) string {
	client := http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Post(base+"/mcp", "application/json", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"WEX-Grid Launcher","version":"1"}}}`))
	if err != nil {
		return ""
	}
	defer res.Body.Close()
	var reply struct {
		Result struct {
			ServerInfo struct{ Name, Version string }
		}
	}
	if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 8192)).Decode(&reply) != nil || reply.Result.ServerInfo.Name != "WEX-Grid" {
		return ""
	}
	v := reply.Result.ServerInfo.Version
	if len(v) > 32 || strings.Trim(v, "0123456789.") != "" {
		return ""
	}
	return v
}
