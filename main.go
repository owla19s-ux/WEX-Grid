package main

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

//go:embed index.html
var page []byte

//go:embed examples/project.json
var sample []byte

type M = map[string]any

var lock sync.Mutex
var block = regexp.MustCompile("^[A-Z]+$")
var cell = regexp.MustCompile("^[A-Z]+[0-9]{3,}$")
var key = regexp.MustCompile("^[a-z0-9_-]{1,48}$")

func str(v any) string { s, _ := v.(string); return strings.TrimSpace(s) }
func check(ok bool, msg string) {
	if !ok {
		panic(msg)
	}
}
func arr(v any) []any   { a, ok := v.([]any); check(ok, "需要 JSON 数组"); return a }
func obj(v any) M       { a, ok := v.(M); check(ok && a != nil, "需要 JSON 对象"); return a }
func isText(v any) bool { _, ok := v.(string); return ok }
func valid(p M) {
	check(p["projection"] != true, "场景输出不能覆盖工程，请使用 update_by_code")
	check(str(p["name"]) != "", "请填写工程名")
	ids := map[string]bool{}
	for _, k := range []string{"blocks", "cells"} {
		for _, v := range arr(p[k]) {
			a := obj(v)
			id := str(a["id"])
			_, reserved := a["blockLocks"]
			check(!reserved, "blockLocks 仅用于工程级锁状态")
			check(a["id"] == id && !ids[id] && str(a["name"]) != "", "编码重复或名称为空 "+id)
			if k == "blocks" {
				check(block.MatchString(id), "板块编码错误 "+id)
			} else {
				check(cell.MatchString(id) && (a["file"] == nil || isText(a["file"])), "检查编码或文件路径 "+id)
			}
			ids[id] = true
		}
	}
	for id := range ids {
		parent := strings.TrimRight(id, "0123456789")
		if parent == id {
			parent = id[:len(id)-1]
		}
		check(parent == "" || ids[parent], "缺少板块 "+parent)
	}
	for _, v := range arr(p["cells"]) {
		a := obj(v)
		seen := map[string]bool{}
		for _, d := range deps(a) {
			s := str(d)
			check(d == s && cell.MatchString(s) && ids[s] && s != a["id"] && !seen[s], "无效或重复依赖 "+s)
			seen[s] = true
		}
		if links, ok := a["links"]; ok {
			for code, row := range obj(links) {
				check(seen[code], "契约缺少对应依赖 "+code)
				obj(row)
			}
		}
	}
	for _, item := range arr(p["blocks"]) {
		b := obj(item)
		if v, ok := b["relations"]; ok {
			for target, label := range obj(v) {
				check(block.MatchString(target) && ids[target] && target != b["id"] && str(label) != "", "无效板块关系 "+target)
			}
		}
	}
	validateRules(p, ids)
	if l, ok := p["layout"]; ok {
		for id, v := range obj(l) {
			pos := obj(v)
			x := coordinate(pos["x"])
			y := coordinate(pos["y"])
			check(ids[id] && x && y, "布局错误 "+id)
		}
	}
}
func read(id string) M {
	check(key.MatchString(id), "工程标识无效")
	b, e := os.ReadFile(projectFile(id))
	check(e == nil, "无法打开工程")
	var p M
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	check(json.Valid(b) && dec.Decode(&p) == nil, "JSON 语法错误")
	for _, v := range arr(p["cells"]) {
		trimLinks(obj(v))
	}
	valid(p)
	p["revision"] = fmt.Sprintf("%x", sha256.Sum256(b))
	return p
}
func run(op string, a M) any { return runAs(op, a, "本机 API") }
func runAs(op string, a M, actor string) any {
	lock.Lock()
	defer lock.Unlock()
	id := str(a["project"])
	if strings.HasSuffix(op, "_inbox") {
		return inbox(op, a, actor)
	}
	if op == "add_by_code" || op == "move_by_code" || op == "delete_by_code" {
		return editStructure(op, id, a, actor)
	}
	if op == "health_check" {
		return projectHealth(id)
	}
	if op == "list_fields" || op == "get_field_definition" {
		return directory(op, a)
	}
	if op == "project_revision" {
		check(key.MatchString(id), "工程标识无效")
		b, e := os.ReadFile(projectFile(id))
		check(e == nil, "无法读取工程")
		return M{"revision": fmt.Sprintf("%x", sha256.Sum256(b))}
	}
	if op == "project_index" {
		return projectIndex()
	}
	if op == "list_projects" {
		list := []M{}
		files, err := os.ReadDir(paths.Projects)
		check(err == nil, "无法读取工程目录")
		for _, entry := range files {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
				continue
			}
			f := filepath.Join(paths.Projects, entry.Name())
			k := strings.TrimSuffix(filepath.Base(f), ".json")
			b, _ := os.ReadFile(f)
			var p M
			json.Unmarshal(b, &p)
			list = append(list, M{"project": k, "name": str(p["name"])})
		}
		return list
	}
	if op == "get_project" {
		view := selection(a)
		p := read(id)
		if code := str(a["code"]); code != "" {
			for _, k := range []string{"blocks", "cells"} {
				for _, v := range arr(p[k]) {
					if obj(v)["id"] == code {
						return withLocks(view.pick(obj(v), ownerOf(code)), p, code)
					}
				}
			}
			panic("编码不存在")
		}
		if a["layout"] != true {
			delete(p, "layout")
		}
		return withLocks(view.tree(p), p, "")
	}
	if op != "save_project" {
		return byCode(op, a, actor)
	}
	p := obj(a["data"])
	valid(p)
	if id == "" {
		delete(p, "blockLocks")
		id = fmt.Sprintf("p%d", time.Now().UnixNano())
	} else {
		old := read(id)
		check(old["revision"] == p["revision"], "工程已变化，请重新读取后再保存")
		if _, ok := p["layout"]; !ok && old["layout"] != nil {
			l := M{}
			for _, k := range []string{"blocks", "cells"} {
				for _, v := range arr(p[k]) {
					code := str(obj(v)["id"])
					if pos := obj(old["layout"])[code]; pos != nil {
						l[code] = pos
					}
				}
			}
			p["layout"] = l
		}
		enforceLocks(old, p)
	}
	return save(id, p, actor)
}
func save(id string, p M, actor string) M {
	delete(p, "revision")
	b, e := json.MarshalIndent(p, "", "  ")
	check(e == nil, "编码失败")
	f, e := os.CreateTemp(paths.Projects, "save-")
	check(e == nil, "无法写入目录")
	defer os.Remove(f.Name())
	_, e = f.Write(b)
	closed := f.Close()
	check(e == nil && closed == nil, "写入失败")
	staged := prepareHistory(id, b, actor)
	if os.Rename(f.Name(), projectFile(id)) != nil {
		if staged != "" {
			os.Remove(staged)
			os.Remove(staged + ".meta")
		}
		panic("保存失败")
	}
	pruneHistory(id)
	delete(projectCache, projectFile(id))
	select {
	case savedSignal <- struct{}{}:
	default:
	}
	return M{"warnings": warnings(p), "project": id, "revision": fmt.Sprintf("%x", sha256.Sum256(b))}
}
func mcp(q M, actor string) any { return scopedMCP(q, actor, "") }
func scopedMCP(q M, actor, scope string) any {
	switch q["method"] {
	case "initialize":
		return M{"protocolVersion": "2025-03-26", "capabilities": M{"tools": M{}}, "serverInfo": M{"name": "WEX-Grid", "version": version}}
	case "ping":
		return M{}
	case "tools/list":
		tools := schemas()
		for _, s := range [][]string{{"list_projects", "列出工程"}, {"get_project", "传 project 读取工程，可用 code 查询单个编码。默认省略 layout。"}, {"save_project", "整份保存。新建省略 project。修改须传 project 和完整 data，保留原 revision 与其他字段。省略 layout 自动保留布局。data 示例 " + string(sample)}} {
			props := M{}
			schema := M{"type": "object", "properties": props}
			if s[0] != "list_projects" {
				props["project"] = M{"type": "string"}
			}
			if s[0] == "get_project" {
				scenarioProps(props)
				props["code"] = M{"type": "string"}
				schema["required"] = []string{"project"}
			}
			if s[0] == "save_project" {
				props["data"] = M{"type": "object"}
				schema["required"] = []string{"data"}
			}
			tools = append(tools, M{"name": s[0], "description": s[1], "inputSchema": schema})
		}
		return M{"tools": tools}
	case "tools/call":
		p := obj(q["params"])
		a, _ := p["arguments"].(M)
		b, _ := json.Marshal(scopedRun(str(p["name"]), a, actor, scope))
		return M{"content": []M{{"type": "text", "text": string(b)}}}
	}
	panic("未知方法")
}
func serve(w http.ResponseWriter, r *http.Request) {
	origin := r.Header.Get("Origin")
	if (r.Host != "127.0.0.1:8765" && r.Host != "localhost:8765") || (origin != "" && origin != "http://"+r.Host) {
		http.Error(w, "Forbidden", 403)
		return
	}
	dispatch(w, r, false, false)
}
func dispatch(w http.ResponseWriter, r *http.Request, external, readOnly bool) {
	dispatchAs(w, r, external, readOnly, "本机 API")
}
func dispatchAs(w http.ResponseWriter, r *http.Request, external, readOnly bool, actor string) {
	dispatchScoped(w, r, external, readOnly, actor, "")
}
func dispatchScoped(w http.ResponseWriter, r *http.Request, external, readOnly bool, actor, scope string) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Frame-Options", "DENY")
	if r.URL.Path == "/" {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if readOnly {
			w.Write(bytes.Replace(page, []byte("<html "), []byte(`<html data-readonly="true" `), 1))
		} else {
			w.Write(page)
		}
		return
	}
	if r.Method != "POST" {
		w.WriteHeader(405)
		return
	}
	if strings.TrimSpace(strings.Split(r.Header.Get("Content-Type"), ";")[0]) != "application/json" {
		w.WriteHeader(415)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	enc := json.NewEncoder(w)
	var q M
	rpc := r.URL.Path == "/mcp"
	defer func() {
		if e := recover(); e != nil {
			if rpc {
				enc.Encode(M{"jsonrpc": "2.0", "id": q["id"], "error": M{"code": -32602, "message": fmt.Sprint(e)}})
			} else {
				w.WriteHeader(400)
				enc.Encode(M{"error": fmt.Sprint(e)})
			}
		}
	}()
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<20))
	dec.UseNumber()
	check(dec.Decode(&q) == nil && q != nil, "无效请求")
	if rpc {
		if readOnly && q["method"] == "tools/call" {
			check(readable(str(obj(q["params"])["name"])), "此设备只有读取权限")
		}
		if readOnly && q["method"] == "tools/list" {
			tools := []M{}
			for _, v := range obj(mcp(q, actor))["tools"].([]M) {
				if readable(str(v["name"])) {
					tools = append(tools, v)
				}
			}
			enc.Encode(M{"jsonrpc": "2.0", "id": q["id"], "result": M{"tools": tools}})
			return
		}
		if strings.HasPrefix(str(q["method"]), "notifications/") {
			w.WriteHeader(202)
			return
		}
		result := scopedMCP(q, actor, scope)
		if q["method"] == "tools/call" {
			params := obj(q["params"])
			args, _ := params["arguments"].(M)
			recordCall(r, "MCP", str(params["name"]), args, external)
		}
		enc.Encode(M{"jsonrpc": "2.0", "id": q["id"], "result": result})
		return
	}
	check(strings.HasPrefix(r.URL.Path, "/api/"), "未知地址")
	op := strings.TrimPrefix(r.URL.Path, "/api/")
	if op == "folders" || op == "write_export" {
		if external || r.Header.Get("Origin") != "http://"+r.Host {
			http.Error(w, "Forbidden", 403)
			return
		}
		enc.Encode(localFiles(op, q))
		return
	}
	if op == "remote" || op == "activity" {
		if external || r.Header.Get("Origin") != "http://"+r.Host {
			http.Error(w, "Forbidden", 403)
			return
		}
		if op == "activity" {
			enc.Encode(recentCalls())
			return
		}
		enc.Encode(remote.control(q))
		return
	}
	if readOnly && !readable(op) {
		w.WriteHeader(403)
		enc.Encode(M{"error": "此设备只有读取权限"})
		return
	}
	if !projectAllowed(op, q, scope) {
		http.Error(w, `{"error":"密钥未授权此工程"}`, 403)
		return
	}
	result := scopedRun(op, q, actor, scope)
	recordCall(r, "HTTP", op, q, external)
	enc.Encode(result)
}
func main() {
	defer func() {
		if problem := recover(); problem != nil {
			startupError(fmt.Sprint(problem))
			os.Exit(1)
		}
	}()
	if strings.EqualFold(filepath.Base(os.Args[0]), "GridCore.exe") && (len(os.Args) < 2 || os.Args[1] != "--desktop") {
		startupError("请从桌面快捷方式启动 WEX-Grid。")
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "--desktop" {
		initPaths()
		desktopSession(os.Stdin, os.Stdout)
		return
	}
	stop := len(os.Args) > 1 && os.Args[1] == "--stop"
	ln, err := net.Listen("tcp4", "127.0.0.1:8765")
	if err != nil {
		if !controlExisting(stop) {
			return
		}
		ln, err = net.Listen("tcp4", "127.0.0.1:8765")
		if err != nil {
			panic(err)
		}
	} else if stop {
		ln.Close()
		dialog("本机未检测到正在监听的 WEX-Grid。", 0x40)
		return
	}
	defer ln.Close()
	initPaths()
	defer remote.startRecovery("wex-remote.json")()
	server := http.Server{Handler: http.HandlerFunc(serve), ReadHeaderTimeout: 5 * time.Second}
	fmt.Println("http://127.0.0.1:8765")
	watchStop(ln)
	go openWorkbench()
	if e := server.Serve(ln); !errors.Is(e, net.ErrClosed) {
		panic(e)
	}
}

func projectAllowed(op string, q M, scope string) bool {
	if scope == "" {
		return true
	}
	switch op {
	case "list_projects", "project_index", "list_fields", "get_field_definition":
		return true
	}
	if op == "list_inbox" {
		_, ok := q["project"]
		return !ok || str(q["project"]) == scope
	}
	if v, ok := q["to_project"]; ok && str(v) != scope {
		return false
	}
	return str(q["project"]) == scope
}
func scopedRun(op string, q M, actor, scope string) any {
	check(projectAllowed(op, q, scope), "密钥未授权此工程")
	if scope != "" && op == "list_inbox" {
		return runAs(op, M{"project": scope, "since": q["since"]}, actor)
	}
	if scope != "" && (op == "list_projects" || op == "project_index") {
		out := []M{}
		for _, item := range runAs("project_index", M{}, actor).([]M) {
			if item["project"] == scope {
				if op == "list_projects" {
					delete(item, "revision")
				}
				out = append(out, item)
			}
		}
		return out
	}
	return runAs(op, q, actor)
}
