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
func byCode(op string, a M, actor string) any {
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
		return withLocks(out, p, code)
	case "set_constraints":
		check(a["revision"] == rev(rules(p)), "约束已变化，请重新读取")
		p["constraints"] = arr(a["constraints"])
		valid(p)
		if p["blockLocks"] != nil {
			enforceLocks(read(id), p)
		}
		save(id, p, actor)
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
		if d, changed := changes["dependencies"]; changed {
			t["dependencies"] = d
			trimLinks(t)
		}
		patchObject(t, changes)
		valid(p)
		if p["blockLocks"] != nil {
			enforceLocks(read(id), p)
		}
		save(id, p, actor)
		fallthrough
	case "get_by_code":
		out := M{"data": v.pick(t, ownerOf(code)), "revision": rev(t)}
		if op == "update_by_code" && cell.MatchString(code) {
			out["readiness"] = readiness(t)
		}
		if v.active() {
			out["context"] = v.context(p, code)
		}
		return withLocks(out, p, code)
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
		return withLocks(result, p, code)
	case "get_design":
		out := (view{}).context(p, code)
		out["main"] = t
		out["revision"] = rev(t)
		refs, users := []M{}, []M{}
		if cell.MatchString(code) {
			out["readiness"] = readiness(t)
			for _, d := range deps(t) {
				refs = append(refs, brief(idx[str(d)]))
			}
			for _, raw := range arr(p["cells"]) {
				a := obj(raw)
				for _, d := range deps(a) {
					if d == code {
						r := brief(a)
						if links, ok := a["links"].(M); ok && links[code] != nil {
							r["contract"] = links[code]
						}
						users = append(users, r)
					}
				}
			}
		} else {
			children := []M{}
			for _, k := range []string{"blocks", "cells"} {
				for _, raw := range arr(p[k]) {
					a := obj(raw)
					id := str(a["id"])
					parent := strings.TrimRight(id, "0123456789")
					if id == parent {
						parent = id[:len(id)-1]
					}
					if parent == code {
						children = append(children, brief(a))
					}
				}
			}
			out["children"] = children
			for _, raw := range arr(p["blocks"]) {
				a := obj(raw)
				id := str(a["id"])
				if rel, ok := t["relations"].(M); ok && rel[id] != nil {
					refs = append(refs, brief(a))
				}
				if rel, ok := a["relations"].(M); ok && rel[code] != nil {
					r := brief(a)
					r["relation"] = rel[code]
					users = append(users, r)
				}
			}
		}
		out["dependencies"] = refs
		out["dependents"] = users
		return withLocks(out, p, code)
	case "export_task":
		check(cell.MatchString(code), "请选择文件编码")
		references, users := []M{}, []M{}
		for _, d := range deps(t) {
			references = append(references, v.pick(brief(idx[str(d)]), "file"))
		}
		for _, item := range arr(p["cells"]) {
			for _, d := range deps(obj(item)) {
				if d == code {
					users = append(users, v.pick(brief(obj(item)), "file"))
				}
			}
		}
		out := v.context(p, code)
		out["kind"] = "task"
		out["main"] = v.pick(t, "file")
		out["dependencies"] = references
		out["dependents"] = users
		out["readiness"] = readiness(t)
		return withLocks(out, p, code)
	}
	panic("未知操作")
}

var codeTools = []struct{ name, desc, fields string }{
	{"project_revision", "读取工程级 revision，新增、移动和删除前调用", ""},
	{"add_by_code", "批量新增板块或文件，items 每项含 id、可选 name 及 position。传工程 revision", "revision items"},
	{"move_by_code", "移动编码及下级并同步引用，target 为新编码，可附 position。仅移动位置时 target 填原编码。传工程 revision", "code revision target"},
	{"delete_by_code", "删除单个无下级、未被引用的编码，传工程 revision", "code revision"},
	{"health_check", "检查已保存工程的依赖、循环、孤立文件、路径和施工准备", ""},
	{"get_design", "按编码读取完整设计、上级说明、适用约束、直接依赖和反向引用，板块含直属子项。只读设计，非施工指令", "code"},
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
	tools = append(tools, inboxTools()...)
	for _, s := range codeTools {
		props := M{}
		required := append([]string{"project"}, strings.Fields(s.fields)...)
		for _, k := range required {
			props[k] = M{"type": "string"}
		}
		switch s.name {
		case "add_by_code":
			props["items"] = M{"type": "array", "items": M{"type": "object"}}
		case "move_by_code":
			props["position"] = M{"type": "object"}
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
