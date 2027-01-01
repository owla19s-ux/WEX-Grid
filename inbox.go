package main

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

func inboxTools() []M {
	tools := []M{}
	for _, spec := range [][3]string{
		{"list_inbox", "读取 L00 暂存区。省略 project 查看授权范围，空字符串仅未归属。返回 entries 和 version。", ""},
		{"add_inbox", "快速记录一句 text。project 留空为未归属，kind 为 cell 或 block，可附 name 和 fields。", "text"},
		{"update_inbox", "修改暂存条目，project 为原归属。可传 text、name、kind、fields（整体替换）、to_project（空字符串取消归属）。", "project id revision"},
		{"delete_inbox", "删除一条暂存记录，传原归属和条目 revision。", "project id revision"},
		{"promote_inbox", "将已归属的暂存条目转为正式编码，传条目 revision、工程 project_revision、正式 code 和目标层 layer。", "project id revision project_revision code layer"},
	} {
		props := M{}
		for _, k := range strings.Fields(spec[2] + " project") {
			props[k] = M{"type": "string"}
		}
		if spec[0] == "add_inbox" || spec[0] == "update_inbox" {
			for _, k := range []string{"name", "text", "kind"} {
				props[k] = M{"type": "string"}
			}
			props["fields"] = M{"type": "object"}
			if spec[0] == "update_inbox" {
				props["to_project"] = M{"type": "string"}
			}
		}
		tools = append(tools, M{"name": spec[0], "description": spec[1], "inputSchema": M{"type": "object", "properties": props, "required": strings.Fields(spec[2])}})
	}
	return tools
}

func inboxProject(id string) {
	if id == "" {
		return
	}
	check(key.MatchString(id), "工程编号无效")
	info, e := os.Stat(projectFile(id))
	check(e == nil && info.Mode().IsRegular(), "所属工程不存在")
}

// Called under the project lock, including promotion, so two clients cannot consume the same revision.
func inbox(op string, a M, actor string) M {
	dir := filepath.Join(paths.Projects, ".wex-grid")
	file := filepath.Join(dir, "inbox.json")
	rows := []M{}
	b, e := os.ReadFile(file)
	if !os.IsNotExist(e) {
		d := json.NewDecoder(bytes.NewReader(b))
		d.UseNumber()
		check(e == nil && json.Valid(b) && d.Decode(&rows) == nil && rows != nil, "无法读取暂存区，已停止写入")
	}
	project := str(a["project"])
	_, filtered := a["project"]
	check(!filtered || isText(a["project"]), "工程编号无效")
	if op == "list_inbox" {
		out := []M{}
		for _, r := range rows {
			if !filtered || r["project"] == project {
				r["revision"] = rev(r)
				out = append(out, r)
			}
		}
		version := rev(out)
		if a["since"] == version {
			return M{"version": version}
		}
		return M{"entries": out, "version": version}
	}
	var row M
	i := -1
	if op == "add_inbox" {
		inboxProject(project)
		var raw [12]byte
		_, err := rand.Read(raw[:])
		check(err == nil, "无法生成暂存编码")
		row = M{"id": fmt.Sprintf("TMP-%X", raw), "project": project, "created": time.Now().UTC().Format(time.RFC3339Nano), "source": actor, "name": "", "kind": "cell"}
		rows = append([]M{row}, rows...)
	} else {
		i = slices.IndexFunc(rows, func(r M) bool { return filtered && r["project"] == project && r["id"] == a["id"] })
		check(i >= 0, "暂存记录已移动或不存在")
		row = rows[i]
		check(a["revision"] == rev(row), "暂存内容已变化，请刷新后重试")
	}
	result := M{"id": row["id"]}
	switch op {
	case "add_inbox", "update_inbox":
		for _, k := range []string{"name", "kind", "text"} {
			if v, ok := a[k]; ok {
				check(isText(v), "无效文本")
				row[k] = str(v)
			}
		}
		check(str(row["text"]) != "", "请写一句想法")
		check(row["kind"] == "cell" || row["kind"] == "block", "请选择格子或板块")
		if v, ok := a["fields"]; ok {
			row["fields"] = obj(v)
		}
		if v, ok := a["to_project"]; ok {
			check(op == "update_inbox" && isText(v), "归属无效")
			inboxProject(str(v))
			row["project"] = str(v)
		}
		result["revision"] = rev(row)
	case "delete_inbox", "promote_inbox":
		if op == "promote_inbox" {
			result = promoteIdea(row, a, actor)
		}
		rows = slices.Delete(rows, i, i+1)
	default:
		panic("未知暂存操作")
	}
	data, err := json.MarshalIndent(rows, "", "  ")
	check(err == nil && os.MkdirAll(dir, 0700) == nil, "无法保存暂存区")
	putFile(file, data)
	return result
}
func promoteIdea(row, a M, actor string) M {
	id := str(row["project"])
	check(id != "", "请先分配工程")
	p := read(id)
	check(p["revision"] == a["project_revision"], "工程已变化，请重新选择目标")
	code, layer := str(a["code"]), str(a["layer"])
	isBoard := row["kind"] == "block"
	check(layer != "" && (isBoard && block.MatchString(code) || !isBoard && cell.MatchString(code)), "正式编码或层级无效")
	item := M{}
	if fields, ok := row["fields"].(M); ok {
		for k, v := range fields {
			check(!slices.Contains([]string{"id", "name", "position", "inboxId", "blockLocks"}, k), "保留字段 "+k)
			item[k] = v
		}
	}
	item["id"] = code
	item["inboxId"] = row["id"]
	item["name"] = str(row["name"])
	field := "requirements"
	if isBoard {
		field = "description"
	}
	item[field] = strings.TrimSpace(str(row["text"]) + "\n" + str(item[field]))
	for _, k := range []string{"blocks", "cells"} {
		for _, v := range arr(p[k]) {
			check(obj(v)["inboxId"] != row["id"], "该条目已转入工程，请核对后清理暂存")
		}
	}
	layout, _ := p["layout"].(M)
	x, y := float64(30), float64(80)
	canvas := M{"layer": layer}
	if !isBoard {
		board := strings.TrimRight(code, "0123456789")
		canvas["board"] = board
		pos, _ := layout[board].(M)
		c, _ := pos["canvas"].(M)
		expected := str(c["layer"])
		if expected == "" {
			expected = "s1"
			if levels, ok := p["canvasLayers"].([]any); ok && len(levels) > 0 {
				expected = str(obj(levels[0])["id"])
			}
		}
		check(layer == expected, "目标板块不在该层级")
		if c["x"] != nil {
			var bx float64
			fmt.Sscan(fmt.Sprint(c["x"]), &bx)
			x = bx + 30
		}
	}
	for _, v := range layout {
		c, _ := obj(v)["canvas"].(M)
		if c["layer"] != layer {
			continue
		}
		var cy float64
		fmt.Sscan(fmt.Sprint(c["y"]), &cy)
		y = max(y, cy+180)
	}
	canvas["x"] = x
	canvas["y"] = y
	item["position"] = M{"x": x, "y": y, "canvas": canvas}
	return editStructure("add_by_code", id, M{"revision": a["project_revision"], "items": []any{item}}, actor)
}
