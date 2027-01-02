package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

type localAI struct {
	Port    int
	Enabled bool
	server  *http.Server
	issue   string
}

func (a *localAI) stop() {
	if a.server != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		a.server.Shutdown(ctx)
		a.server = nil
	}
}
func (a *localAI) start() {
	a.stop()
	a.issue = ""
	if !a.Enabled {
		return
	}
	if a.Port < 1024 || a.Port > 65535 || a.Port == 8766 {
		a.issue = "端口无效"
		return
	}
	port := strconv.Itoa(a.Port)
	l, e := net.Listen("tcp4", "127.0.0.1:"+port)
	if e != nil {
		a.issue = "端口不可用，请勿连接此地址。可更改端口或关闭旧版后重试。 " + e.Error()
		return
	}
	a.serve(l)
}
func (a *localAI) serve(l net.Listener) {
	port := strconv.Itoa(a.Port)
	a.server = &http.Server{ReadHeaderTimeout: 5 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if (r.Host != "127.0.0.1:"+port && r.Host != "localhost:"+port) || r.Header.Get("Origin") != "" || r.URL.Path == "/" {
			http.Error(w, "AI API only", 403)
			return
		}
		dispatch(w, r, false, false)
	})}
	go a.server.Serve(l)
}

type nativeRequest struct {
	ID           int
	Action, Body string
}

func (a *localAI) reply(req nativeRequest) (res M) {
	res = M{"id": req.ID}
	defer func() {
		if e := recover(); e != nil {
			res["error"] = fmt.Sprint(e)
		}
	}()
	var q M
	d := json.NewDecoder(strings.NewReader(req.Body))
	d.UseNumber()
	check(d.Decode(&q) == nil && q != nil, "请求格式错误")
	switch req.Action {
	case "folders", "write_export":
		res["result"] = localFiles(req.Action, q)
	case "field_modes":
		res["result"] = setMode(q)
	case "inspect_draft":
		res["result"] = inspectProject(obj(q["data"]))
	case "inbox_history":
		res["result"] = ideaHistory(q)
	case "history":
		res["result"] = history(q)
	case "set_block_lock":
		res["result"] = setBlockLock(q)
	case "copy_remote_key":
		res["result"] = remote.copyKey(str(q["id"]))
	case "remote":
		res["result"] = remote.control(q)
	case "activity":
		res["result"] = recentCalls()
	case "probe_ai":
		res["result"] = a.probe(q)
	case "ai":
		if a.Enabled && a.server == nil && q["action"] == nil {
			a.start()
		}
		if q["action"] == "apply" {
			port, e := strconv.Atoi(fmt.Sprint(q["port"]))
			enabled := q["enabled"] == true
			auto := enabled && q["port"] == "auto"
			if !enabled {
				port, e = a.Port, nil
				if port < 1024 || port > 65535 || port == 8766 {
					port = 8765
				}
			}
			if auto {
				port, e = 0, nil
			}
			check(e == nil && (auto || port >= 1024 && port <= 65535 && port != 8766), "端口须为 1024–65535，8766 留给远程服务")
			var next net.Listener
			if enabled && (a.server == nil || port != a.Port) {
				next, e = net.Listen("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
				if e != nil {
					panic("无法切换端口，已保留原设置。" + e.Error())
				}
				port = next.Addr().(*net.TCPAddr).Port
			}
			b, _ := json.Marshal(localAI{Port: port, Enabled: enabled})
			if os.WriteFile("wex-ai.json", b, 0600) != nil {
				if next != nil {
					next.Close()
				}
				panic("无法保存设置")
			}
			if next != nil || !enabled {
				a.stop()
			}
			a.Port, a.Enabled, a.issue = port, enabled, ""
			if next != nil {
				a.serve(next)
			}
		}
		res["result"] = M{"port": a.Port, "active": a.server != nil, "issue": a.issue}
	default:
		res["result"] = runAs(req.Action, q, "桌面工作台")
	}
	return
}
func desktopSession(in io.Reader, out io.Writer) {
	a := localAI{Port: 8765, Enabled: true}
	if b, e := os.ReadFile("wex-ai.json"); e == nil {
		if json.Unmarshal(b, &a) != nil {
			a = localAI{Port: 8765}
		}
	}
	a.start()
	defer remote.startRecovery("wex-remote.json")()
	defer func() {

		a.stop()
		lock.Lock()
		lock.Unlock()
	}()
	reader := bufio.NewReader(in)
	if prefix, _ := reader.Peek(3); string(prefix) == "\xef\xbb\xbf" {
		reader.Discard(3)
	}
	in = reader
	d, enc := json.NewDecoder(in), json.NewEncoder(out)
	var outLock sync.Mutex
	send := func(v M) error { outLock.Lock(); defer outLock.Unlock(); return enc.Encode(v) }
	done := make(chan struct{})
	defer close(done)
	watching := false
	for {
		var req nativeRequest
		if d.Decode(&req) != nil {
			return
		}
		if req.Action == "watch" && !watching {
			watching = true
			go func() {
				for {
					select {
					case <-done:
						return
					case <-savedSignal:
						if send(M{"event": "saved"}) != nil {
							return
						}
					}
				}
			}()
			continue
		}
		if send(a.reply(req)) != nil {
			return
		}
	}
}
