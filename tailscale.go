package main

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

type device struct {
	Name string `json:"name"`
	IP   string `json:"ip"`
}
type network struct {
	Self    string   `json:"self"`
	Devices []device `json:"devices"`
}
type grant struct {
	Project string `json:"project,omitempty"`
	Write   bool   `json:"write"`
	token   string
	digest  string
	sealed  []byte
	Last    string `json:"last,omitempty"`
	Proxy   string `json:"proxy,omitempty"`
	Relay   bool   `json:"relay,omitempty"`
}
type remoteAccess struct {
	mu                sync.RWMutex
	server            *http.Server
	grants            map[string]grant
	events            []string
	path, port, issue string
	gen               uint64
}

var remote remoteAccess
var tailRange = netip.MustParsePrefix("100.64.0.0/10")

func tailIP(ips []string) string {
	for _, s := range ips {
		if ip, err := netip.ParseAddr(s); err == nil && tailRange.Contains(ip) {
			return ip.String()
		}
	}
	return ""
}
func decodeNetwork(b []byte) (network, error) {
	var status struct {
		BackendState string
		TailscaleIPs []string
		Peer         map[string]struct {
			HostName     string
			TailscaleIPs []string
		}
	}
	if json.Unmarshal(b, &status) != nil || status.BackendState != "Running" || tailIP(status.TailscaleIPs) == "" {
		return network{}, errors.New("请先登录 Tailscale 并确认本机已分配 Tailscale IPv4 地址")
	}
	n := network{Self: tailIP(status.TailscaleIPs), Devices: []device{}}
	for _, peer := range status.Peer {
		if ip := tailIP(peer.TailscaleIPs); ip != "" && ip != n.Self {
			n.Devices = append(n.Devices, device{peer.HostName, ip})
		}
	}
	sort.Slice(n.Devices, func(i, j int) bool { return n.Devices[i].IP < n.Devices[j].IP })
	return n, nil
}
func discover() (network, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cli := "tailscale"
	if runtime.GOOS == "windows" {
		exe := filepath.Join(os.Getenv("ProgramFiles"), "Tailscale", "tailscale.exe")
		if _, err := os.Stat(exe); err == nil {
			cli = exe
		}
	}
	cmd := exec.CommandContext(ctx, cli, "status", "--json")
	hideCLI(cmd)
	b, err := cmd.Output()
	if err != nil {
		return network{}, errors.New("无法读取 Tailscale 状态，请确认已安装、启动并登录 Tailscale")
	}
	return decodeNetwork(b)
}
func (m *remoteAccess) control(a M) M {
	return m.manage(a, discover)
}
func (m *remoteAccess) manage(a M, lookup func() (network, error)) M {
	m.mu.Lock()
	defer m.mu.Unlock()
	action := str(a["action"])
	old, server, port, issue := maps.Clone(m.grants), m.server, m.port, m.issue
	defer func() {
		if r := recover(); r != nil {
			if server != m.server {
				m.detach()
			}
			m.grants = old
			m.port = port
			m.issue = issue
			panic(r)
		}
	}()
	var n network
	var err error
	if action == "scan" || action == "grant" {
		n, err = lookup()
		if err != nil {
			panic(err.Error())
		}
	}
	ip := str(a["ip"])
	result := M{}
	switch action {
	case "scan":
		result["network"] = n
	case "grant":
		scope := str(a["project"])
		if _, ok := a["project"]; ok {
			check(isText(a["project"]), "授权工程无效")
		}
		if scope != "" {
			check(key.MatchString(scope), "授权工程无效")
			info, err := os.Stat(projectFile(scope))
			check(err == nil && info.Mode().IsRegular(), "授权工程不存在")
		}
		proxy := str(a["proxy"])
		if proxy != "" {
			u, e := url.Parse(proxy)
			check(e == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && proxy == "https://"+u.Host && !strings.ContainsAny(u.Host, "*% "), "代理请填写完整 HTTPS 来源，例如 https://proxy.example.com，不含路径")
		}
		allowed := false
		if a["scope"] == "key" {
			name := str(a["name"])
			check(name != "" && len([]rune(name)) <= 40 && !strings.ContainsAny(name, "\r\n\t"), "请填写 1–40 字的授权名称")
			check(ip == "", "独立密钥不能同时指定设备")
			ip = "key:" + name
			_, exists := m.grants[ip]
			check(!exists, "名称已存在，请直接使用已有授权的换密钥按钮")
			allowed = true
		}
		for _, d := range n.Devices {
			if ip == d.IP {
				allowed = true
			}
		}
		check(allowed, "设备不在当前 Tailscale 列表中")
		port := "8766"
		if m.server == nil && len(m.grants) > 0 {
			check(false, "已有授权等待恢复，请等待重连或撤销后重试")
		}
		if m.server != nil {
			_, port, _ = net.SplitHostPort(m.server.Addr)
		} else if v, ok := a["port"]; ok {
			if v == "auto" {
				port = "0"
			} else {
				num, e := strconv.Atoi(fmt.Sprint(v))
				check(e == nil && num >= 1024 && num <= 65535, "远程端口须为 1024–65535，或勾选自动选择空闲端口")
				port = strconv.Itoa(num)
			}
		}
		addr := net.JoinHostPort(n.Self, port)
		var raw [24]byte
		_, err = rand.Read(raw[:])
		check(err == nil, "密钥生成失败")
		if m.server == nil {
			ln, e := net.Listen("tcp4", addr)
			if e != nil {
				hint := "请检查本机 Tailscale 网络接口"
				switch {
				case errors.Is(e, syscall.EADDRINUSE), errors.Is(e, syscall.Errno(10048)):
					hint = "端口已占用，请勾选自动选择空闲端口后重新授权"
				case errors.Is(e, syscall.EADDRNOTAVAIL), errors.Is(e, syscall.Errno(10049)):
					hint = "本机网卡尚未绑定该地址，请重连本机 Tailscale 并刷新设备"
				case errors.Is(e, syscall.EACCES), errors.Is(e, syscall.Errno(10013)):
					hint = "系统拒绝监听，请尝试自动选择空闲端口并检查系统端口限制"
				}
				panic(fmt.Sprintf("%s（%v）", hint, e))
			}
			addr = ln.Addr().String()
			m.attach(ln)
			if m.grants == nil {
				m.grants = map[string]grant{}
			}
		}
		check(m.server.Addr == addr, "本机地址已变化，等待自动恢复后再添加授权")
		g := grant{Project: scope, Write: a["write"] == true, token: base64.RawURLEncoding.EncodeToString(raw[:]), Proxy: proxy, Relay: a["scope"] == "key" && a["relay"] != false && proxy == ""}
		g.digest = digest(g.token)
		g.sealed = protectKey([]byte(g.token), false)
		result["token"] = g.token
		g.token = ""
		g.Last = ""
		m.grants[ip] = g
	case "rotate":
		g, ok := m.grants[ip]
		check(ok, "授权不存在")
		var raw [24]byte
		_, err = rand.Read(raw[:])
		check(err == nil, "密钥生成失败")
		g.token = base64.RawURLEncoding.EncodeToString(raw[:])
		g.digest = digest(g.token)
		g.sealed = protectKey([]byte(g.token), false)
		result["token"] = g.token
		g.token = ""
		g.Last = ""
		m.grants[ip] = g
	case "revoke":
		delete(m.grants, ip)
	case "stop":
		m.grants = nil
	case "status":
	default:
		panic("未知管理操作")
	}
	if action != "status" && action != "scan" {
		m.persist()
		m.gen++
		if len(m.grants) == 0 {
			m.issue = ""
		}
	}
	result["issue"] = m.issue
	if len(m.grants) == 0 && m.server != nil {
		srv := m.server
		m.server = nil
		srv.Close()
	}
	if m.server != nil {
		result["url"] = "http://" + m.server.Addr
	}
	grants := map[string]grant{}
	for k, v := range m.grants {
		grants[k] = v
	}
	result["grants"] = grants
	result["events"] = append([]string{}, m.events...)
	return result
}

