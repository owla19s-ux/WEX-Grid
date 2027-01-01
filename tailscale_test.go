package main

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestTailscaleDiscovery(t *testing.T) {
	n, e := decodeNetwork([]byte(`{"BackendState":"Running","TailscaleIPs":["fd7a:115c:a1e0::1","100.64.1.1"],"Peer":{"p":{"HostName":"Phone","TailscaleIPs":["100.64.1.2"]},"q":{"TailscaleIPs":["192.168.0.5"]}}}`))
	if e != nil || n.Self != "100.64.1.1" || len(n.Devices) != 1 || n.Devices[0].Name != "Phone" {
		t.Fatal(n, e)
	}
	for _, raw := range []string{`{"BackendState":"Stopped","TailscaleIPs":["100.64.0.1"]}`, `{"BackendState":"Running","TailscaleIPs":["0.0.0.0"]}`} {
		if _, e := decodeNetwork([]byte(raw)); e == nil {
			t.Fatal("accepted invalid address")
		}
	}
}
func TestRemotePermissions(t *testing.T) {
	host := "100.64.1.1:8766"
	peer := "100.64.1.2"
	m := &remoteAccess{server: &http.Server{Addr: host}, grants: map[string]grant{peer: {token: "secret"}, "100.64.1.3": {Write: true, token: "other"}}}
	request := func(path, body string) *http.Request {
		r := httptest.NewRequest("POST", "http://"+host+path, strings.NewReader(body))
		r.RemoteAddr = peer + ":3000"
		r.Header.Set("Authorization", "Bearer secret")
		r.Header.Set("Content-Type", "application/json")
		return r
	}
	test := func(r *http.Request, want int) string {
		t.Helper()
		w := httptest.NewRecorder()
		m.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatal(w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	r := request("/", "")
	r.SetBasicAuth("grid", "secret")
	if !strings.Contains(test(r, 200), "data-readonly") {
		t.Fatal("missing readonly marker")
	}
	r = request("/", "")
	r.Header.Del("Authorization")
	test(r, 401)
	r = request("/", "")
	r.RemoteAddr = "100.64.1.4:1111"
	test(r, 403)
	r = request("/", "")
	r.RemoteAddr = "100.64.1.3:1111"
	test(r, 401)
	r = request("/", "")
	r.Host = "localhost:8765"
	test(r, 403)
	r = request("/", "")
	r.Header.Set("Origin", "https://example.org")
	test(r, 403)
	test(request("/api/list_projects", "{}"), 200)
	test(request("/api/save_project", "{}"), 403)
	r = request("/api/remote", `{"action":"stop"}`)
	r.RemoteAddr = "100.64.1.3:1111"
	r.Header.Set("Authorization", "Bearer other")
	r.Header.Set("Origin", "http://"+host)
	test(r, 403)
	for _, method := range []string{"save_project", "update_by_code", "set_constraints"} {
		var out M
		raw := test(request("/mcp", `{"id":1,"method":"tools/call","params":{"name":"`+method+`"}}`), 200)
		if json.Unmarshal([]byte(raw), &out) != nil || out["error"] == nil || !strings.Contains(raw, "读取权限") {
			t.Fatal(raw)
		}
	}
	tools := test(request("/mcp", `{"method":"tools/list","id":1}`), 200)
	if strings.Contains(tools, "update_by_code") || !strings.Contains(tools, "get_by_code") {
		t.Fatal(tools)
	}
	status, _ := json.Marshal(m.control(M{"action": "status"}))
	if strings.Contains(string(status), "secret") {
		t.Fatal("token disclosed")
	}
	m.control(M{"action": "revoke", "ip": peer})
	test(request("/", ""), 403)
	m.control(M{"action": "stop"})
	if m.server != nil {
		t.Fatal("still listening")
	}
}

func TestListenerLifecycle(t *testing.T) {
	m := new(remoteAccess)
	lookup := func() (network, error) { return network{"127.0.0.1", []device{{"test", "127.0.0.1"}}}, nil }
	issue := func() M { return m.manage(M{"action": "grant", "ip": "127.0.0.1"}, lookup) }
	one := issue()
	defer m.control(M{"action": "stop"})
	client := http.Client{Timeout: 2 * time.Second}
	try := func(token any, want int) {
		req, _ := http.NewRequest("GET", str(one["url"]), nil)
		req.SetBasicAuth("grid", str(token))
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != want {
			t.Fatalf("got %d want %d", res.StatusCode, want)
		}
	}
	try(one["token"], 200)
	two := issue()
	try(one["token"], 401)
	try(two["token"], 200)
	m.control(M{"action": "revoke", "ip": "127.0.0.1"})
	if res, err := client.Get(str(one["url"])); err == nil {
		res.Body.Close()
		t.Fatal("listener still open")
	}
}

func TestRemotePortConflictAndRetry(t *testing.T) {
	busy, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close()
	_, port, _ := net.SplitHostPort(busy.Addr().String())
	m := new(remoteAccess)
	defer m.control(M{"action": "stop"})
	lookup := func() (network, error) { return network{"127.0.0.1", []device{{"test", "127.0.0.1"}}}, nil }
	issue := func(p string) M { return m.manage(M{"action": "grant", "ip": "127.0.0.1", "port": p}, lookup) }
	func() {
		defer func() {
			if !strings.Contains(fmt.Sprint(recover()), "端口已占用") {
				t.Error("missing bind diagnostic")
			}
		}()
		issue(port)
	}()
	if m.server != nil || len(m.grants) != 0 {
		t.Fatal("failed bind created grant")
	}
	state := issue("auto")
	addr := str(state["url"])
	if !strings.HasPrefix(addr, "http://127.0.0.1:") || addr == "http://"+busy.Addr().String() || issue("auto")["url"] != addr {
		t.Fatal("incorrect listener address")
	}
	req, _ := http.NewRequest("GET", addr, nil)
	client := http.Client{Timeout: 2 * time.Second}
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 401 {
		t.Fatal("missing authentication")
	}
}

func TestIndependentGrants(t *testing.T) {
	m := new(remoteAccess)
	defer m.control(M{"action": "stop"})
	peer := "100.104.48.94"
	lookup := func() (network, error) { return network{"127.0.0.1", []device{{"Muse", peer}}}, nil }
	grantKey := func(name string, write bool, proxy string) string {
		return str(m.manage(M{"action": "grant", "scope": "key", "name": name, "write": write, "port": "auto", "proxy": proxy}, lookup)["token"])
	}
	proxy := "https://relay.example"
	reader := grantKey("Muse", false, proxy)
	writer := grantKey("Desktop", true, "")
	deviceKey := str(m.manage(M{"action": "grant", "ip": peer, "write": true}, lookup)["token"])
	target := str(m.control(M{"action": "status"})["url"])
	call := func(key, path, host, origin, src string, want int) string {
		t.Helper()
		body := "{}"
		if path == "/mcp" {
			body = `{"id":1,"method":"tools/list"}`
		}
		r := httptest.NewRequest("POST", target+path, strings.NewReader(body))
		r.RemoteAddr = src + ":9876"
		r.Header.Set("Authorization", "Bearer "+key)
		r.Header.Set("X-Forwarded-For", peer)
		r.Header.Set("Content-Type", "application/json")
		if host != "" {
			r.Host = host
		}
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		w := httptest.NewRecorder()
		m.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("got %d want %d", w.Code, want)
		}
		return w.Body.String()
	}
	relay := "100.88.4.1"
	call(deviceKey, "/mcp", "", "", relay, 401)
	call(deviceKey, "/mcp", "", "", peer, 200)
	call(reader, "/api/save_project", "", "", peer, 403)
	call(reader, "/api/list_fields", "relay.example", proxy, relay, 200)
	tools := call(reader, "/mcp", "relay.example", proxy, relay, 200)
	if strings.Contains(tools, "save_project") {
		t.Fatal("reader offered writes")
	}
	call(reader, "/mcp", "untrusted.example", proxy, relay, 403)
	call(reader, "/mcp", "", "https://other.example", relay, 403)
	call(writer, "/mcp", "relay.example", proxy, relay, 403)
	if !strings.Contains(call(writer, "/mcp", "", "", relay, 200), "save_project") {
		t.Fatal("missing writer tools")
	}
	call(writer, "/api/remote", "", "", relay, 403)
	rotated := str(m.control(M{"action": "rotate", "ip": "key:Muse"})["token"])
	call(reader, "/mcp", "", "", relay, 401)
	call(rotated, "/mcp", "relay.example", proxy, relay, 200)
	m.control(M{"action": "revoke", "ip": "key:Muse"})
	call(rotated, "/mcp", "", "", relay, 401)
	call(writer, "/mcp", "", "", relay, 200)
	status, _ := json.Marshal(m.control(M{"action": "status"}))
	for _, s := range []string{reader, writer, rotated, deviceKey} {
		if strings.Contains(string(status), s) {
			t.Fatal("secret leaked in status")
		}
	}
}

func TestBearerRelayScope(t *testing.T) {
	m := new(remoteAccess)
	defer m.control(M{"action": "stop"})
	lookup := func() (network, error) { return network{"127.0.0.1", nil}, nil }
	state := m.manage(M{"action": "grant", "scope": "key", "name": "Muse", "port": "auto", "relay": true}, lookup)
	key := str(state["token"])
	for _, c := range []struct {
		path, origin, auth string
		want               int
	}{
		{"/api/list_projects", "", "bearer  " + key, 200},
		{"/mcp", "", "Bearer " + key, 200},
		{"/api/save_project", "", "Bearer " + key, 403},
		{"/api/remote", "", "Bearer " + key, 403},
		{"/api/list_projects", "https://third.example", "Bearer " + key, 403},
		{"/api/list_projects", "", "Bearer wrong", 403},
		{"/api/list_projects", "", "basic", 403},
		{"/api/list_projects", "", "", 403},
	} {
		r := httptest.NewRequest("POST", "https://cloud.example"+c.path, strings.NewReader(`{"method":"tools/list"}`))
		r.Header.Set("Content-Type", "application/json")
		if c.auth == "basic" {
			r.SetBasicAuth("grid", key)
		} else {
			r.Header.Set("Authorization", c.auth)
		}
		if c.origin != "" {
			r.Header.Set("Origin", c.origin)
		}
		w := httptest.NewRecorder()
		m.ServeHTTP(w, r)
		if w.Code != c.want {
			t.Errorf("%s got %d want %d", c.path, w.Code, c.want)
		}
	}
}
