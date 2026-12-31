package main

import (
	"encoding/json"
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
	m := &remoteAccess{server: &http.Server{Addr: host}, grants: map[string]grant{peer: {false, "secret"}, "100.64.1.3": {true, "other"}}}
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