// Record only the transport peer and a controlled reason, never request headers.
func (m *remoteAccess) note(ip, reason string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.events = append([]string{time.Now().Format("15:04:05") + "  " + ip + "  " + reason}, m.events...)
	if len(m.events) > 12 {
		m.events = m.events[:12]
	}
}
func (m *remoteAccess) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	deny := func(reason string) { m.note(ip, reason); http.Error(w, "Forbidden", 403) }
	if err != nil {
		deny("来源地址无效")
		return
	}
	if len(r.Header.Values("Authorization")) > 1 {
		deny("重复的认证头")
		return
	}
	token := ""
	bearer := false
	if user, password, basic := r.BasicAuth(); basic && user == "grid" {
		token = password
	} else if auth := strings.Fields(r.Header.Get("Authorization")); len(auth) == 2 && strings.EqualFold(auth[0], "Bearer") {
		token = auth[1]
		bearer = true
	}
	m.mu.RLock()
	live := m.server != nil
	hostOK := live && r.Host == m.server.Addr
	var selected grant
	eligible, matched := false, false
	identity := ""
	for id, g := range m.grants {
		if !strings.HasPrefix(id, "key:") && id != ip {
			continue
		}
		eligible = true
		if g.accepts(token) {
			matched = true
			selected = g
			identity = id
		}
	}
	m.mu.RUnlock()
	if !live || !eligible {
		deny("无适用授权或设备地址不符")
		return
	}
	apiClient := bearer && r.Method == "POST" && (r.URL.Path == "/mcp" || strings.HasPrefix(r.URL.Path, "/api/"))
	proxy := matched && apiClient && selected.Proxy != ""
	origins := r.Header.Values("Origin")
	origin := r.Header.Get("Origin")
	// A relay can rewrite the authority, but never grant credentials or browser access.
	relay := matched && apiClient && selected.Relay && strings.HasPrefix(identity, "key:") &&
		len(origins) == 0 && len(r.Header.Values("Sec-Fetch-Mode")) == 0 &&
		strings.TrimSpace(strings.Split(r.Header.Get("Content-Type"), ";")[0]) == "application/json"
	if !hostOK && !relay && !(proxy && selected.Proxy == "https://"+r.Host) {
		reason := "Host 不匹配，请保留服务地址或检查代理配置"
		if apiClient && !matched {
			reason = "Host 不匹配且密钥未通过，请核对代理是否完整转发认证头"
		}
		if token == "" {
			reason = "Host 不匹配且未收到有效认证头"
		}
		deny(reason)
		return
	}
	if len(origins) > 1 || len(origins) == 1 && !(hostOK && origin == "http://"+r.Host) && !(proxy && origin == selected.Proxy) {
		deny("Origin 校验失败")
		return
	}
	if !matched {
		reason := "密钥无效或已撤销"
		if token == "" {
			reason = "未收到有效认证头"
		}
		m.note(ip, reason)
		w.Header().Set("WWW-Authenticate", `Basic realm="WEX-Grid"`)
		http.Error(w, "Unauthorized", 401)
		return
	}
	mode := "只读"
	if selected.Write {
		mode = "读写"
	}
	if relay && !hostOK {
		mode += " · AI 中转"
	}
	m.mu.Lock()
	if g, ok := m.grants[identity]; ok && g.accepts(token) && r.Header.Get("X-Grid-Probe") != "1" {
		g.Last = time.Now().Format(time.RFC3339)
		m.grants[identity] = g
	}
	m.mu.Unlock()
	m.note(ip, "认证通过 · "+identity+" · "+mode)
	dispatchScoped(w, r, true, !selected.Write, "远程 · "+identity, selected.Project)
}
func readable(op string) bool {
	switch op {
	case "list_inbox", "health_check", "project_index", "get_design", "list_fields", "get_field_definition", "list_projects", "get_project", "project_revision", "get_by_code", "get_block", "export_task", "list_constraints":
		return true
	}
	return false
}
