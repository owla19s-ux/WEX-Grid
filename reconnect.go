package main

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

type storedGrant struct {
	Grant  grant
	Digest string
	Sealed []byte `json:",omitempty"`
}
type remoteConfig struct {
	Port string
	Keys map[string]storedGrant
}

func digest(s string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(s))) }
func (g grant) accepts(token string) bool {
	if token == "" {
		return false
	}
	if g.digest != "" {
		return subtle.ConstantTimeCompare([]byte(digest(token)), []byte(g.digest)) == 1
	}
	return subtle.ConstantTimeCompare([]byte(token), []byte(g.token)) == 1
}

// Caller holds mu. Persist the verifier and optional DPAPI ciphertext only.
func (m *remoteAccess) persist() {
	if m.path == "" {
		return
	}
	cfg := remoteConfig{m.port, map[string]storedGrant{}}
	for id, g := range m.grants {
		g.Last = ""
		cfg.Keys[id] = storedGrant{g, g.digest, g.sealed}
	}
	b, _ := json.Marshal(cfg)
	putFile(m.path, b)
}
func (m *remoteAccess) load(path string) {
	m.path = path
	b, e := os.ReadFile(path)
	if os.IsNotExist(e) {
		return
	}
	var cfg remoteConfig
	if e != nil || json.Unmarshal(b, &cfg) != nil || cfg.Keys == nil {
		m.issue = "授权文件无法读取，请检查 " + path
		return
	}
	if len(cfg.Keys) == 0 {
		return
	}
	port, e := strconv.Atoi(cfg.Port)
	if e != nil || port < 1024 || port > 65535 {
		m.issue = "授权文件端口无效"
		return
	}
	grants := map[string]grant{}
	for k, v := range cfg.Keys {
		if len(v.Digest) != 64 {
			m.issue = "授权记录无效"
			return
		}
		g := v.Grant
		g.digest = v.Digest
		g.sealed = v.Sealed
		grants[k] = g
	}
	m.port = cfg.Port
	m.grants = grants
	m.issue = "正在恢复远程访问"
}
func (m *remoteAccess) detach() {
	srv := m.server
	m.server = nil
	if srv != nil {
		srv.Close()
	}
}
func (m *remoteAccess) attach(ln net.Listener) {
	addr := ln.Addr().String()
	_, m.port, _ = net.SplitHostPort(addr)
	srv := &http.Server{Addr: addr, Handler: m, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 45 * time.Second, IdleTimeout: 60 * time.Second}
	m.server = srv
	m.issue = ""
	go func() {
		srv.Serve(ln)
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.server == srv {
			m.server = nil
			m.issue = "监听中断，等待恢复"
		}
	}()
}
func (m *remoteAccess) reconcile(lookup func() (network, error)) {
	m.mu.RLock()
	active := len(m.grants) > 0
	gen := m.gen
	m.mu.RUnlock()
	if !active {
		return
	}
	n, e := lookup()
	m.mu.Lock()
	defer m.mu.Unlock()
	if gen != m.gen || len(m.grants) == 0 {
		return
	}
	if e != nil || n.Self == "" {
		m.detach()
		m.issue = "等待 Tailscale 恢复，将自动重试"
		return
	}
	addr := net.JoinHostPort(n.Self, m.port)
	if m.server != nil && m.server.Addr == addr {
		return
	}
	m.detach()
	ln, e := net.Listen("tcp4", addr)
	if e != nil {
		m.issue = "等待恢复 " + addr + " · " + e.Error()
		return
	}
	m.attach(ln)
}
func (m *remoteAccess) startRecovery(path string) func() {
	m.load(path)
	done := make(chan struct{})
	go func() {
		tick := time.NewTicker(20 * time.Second)
		defer tick.Stop()
		for {
			m.reconcile(discover)
			select {
			case <-done:
				return
			case <-tick.C:
			}
		}
	}()
	return func() {
		close(done)
		m.mu.Lock()
		defer m.mu.Unlock()
		m.gen++
		m.grants = nil
		m.detach()
	}
}

// Desktop-only. Never send credentials to user-provided URLs, proxies or redirects.
func (a *localAI) probe(q M) M {
	addr := "127.0.0.1:" + strconv.Itoa(a.Port)
	token := str(q["token"])
	if q["remote"] == true {
		remote.mu.RLock()
		srv := remote.server
		remote.mu.RUnlock()
		check(srv != nil && token != "", "请先生成远程密钥")
		addr = srv.Addr
	} else {
		check(a.server != nil && token == "", "本机服务未启动")
	}
	req, _ := http.NewRequest("POST", "http://"+addr+"/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Grid-Probe", "1")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	c := http.Client{Timeout: 4 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, e := c.Do(req)
	check(e == nil, "连接失败，请检查服务地址与监听状态")
	defer res.Body.Close()
	var reply struct{ Result struct{ Tools []M } }
	check(res.StatusCode == 200 && json.NewDecoder(res.Body).Decode(&reply) == nil && len(reply.Result.Tools) > 0, "MCP 检查失败 "+res.Status)
	return M{"tools": len(reply.Result.Tools)}
}

// Only called through the local desktop bridge, never HTTP or MCP.
func (m *remoteAccess) copyKey(id string) string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	g, ok := m.grants[id]
	check(ok, "授权已撤销，请刷新列表")
	check(len(g.sealed) > 0, "没有可复制的密钥副本。原授权仍有效，如需重新生成，请点「换密钥」并更新客户端。")
	token := string(protectKey(g.sealed, true))
	check(g.accepts(token), "无法解密，请使用生成密钥时的 Windows 账户。")
	return token
}
