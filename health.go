package main

import (
	"os"
	"path"
	"strings"
	"time"
)

func projectHealth(id string) M {
	check(key.MatchString(id), "工程编号无效")
	b, e := os.ReadFile(projectFile(id))
	check(e == nil, "无法打开工程")
	return inspectProject(parsed(b))
}
func inspectProject(p M) M {
	problems := []M{}
	notices := []M{}
	issue := func(code, kind, detail string) {
		problems = append(problems, M{"code": code, "kind": kind, "detail": detail})
	}
	ids := map[string]bool{}
	files := map[string]string{}
	cells := arr(p["cells"])
	boards := arr(p["blocks"])
	graph := map[string][]string{}
	connected := map[string]bool{}
	for _, group := range []string{"blocks", "cells"} {
		for _, raw := range arr(p[group]) {
			row := obj(raw)
			id := str(row["id"])
			if ids[id] || group == "cells" && !cell.MatchString(id) || group == "blocks" && !block.MatchString(id) {
				issue(id, "编码异常", "重复或格式无效")
			}
			ids[id] = true
			if group == "cells" {
				graph[id] = nil
				if f := str(row["file"]); f != "" {
					f = strings.ToLower(path.Clean(strings.ReplaceAll(f, "\\", "/")))
					if other, exists := files[f]; exists {
						issue(id, "路径重复", "与 "+other+" 共用 "+f)
					} else {
						files[f] = id
					}
				}
				missing := readiness(row)["missing"].([]string)
				if len(missing) > 0 {
					issue(id, "施工准备", strings.Join(missing, "、"))
				}
			}
		}
	}
	for _, raw := range boards {
		row := obj(raw)
		id := str(row["id"])
		rel, _ := row["relations"].(M)
		for k := range rel {
			if !ids[k] || !block.MatchString(k) {
				issue(id, "失效连线", k)
			}
		}
	}
	layout, _ := p["layout"].(M)
	for k, pos := range layout {
		l, _ := pos.(M)
		c, _ := l["canvas"].(M)
		if to := str(c["jumpCode"]); to != "" {
			if !ids[to] {
				issue(k, "失效跳转", to)
			} else {
				connected[k] = true
				connected[to] = true
			}
		}
	}
	for _, raw := range cells {
		row := obj(raw)
		id := str(row["id"])
		deps, _ := row["dependencies"].([]any)
		seen := map[string]bool{}
		for _, d := range deps {
			to := str(d)
			if _, ok := graph[to]; !ok || to == "" {
				issue(id, "失效依赖", to)
				continue
			}
			if seen[to] {
				issue(id, "重复依赖", to)
				continue
			}
			seen[to] = true
			graph[id] = append(graph[id], to)
			connected[id] = true
			connected[to] = true
		}
	}
	// Report each strongly connected component once.
	index, low, on := map[string]int{}, map[string]int{}, map[string]bool{}
	stack := []string{}
	var visit func(string)
	visit = func(v string) {
		index[v] = len(index) + 1
		low[v] = index[v]
		on[v] = true
		stack = append(stack, v)
		self := false
		for _, w := range graph[v] {
			if w == v {
				self = true
			}
			if index[w] == 0 {
				visit(w)
				low[v] = min(low[v], low[w])
			} else if on[w] {
				low[v] = min(low[v], index[w])
			}
		}
		if low[v] == index[v] {
			group := []string{}
			for {
				w := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				on[w] = false
				group = append(group, w)
				if v == w {
					break
				}
			}
			if self || len(group) > 1 {
				issue(v, "循环依赖", strings.Join(group, "、"))
			}
		}
	}
	for _, raw := range cells {
		id := str(obj(raw)["id"])
		if !connected[id] {
			notices = append(notices, M{"code": id, "kind": "孤立格子", "detail": "没有有效依赖、引用或编码跳转，独立任务可忽略"})
		}
		if index[id] == 0 {
			visit(id)
		}
	}
	return M{"at": time.Now().Format(time.RFC3339), "blocks": len(boards), "cells": len(cells), "issues": problems, "notices": notices}
}
