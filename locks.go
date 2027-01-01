package main

import "strings"

// Lock changes are accepted only on the private desktop pipe, never via run/MCP.
func setBlockLock(q M) M {
	lock.Lock()
	defer lock.Unlock()
	id, code := str(q["project"]), str(q["code"])
	p := read(id)
	check(q["revision"] == p["revision"], "工程已更新，请先同步再设置锁")
	found := false
	for _, raw := range arr(p["blocks"]) {
		if obj(raw)["id"] == code {
			found = true
		}
	}
	check(found, "板块不存在")
	kind := str(q["kind"])
	enabled, ok := q["enabled"].(bool)
	check(ok && (kind == "structure" || kind == "content"), "锁类型错误")
	locks, _ := p["blockLocks"].(M)
	if locks == nil {
		locks = M{}
	}
	flags, _ := locks[code].(M)
	if flags == nil {
		flags = M{}
	}
	if enabled {
		flags[kind] = true
		locks[code] = flags
		// Record default positions that only existed in the desktop view.
		if kind == "structure" {
			layout, _ := p["layout"].(M)
			if layout == nil {
				layout = M{}
			}
			rendered, _ := q["layout"].(M)
			for k, pos := range rendered {
				if applies(code, k) && layout[k] == nil {
					layout[k] = pos
				}
			}
			p["layout"] = layout
		}
	} else {
		delete(flags, kind)
		if len(flags) == 0 {
			delete(locks, code)
		}
	}
	if len(locks) > 0 {
		p["blockLocks"] = locks
	} else {
		delete(p, "blockLocks")
	}
	valid(p)
	result := save(id, p, "桌面锁定设置")
	result["blockLocks"] = locks
	return result
}

func member(p M, code, id string) bool {
	layout, _ := p["layout"].(M)
	pos, _ := layout[id].(M)
	c, _ := pos["canvas"].(M)
	return applies(code, id) || applies(code, str(c["board"]))
}

// Compare the protected subset, including links from outside the subtree.
func protected(p M, code, kind string) string {
	layout, _ := p["layout"].(M)
	rows := M{}
	layers := map[string]bool{}
	for _, group := range []string{"blocks", "cells"} {
		for _, raw := range arr(p[group]) {
			row := obj(raw)
			id := str(row["id"])
			inside := member(p, code, id)
			picked := M{}
			if inside {
				for k, v := range row {
					structural := k == "id" || k == "dependencies" || k == "relations" || k == "links" || k == "freePool" || k == "parent" || k == "board" || k == "layer"
					if (kind == "structure") == structural {
						picked[k] = v
					}
				}
			} else if kind == "structure" {
				for _, d := range deps(row) {
					if member(p, code, str(d)) {
						picked["dep:"+str(d)] = true
					}
				}
				for _, field := range []string{"links", "relations"} {
					targets, _ := row[field].(M)
					for k, v := range targets {
						if member(p, code, k) {
							picked[field+":"+k] = v
						}
					}
				}
			}
			if kind == "structure" {
				pos, _ := layout[id].(M)
				c, _ := pos["canvas"].(M)
				if inside {
					picked["position"] = pos
					layers[str(c["layer"])] = true
				} else if member(p, code, str(c["jumpCode"])) {
					picked["cross"] = []any{c["jumpCode"], c["jump"], c["board"]}
				}
			}
			if inside || len(picked) > 0 {
				rows[id] = picked
			}
		}
	}
	if kind == "content" {
		var constraints []any
		for _, v := range rules(p) {
			for _, target := range arr(obj(v)["targets"]) {
				if applies(str(target), code) || member(p, code, str(target)) {
					constraints = append(constraints, v)
					break
				}
			}
		}
		rows["$constraints"] = constraints
	} else {
		list, _ := p["canvasLayers"].([]any)
		for i, raw := range list {
			l, _ := raw.(M)
			id := str(l["id"])
			if layers[id] || i == 0 && layers[""] {
				rows["$layer:"+id] = i
			}
		}
	}
	return rev(rows)
}

func enforceLocks(old, next M) {
	locks, _ := old["blockLocks"].(M)
	if supplied, ok := next["blockLocks"]; ok {
		check(rev(supplied) == rev(old["blockLocks"]), "只有桌面工作台可以更改板块锁")
	} else if len(locks) > 0 {
		next["blockLocks"] = locks
	}
	for code, v := range locks {
		flags := obj(v)
		for _, kind := range []string{"structure", "content"} {
			if flags[kind] != true {
				continue
			}
			label := "结构"
			if kind == "content" {
				label = "内容"
			}
			check(protected(old, code, kind) == protected(next, code, kind), "板块 "+code+" 已锁定"+label+"，需由用户在桌面解锁")
		}
	}
}

func withLocks(out, p M, code string) M {
	locks, _ := p["blockLocks"].(M)
	if len(locks) == 0 {
		return out
	}
	relevant := M{}
	for k, v := range locks {
		if member(p, k, code) || strings.HasPrefix(k, code) {
			relevant[k] = v
		}
	}
	if len(relevant) > 0 {
		out["blockLocks"] = relevant
	}
	return out
}
