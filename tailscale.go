package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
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
	Write bool `json:"write"`
	token string
}
type remoteAccess struct {
	mu     sync.RWMutex
	server *http.Server
	grants map[string]grant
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
		allowed := false
		for _, d := range n.Devices {
			if ip == d.IP {
				allowed = true
			}
		}
		check(allowed, "设备不在当前 Tailscale 列表中")
		addr := net.JoinHostPort(n.Self, "8766")
		var raw [24]byte
		_, err = rand.Read(raw[:])
		check(err == nil, "密钥生成失败")
		if m.server == nil {
			ln, e := net.Listen("tcp4", addr)
			check(e == nil, "无法监听 Tailscale 地址，请检查连接和 8766 端口")
			srv := &http.Server{Addr: addr, Handler: m, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 45 * time.Second, IdleTimeout: 60 * time.Second}
			m.server = srv
			m.grants = map[string]grant{}
			go func() {
				srv.Serve(ln)
				m.mu.Lock()
				defer m.mu.Unlock()
				if m.server == srv {
					m.server = nil
					m.grants = nil
				}
			}()
		}
		check(m.server.Addr == addr, "本机地址已变化，请先关闭远程访问再授权")
		g := grant{a["write"] == true, base64.RawURLEncoding.EncodeToString(raw[:])}
		m.grants[ip] = g
		result["token"] = g.token
	case "revoke":
		delete(m.grants, ip)
	case "stop":
		m.grants = nil
	case "status":
	default:
		panic("未知管理操作")
	}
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
	return result
}
func (m *remoteAccess) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	m.mu.RLock()
	g, ok := m.grants[ip]
	hostOK := m.server != nil && r.Host == m.server.Addr
	m.mu.RUnlock()
	origin := r.Header.Get("Origin")
	if err != nil || !ok || !hostOK || (origin != "" && origin != "http://"+r.Host) {
		http.Error(w, "Forbidden", 403)
		return
	}
	token := ""
	if user, password, basic := r.BasicAuth(); basic && user == "grid" {
		token = password
	} else if auth := r.Header.Get("Authorization"); strings.HasPrefix(auth, "Bearer ") {
		token = strings.TrimPrefix(auth, "Bearer ")
	}
	if token == "" || subtle.ConstantTimeCompare([]byte(token), []byte(g.token)) != 1 {
		w.Header().Set("WWW-Authenticate", `Basic realm="WEX-Grid"`)
		http.Error(w, "Unauthorized", 401)
		return
	}
	dispatch(w, r, true, !g.Write)
}
func readable(op string) bool {
	switch op {
	case "get_design", "list_fields", "get_field_definition", "list_projects", "get_project", "project_revision", "get_by_code", "get_block", "export_task", "list_constraints":
		return true
	}
	return false
}
