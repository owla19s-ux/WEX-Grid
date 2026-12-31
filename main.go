package main

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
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
		for _, d := range arr(a["dependencies"]) {
			s := str(d)
			check(d == s && cell.MatchString(s) && ids[s] && s != a["id"] && !seen[s], "无效或重复依赖 "+s)
			seen[s] = true
		}
	}
	validateRules(p, ids)
	if l, ok := p["layout"]; ok {
		for id, v := range obj(l) {
			pos := obj(v)
			_, x := pos["x"].(float64)
			_, y := pos["y"].(float64)
			check(ids[id] && x && y, "布局错误 "+id)
		}
	}
}
func read(id string) M {
	check(key.MatchString(id), "工程标识无效")
	b, e := os.ReadFile("Projects/" + id + ".json")
	check(e == nil, "无法打开工程")
	var p M
	check(json.Unmarshal(b, &p) == nil, "JSON 语法错误")
	valid(p)
	p["revision"] = fmt.Sprintf("%x", sha256.Sum256(b))
	return p
}
func run(op string, a M) any {
	lock.Lock()
	defer lock.Unlock()
	id := str(a["project"])
	if op == "list_fields" || op == "get_field_definition" {
		return directory(op, a)
	}
	if op == "project_revision" {
		check(key.MatchString(id), "工程标识无效")
		b, e := os.ReadFile("Projects/" + id + ".json")
		check(e == nil, "无法读取工程")
		return M{"revision": fmt.Sprintf("%x", sha256.Sum256(b))}
	}
	if op == "list_projects" {
		list := []M{}
		files, _ := filepath.Glob("Projects/*.json")
		for _, f := range files {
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
		if a["layout"] != true {
			delete(p, "layout")
		}
		if code := str(a["code"]); code != "" {
			for _, k := range []string{"blocks", "cells"} {
				for _, v := range arr(p[k]) {
					if obj(v)["id"] == code {
						return view.pick(obj(v), ownerOf(code))
					}
				}
			}
			panic("编码不存在")
		}
		return view.tree(p)
	}
	if op != "save_project" {
		return byCode(op, a)
	}
	p := obj(a["data"])
	valid(p)
	if id == "" {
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
	}
	return save(id, p)
}
func save(id string, p M) M {
	delete(p, "revision")
	b, e := json.MarshalIndent(p, "", "  ")
	check(e == nil, "编码失败")
	f, e := os.CreateTemp("Projects", "save-")
	check(e == nil, "无法写入目录")
	defer os.Remove(f.Name())
	_, e = f.Write(b)
	closed := f.Close()
	check(e == nil && closed == nil, "写入失败")
	check(os.Rename(f.Name(), "Projects/"+id+".json") == nil, "保存失败")
	return M{"project": id, "revision": fmt.Sprintf("%x", sha256.Sum256(b))}
}
func mcp(q M) any {
	switch q["method"] {
	case "initialize":
		return M{"protocolVersion": "2025-03-26", "capabilities": M{"tools": M{}}, "serverInfo": M{"name": "WEX-Grid", "version": "0.2.0"}}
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
		b, _ := json.Marshal(run(str(p["name"]), a))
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
	check(dec.Decode(&q) == nil && q != nil, "无效请求")
	if rpc {
		if readOnly && q["method"] == "tools/call" {
			check(readable(str(obj(q["params"])["name"])), "此设备只有读取权限")
		}
		if readOnly && q["method"] == "tools/list" {
			tools := []M{}
			for _, v := range obj(mcp(q))["tools"].([]M) {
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
		enc.Encode(M{"jsonrpc": "2.0", "id": q["id"], "result": mcp(q)})
		return
	}
	check(strings.HasPrefix(r.URL.Path, "/api/"), "未知地址")
	op := strings.TrimPrefix(r.URL.Path, "/api/")
	if op == "remote" {
		if external || r.Header.Get("Origin") != "http://"+r.Host {
			http.Error(w, "Forbidden", 403)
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
	enc.Encode(run(op, q))
}
func main() {
	if _, err := os.Stat("Projects"); os.IsNotExist(err) {
		if os.Mkdir("Projects", 0700) != nil {
			panic("无法创建 Projects")
		}
		if os.WriteFile("Projects/demo.json", sample, 0600) != nil {
			panic("无法保存示例")
		}
	}
	server := http.Server{Addr: "127.0.0.1:8765", Handler: http.HandlerFunc(serve), ReadHeaderTimeout: 5 * time.Second}
	fmt.Println("http://127.0.0.1:8765")
	panic(server.ListenAndServe())
}
