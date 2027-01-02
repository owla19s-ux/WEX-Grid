package main

import (
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestRecoverBearer(t *testing.T) {
	file := filepath.Join(t.TempDir(), "remote.json")
	up := func() (network, error) { return network{Self: "127.0.0.1"}, nil }
	down := func() (network, error) { return network{}, errors.New("offline") }
	m := &remoteAccess{path: file}
	issue := m.manage(M{"action": "grant", "name": "Muse", "scope": "key", "port": "auto"}, up)
	secret := str(issue["token"])
	addr := str(issue["url"])
	raw, err := os.ReadFile(file)
	if err != nil || strings.Contains(string(raw), secret) {
		t.Fatal("verifier storage")
	}
	m.reconcile(down)
	m = &remoteAccess{}
	m.load(file)
	if runtime.GOOS == "windows" && m.copyKey("key:Muse") != secret {
		t.Fatal("copy after restart")
	}
	defer m.control(M{"action": "stop"})
	busy, e := net.Listen("tcp4", strings.TrimPrefix(addr, "http://"))
	if e != nil {
		t.Fatal(e)
	}
	m.reconcile(up)
	if str(m.control(M{"action": "status"})["issue"]) == "" {
		t.Fatal("busy port")
	}
	busy.Close()
	m.reconcile(up)
	try := func(s string, want bool) {
		req, _ := http.NewRequest("POST", addr+"/mcp", strings.NewReader(`{"id":1,"method":"tools/list"}`))
		// Each check targets the current listener after a simulated disconnect.
		req.Close = true
		req.Host = "relay.example"
		req.Header.Set("Authorization", "Bearer "+s)
		req.Header.Set("Content-Type", "application/json")
		r, e := http.DefaultClient.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		if (r.StatusCode == 200) != want || strings.Contains(string(b), "save_project") {
			t.Fatal(r.Status)
		}
	}
	try(secret, true)
	probe := localAI{}
	remote.mu.Lock()
	remote.server = m.server
	remote.mu.Unlock()
	defer func() { remote.mu.Lock(); remote.server = nil; remote.mu.Unlock() }()
	if probe.probe(M{"remote": true, "token": secret})["tools"].(int) < 1 {
		t.Fatal("remote probe")
	}
	m.reconcile(down)
	m.reconcile(up)
	try(secret, true)
	next := str(m.control(M{"action": "rotate", "ip": "key:Muse"})["token"])
	try(secret, false)
	try(next, true)
	if runtime.GOOS == "windows" && m.copyKey("key:Muse") != next {
		t.Fatal("copy after rotation")
	}
	m.control(M{"action": "revoke", "ip": "key:Muse"})
	restored := &remoteAccess{}
	restored.load(file)
	restored.reconcile(up)
	if len(restored.grants) != 0 || restored.server != nil {
		t.Fatal("revoked key restored")
	}
}
