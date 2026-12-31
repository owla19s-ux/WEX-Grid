package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
)

func rules(p M) []any {
	if c, ok := p["constraints"]; ok {
		return arr(c)
	}
	return []any{}
}
func validateRules(p M, ids map[string]bool) {
	seen := map[string]bool{}
	for _, v := range rules(p) {
		r := obj(v)
		id := str(r["id"])
		check(id != "" && id == r["id"] && !seen[id] && str(r["content"]) != "", "约束编号或内容无效 "+id)
		seen[id] = true
		targets := arr(r["targets"])
		check(len(targets) > 0, "约束缺少目标 "+id)
		for _, t := range targets {
			check(t == "*" || ids[str(t)] && str(t) == t, "约束目标不存在 "+id)
		}
	}
}
func applies(target, code string) bool {
	return target == "*" || target == code || block.MatchString(target) && strings.HasPrefix(code, target)
}
func filterRules(p M, code string, tree bool) []any {
	out := []any{}
	for _, v := range rules(p) {
		for _, t := range arr(obj(v)["targets"]) {
			if code == "" || applies(str(t), code) || tree && applies(code, str(t)) {
				out = append(out, v)
				break
			}
		}
	}
	return out
}
func rev(v any) string { b, _ := json.Marshal(v); return fmt.Sprintf("%x", sha256.Sum256(b)) }
func brief(t M) M {
	out := M{}
	for _, k := range []string{"id", "name", "file", "description", "interfaces", "constraints"} {
		if v, ok := t[k]; ok {
			out[k] = v
		}
	}
	return out
}
func byCode(op string, a M) any {
	id, code := str(a["project"]), str(a["code"])
	p := read(id)
	idx := map[string]M{}
	for _, k := range []string{"blocks", "cells"} {
		for _, v := range arr(p[k]) {
			t := obj(v)
			idx[str(t["id"])] = t
		}
	}
	t := idx[code]
	switch op {
	case "list_constraints":
		check(code == "" || t != nil, "编码不存在")
		out := M{"constraints": filterRules(p, code, false)}
		if code == "" {
			out["revision"] = rev(rules(p))
		}
		return out
	case "set_constraints":
		check(a["revision"] == rev(rules(p)), "约束已变化，请重新读取")
		p["constraints"] = arr(a["constraints"])
		valid(p)
		save(id, p)
		return M{"revision": rev(rules(p))}
	}
	check(t != nil, "编码不存在")
	v := selection(a)
	switch op {
	case "update_by_code":
		check(a["revision"] == rev(t), "该编码已变化，请重新读取")
		changes := obj(a["changes"])
		check(len(changes) > 0, "缺少变更")
		for k := range changes {
			check(k != "id", "不能修改编码")

		}
		patchObject(t, changes)
		valid(p)
		save(id, p)
		fallthrough
	case "get_by_code":
		out := M{"data": v.pick(t, ownerOf(code)), "revision": rev(t)}
		if v.active() {
			out["context"] = v.context(p, code)
		}
		return out
	case "get_block":
		check(block.MatchString(code), "需要板块编码")
		out := M{"constraints": filterRules(p, code, true)}
		for _, k := range []string{"blocks", "cells"} {
			items := []any{}
			for _, v := range arr(p[k]) {
				if applies(code, str(obj(v)["id"])) {
					items = append(items, v)
				}
			}
			out[k] = items
		}
		result := v.tree(out)
		if v.active() {
			result["context"] = v.context(p, code)
		}
		return result
	case "export_task":
		check(cell.MatchString(code), "请选择文件编码")
		parents, deps, users := []M{}, []M{}, []M{}
		for i := 1; i < len(code) && code[i-1] >= 'A'; i++ {
			parents = append(parents, brief(idx[code[:i]]))
		}
		for _, d := range arr(t["dependencies"]) {
			deps = append(deps, brief(idx[str(d)]))
		}
		for _, v := range arr(p["cells"]) {
			for _, d := range arr(obj(v)["dependencies"]) {
				if d == code {
					users = append(users, brief(obj(v)))
				}
			}
		}
		if v.active() {
			out := v.context(p, code)
			out["kind"] = "task"
			out["main"] = v.pick(t, "file")
			for i, x := range deps {
				deps[i] = v.pick(x, "file")
			}
			for i, x := range users {
				users[i] = v.pick(x, "file")
			}
			out["dependencies"] = deps
			out["dependents"] = users
			return out
		}
		return M{"kind": "task", "project": M{"name": p["name"], "description": p["description"]}, "main": t, "parents": parents, "dependencies": deps, "dependents": users, "constraints": filterRules(p, code, false)}
	}
	panic("未知操作")
}

var codeTools = []struct{ name, desc, fields string }{
	{"get_by_code", "按编码读取单项和版本", "code"},
	{"update_by_code", "用 get_by_code 的 revision 局部替换字段，未提交字段保持不变", "code revision changes"},
	{"get_block", "按板块编码读取全部下级设计和适用约束", "code"},
	{"export_task", "输出单个文件编码及其任务上下文", "code"},
	{"list_constraints", "列出约束。可选 code 筛选，省略返回列表版本", ""},
	{"set_constraints", "用 list_constraints 返回的全表版本替换约束列表。每项含 id、targets 数组和 content", "revision constraints"},
}

func schemas() []M {
	filters := M{"owner": M{"type": "string"}}
	scenarioProps(filters)
	tools := []M{
		{"name": "list_fields", "description": "按 owner 或场景列出字段目录", "inputSchema": M{"type": "object", "properties": filters}},
		{"name": "get_field_definition", "description": "根据字段编号查询定义", "inputSchema": M{"type": "object", "properties": M{"id": M{"type": "string"}}, "required": []string{"id"}}},
	}
	for _, s := range codeTools {
		props := M{}
		required := append([]string{"project"}, strings.Fields(s.fields)...)
		for _, k := range required {
			props[k] = M{"type": "string"}
		}
		switch s.name {
		case "get_by_code", "get_block", "export_task":
			scenarioProps(props)
		case "list_constraints":
			props["code"] = M{"type": "string"}
		case "update_by_code":
			props["changes"] = M{"type": "object"}
		case "set_constraints":
			props["constraints"] = M{"type": "array", "items": M{"type": "object"}}
		}
		tools = append(tools, M{"name": s.name, "description": s.desc, "inputSchema": M{"type": "object", "properties": props, "required": required}})
	}
	return tools
}
