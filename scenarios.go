package main

import (
	"bytes"
	"encoding/json"
	"maps"
	"os"
	"slices"
	"strings"
)

type fieldDef struct {
	ID     string   `json:"id"`
	Key    string   `json:"key"`
	Owners []string `json:"owners"`
	Modes  string   `json:"modes"`
	Output string   `json:"output"`
}

var catalog struct {
	Version   string   `json:"version"`
	Scenarios []string `json:"scenarios"`
	Fields    []M      `json:"fields"`
}
var definitions, defaults []fieldDef

func init() {
	_, body, found := bytes.Cut(page, []byte(`<script type="application/json" id="catalog">`))
	raw, _, _ := bytes.Cut(body, []byte("</script>"))
	check(found && json.Unmarshal(raw, &catalog) == nil, "字段目录无效")
	data, _ := json.Marshal(catalog.Fields)
	check(json.Unmarshal(data, &definitions) == nil, "字段定义无效")
	defaults = slices.Clone(definitions)
}

type view struct {
	index    int
	optional bool
	keys     map[string]bool
}

func selection(a M) view {
	s := str(a["scenario"])
	v := view{index: slices.Index(catalog.Scenarios, s), optional: a["include_optional"] == true}
	check(s == "" || s == "全部字段" || v.index >= 0, "未知场景")
	if value, ok := a["fields"]; ok {
		v.keys = map[string]bool{}
		for _, k := range arr(value) {
			name := str(k)
			known := false
			for _, f := range definitions {
				if f.Key == name || f.ID == name {
					known = true
					break
				}
			}
			check(known, "未知字段 "+name)
			v.keys[name] = true
		}
	}
	return v
}
func (v view) active() bool { return v.index >= 0 || v.keys != nil }
func (v view) allow(f fieldDef) bool {
	if f.Output == "always" {
		return true
	}
	if v.keys != nil {
		return v.keys[f.Key] || v.keys[f.ID]
	}
	if v.index < 0 {
		return true
	}
	mode := []rune(f.Modes)[v.index]
	return mode == '●' || v.optional && mode == '△'
}
func directory(op string, a M) any {
	v := selection(a)
	result := []M{}
	for i, f := range definitions {
		if op == "get_field_definition" {
			if f.ID == str(a["id"]) {
				return catalog.Fields[i]
			}
			continue
		}
		if owner := str(a["owner"]); owner != "" && !slices.Contains(f.Owners, owner) {
			continue
		}
		if v.allow(f) {
			result = append(result, catalog.Fields[i])
		}
	}
	check(op == "list_fields", "字段编码不存在")
	return M{"version": catalog.Version, "scenarios": catalog.Scenarios, "fields": result}
}
func (v view) pick(t M, owner string) M {
	if !v.active() {
		return t
	}
	out := M{}
	for _, f := range definitions {
		if val, ok := t[f.Key]; ok && slices.Contains(f.Owners, owner) && v.allow(f) {
			out[f.Key] = val
		}
	}
	if owner == "block" && t["relations"] != nil {
		out["relations"] = t["relations"]
	}
	if owner == "file" {
		for _, name := range []string{"task", "record"} {
			if sub, ok := t[name].(M); ok {
				if fields := v.pick(sub, name); len(fields) > 0 {
					out[name] = fields
				}
			}
		}
		if links, ok := t["links"].(M); ok {
			l := M{}
			for id, x := range links {
				if row, ok := x.(M); ok {
					if fields := v.pick(row, "connection"); len(fields) > 0 {
						l[id] = fields
					}
				}
			}
			if len(l) > 0 {
				out["links"] = l
			}
		}
	}
	return out
}
func ownerOf(code string) string {
	if block.MatchString(code) {
		return "block"
	}
	return "file"
}
func (v view) tree(p M) M {
	if !v.active() {
		return p
	}
	out := v.pick(p, "project")
	for _, key := range []string{"blocks", "cells"} {
		items := []any{}
		for _, item := range arr(p[key]) {
			t := obj(item)
			items = append(items, v.pick(t, ownerOf(str(t["id"]))))
		}
		out[key] = items
	}
	out["projection"] = true
	return out
}
func (v view) context(p M, code string) M {
	parents := []M{}
	for i := 1; i < len(code) && code[i-1] >= 'A'; i++ {
		for _, item := range arr(p["blocks"]) {
			if b := obj(item); b["id"] == code[:i] {
				parents = append(parents, v.pick(b, "block"))
				break
			}
		}
	}
	project := M{}
	for k, value := range v.pick(p, "project") {
		switch k {
		case "blocks", "cells", "layout", "revision", "constraints":
			continue
		}
		project[k] = value
	}
	delete(project, "constraints")
	return M{"project": project, "parents": parents, "constraints": filterRules(p, code, false)}
}
func patchObject(dst, src M) {
	for k, val := range src {
		if k == "task" || k == "record" || k == "links" {
			sub := obj(val)
			old, ok := dst[k].(M)
			if !ok {
				check(dst[k] == nil, "已有字段类型不兼容")
				old = M{}
				dst[k] = old
			}
			if k == "links" {
				for code, data := range sub {
					check(cell.MatchString(code), "连接编码无效")
					row, ok := old[code].(M)
					if !ok {
						row = M{}
						old[code] = row
					}
					for key, value := range obj(data) {
						row[key] = value
					}
				}
			} else {
				for key, value := range sub {
					old[key] = value
				}
			}
		} else {
			dst[k] = val
		}
	}
}
func scenarioProps(props M) {
	props["scenario"] = M{"type": "string", "description": strings.Join(catalog.Scenarios, "、") + "，省略可读取完整数据"}
	props["include_optional"] = M{"type": "boolean"}
	props["fields"] = M{"type": "array", "items": M{"type": "string"}}
}

const modePath = "wex-modes.json"

func validMode(s string) bool {
	return len([]rune(s)) == len(catalog.Scenarios) && strings.Trim(s, "●△—") == ""
}
func assignMode(i int, s string) {
	definitions[i].Modes = s
	f := maps.Clone(catalog.Fields[i])
	f["modes"] = s
	catalog.Fields[i] = f
}
func loadModes() {
	b, _ := os.ReadFile(modePath)
	var settings map[string]string
	if json.Unmarshal(b, &settings) != nil {
		return
	}
	for i, f := range defaults {
		if s := settings[f.ID]; validMode(s) {
			assignMode(i, s)
		}
	}
}
func setMode(q M) M {
	lock.Lock()
	defer lock.Unlock()
	settings := map[string]string{}
	idx := -1
	for i, f := range definitions {
		if f.ID == str(q["id"]) {
			idx = i
		} else if f.Modes != defaults[i].Modes {
			settings[f.ID] = f.Modes
		}
	}
	check(idx >= 0, "未知字段")
	f := defaults[idx]
	s := str(q["modes"])
	if q["reset"] == true {
		s = f.Modes
	}
	check(validMode(s), "场景配置无效")
	if s != f.Modes {
		settings[f.ID] = s
	}
	b, _ := json.Marshal(settings)
	putFile(modePath, b)
	assignMode(idx, s)
	return M{"modes": s}
}
