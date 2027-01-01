package main

import "strings"

// Run under the same project lock and revision check as full saves.
func editStructure(op, id string, a M, actor string) M {
	old := read(id)
	check(old["revision"] == a["revision"], "工程已变化，请重新读取 project_revision")
	p := read(id)
	check(p["revision"] == old["revision"], "工程已变化，请重新读取")
	rows := map[string]M{}
	for _, k := range []string{"cells", "blocks"} {
		for _, r := range arr(p[k]) {
			rows[str(obj(r)["id"])] = obj(r)
		}
	}
	pos, _ := p["layout"].(M)
	if pos == nil {
		pos = M{}
	}
	p["layout"] = pos
	from, to := str(a["code"]), str(a["target"])
	changed := []string{}
	affected := map[string]string{}
	if op == "add_by_code" {
		items := arr(a["items"])
		check(len(items) > 0, "需要 items 数组")
		for _, r := range items {
			t := obj(r)
			code := str(t["id"])
			check(rows[code] == nil && (block.MatchString(code) || cell.MatchString(code)), "编码无效或已存在 "+code)
			if t["name"] == nil || t["name"] == "" {
				t["name"] = code
			}
			k := "cells"
			if block.MatchString(code) {
				k = "blocks"
			}
			if v, ok := t["position"]; ok {
				pos[code] = obj(v)
				delete(t, "position")
			}
			p[k] = append(arr(p[k]), t)
			rows[code] = t
			changed = append(changed, code)
		}
	} else {
		check(rows[from] != nil, "找不到编码 "+from)
		if op == "delete_by_code" {
			for k := range rows {
				check(k == from || !applies(from, k), "板块仍有下级 "+k)
			}
			for _, k := range []string{"blocks", "cells"} {
				kept := []any{}
				for _, v := range arr(p[k]) {
					if obj(v)["id"] != from {
						kept = append(kept, v)
					}
				}
				p[k] = kept
			}
			delete(pos, from)
			changed = append(changed, from)
		} else {
			if to == "" {
				to = from
			}
			check(block.MatchString(from) && block.MatchString(to) || cell.MatchString(from) && cell.MatchString(to), "目标必须为同类型完整编码")
			check(to == from || !applies(from, to), "不能将板块移动到自己内部")
			rename := func(code string) string {
				if applies(from, code) {
					return to + strings.TrimPrefix(code, from)
				}
				return code
			}
			for k := range rows {
				if applies(from, k) {
					dest := rename(k)
					check(dest == k || rows[dest] == nil, "目标已存在 "+dest)
					affected[k] = dest
				}
			}
			for k, t := range rows {
				if name, ok := affected[k]; ok {
					t["id"] = name
					changed = append(changed, name)
				}
				if ds, ok := t["dependencies"].([]any); ok {
					for i, v := range ds {
						ds[i] = rename(str(v))
					}
				}
				for _, field := range []string{"relations", "links"} {
					if values, ok := t[field].(M); ok {
						out := M{}
						for code, v := range values {
							out[rename(code)] = v
						}
						t[field] = out
					}
				}
			}
			for _, v := range rules(p) {
				targets := arr(obj(v)["targets"])
				for i, k := range targets {
					targets[i] = rename(str(k))
				}
			}
			mapped := M{}
			for k, v := range pos {
				l := obj(v)
				c, _ := l["canvas"].(M)
				for _, name := range []string{"board", "jumpCode"} {
					if s := str(c[name]); s != "" {
						c[name] = rename(s)
					}
				}
				if k == from && to != from && cell.MatchString(k) && c != nil {
					c["board"] = strings.TrimRight(to, "0123456789")
				}
				mapped[rename(k)] = l
			}
			pos = mapped
			p["layout"] = pos
			if v, ok := a["position"]; ok {
				l, _ := pos[to].(M)
				if l == nil {
					l = M{}
				}
				for k, data := range obj(v) {
					if k == "canvas" && l[k] != nil {
						c := obj(l[k])
						for f, x := range obj(data) {
							c[f] = x
						}
					} else {
						l[k] = data
					}
				}
				pos[to] = l
			}
		}
	}
	// Reject dangling canvas references, including incoming jumps on deletion.
	present := map[string]bool{}
	for _, k := range []string{"blocks", "cells"} {
		for _, v := range arr(p[k]) {
			present[str(obj(v)["id"])] = true
		}
	}
	layers := map[string]bool{}
	levels, _ := p["canvasLayers"].([]any)
	if len(levels) == 0 {
		layers["s1"] = true
	}
	for _, v := range levels {
		layers[str(obj(v)["id"])] = true
	}
	for k, v := range pos {
		if canvas, ok := obj(v)["canvas"]; ok {
			c := obj(canvas)
			if b := str(c["board"]); b != "" {
				check(present[b] && block.MatchString(b), k+" 指向无效板块 "+b)
			}
			if dest := str(c["jumpCode"]); dest != "" {
				check(present[dest], k+" 存在跳转引用 "+dest)
			}
			for _, f := range []string{"layer", "jump"} {
				if s := str(c[f]); s != "" {
					check(layers[s], k+" 指向无效层级 "+s)
				}
			}
		}
	}
	valid(p)
	enforceLocks(old, p)
	response := save(id, p, actor)
	delete(response, "warnings")
	response["codes"] = changed
	response["mapping"] = affected
	return response
}
