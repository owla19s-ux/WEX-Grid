package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

func archiveRoot() string {
	if paths.Backups != "" {
		return paths.Backups
	}
	return filepath.Join(paths.Projects, ".wex-grid", "Backups")
}
func archive(id string) string {
	check(key.MatchString(id), "工程编号无效")
	return filepath.Join(archiveRoot(), id)
}
func keepCount() int {
	b, _ := os.ReadFile(filepath.Join(archiveRoot(), "keep"))
	n, _ := strconv.Atoi(string(b))
	if n < 2 || n > 500 {
		return 30
	}
	return n
}
func versions(id string) []string {
	return versionNames(archive(id))
}
func versionNames(dir string) []string {
	files, err := os.ReadDir(dir)
	check(err == nil || os.IsNotExist(err), "无法读取备份目录")
	var names []string
	for _, f := range files {
		n := f.Name()
		if !f.IsDir() && strings.HasSuffix(n, ".json") && len(n) == 89 && strings.Trim(n[:19], "0123456789") == "" && n[19] == '-' && strings.Trim(n[20:84], "0123456789abcdef") == "" {
			names = append(names, n)
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(names)))
	return names
}
func parsed(b []byte) M {
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	var data M
	check(json.Valid(b) && d.Decode(&data) == nil && data != nil, "备份 JSON 无效")
	return data
}
func fieldsForLog(p M) map[string]M {
	rows := map[string]M{"工程": {}}
	for k, v := range p {
		switch k {
		case "blocks", "cells":
			for _, t := range arr(v) {
				r := obj(t)
				rows[str(r["id"])] = r
			}
		case "layout", "blockLocks":
			for code, value := range obj(v) {
				rows[code+" · "+k] = M{k: value}
			}
		case "revision":
		default:
			rows["工程"][k] = v
		}
	}
	return rows
}
func changes(old, new M) []string {
	left, right := fieldsForLog(old), fieldsForLog(new)
	var lines []string
	for id, a := range left {
		b, ok := right[id]
		if !ok {
			lines = append(lines, id+" 删除")
			continue
		}
		names := []string{}
		for k, v := range a {
			if other, ok := b[k]; !ok || rev(v) != rev(other) {
				names = append(names, k)
			}
		}
		for k := range b {
			if _, ok := a[k]; !ok {
				names = append(names, k)
			}
		}
		sort.Strings(names)
		if len(names) > 0 {
			lines = append(lines, id+" 修改 "+strings.Join(names, "、"))
		}
	}
	for id := range right {
		if left[id] == nil {
			lines = append(lines, id+" 新增")
		}
	}
	sort.Strings(lines)
	return lines
}
func putFile(path string, b []byte) {
	f, e := os.CreateTemp(filepath.Dir(path), ".part-")
	check(e == nil, "无法创建备份文件，请检查权限和磁盘空间")
	defer os.Remove(f.Name())
	_, e = f.Write(b)
	if e == nil {
		e = f.Sync()
	}
	closed := f.Close()
	check(e == nil && closed == nil && os.Rename(f.Name(), path) == nil, "备份写入失败，未覆盖工程")
}
func snapshotFile(id string, b []byte, actor string, delta []string) string {
	dir := archive(id)
	check(os.MkdirAll(dir, 0700) == nil, "无法创建备份目录")
	now := time.Now()
	name := fmt.Sprintf("%019d-%x.json", now.UnixNano(), sha256.Sum256(b))
	meta, _ := json.Marshal(M{"at": now.Format(time.RFC3339), "actor": actor, "changes": delta})
	path := filepath.Join(dir, name)
	putFile(path+".meta", meta)
	putFile(path, b)
	return path
}

// Stage the recoverable version before replacing the live project.
func prepareHistory(id string, b []byte, actor string) string {
	old, err := os.ReadFile(projectFile(id))
	check(err == nil || os.IsNotExist(err), "不能读取旧工程，已取消覆盖")
	names := versions(id)
	var previous M
	if err == nil {
		previous = parsed(old)
		if len(names) == 0 || names[0][20:84] != fmt.Sprintf("%x", sha256.Sum256(old)) {
			snapshotFile(id, old, "原有版本", nil)
		}
		if bytes.Equal(old, b) {
			return ""
		}
	}
	return snapshotFile(id, b, actor, changes(previous, parsed(b)))
}
func pruneHistory(id string) {
	names := versions(id)
	limit := keepCount()
	for i, name := range names {
		if i < limit {
			continue
		}
		path := filepath.Join(archive(id), name)
		if os.Remove(path) == nil {
			os.Remove(path + ".meta")
		}
	}
}
func history(q M) M {
	lock.Lock()
	defer lock.Unlock()
	id, action := str(q["project"]), str(q["action"])
	root := archiveRoot()
	if action == "retention" {
		n, e := strconv.Atoi(fmt.Sprint(q["keep"]))
		check(e == nil && n >= 2 && n <= 500, "每个工程保留 2–500 份")
		check(os.MkdirAll(root, 0700) == nil, "无法创建备份目录")
		putFile(filepath.Join(archiveRoot(), "keep"), []byte(strconv.Itoa(n)))
	}
	dirs, e := os.ReadDir(root)
	check(e == nil || os.IsNotExist(e), "无法读取备份目录")
	ids := []string{}
	for _, d := range dirs {
		if d.IsDir() && key.MatchString(d.Name()) {
			ids = append(ids, d.Name())
		}
	}
	result := M{"projects": ids, "keep": keepCount(), "root": root}
	if id == "" {
		return result
	}
	items := []M{}
	for _, n := range versions(id) {
		path := filepath.Join(archive(id), n)
		if n == str(q["version"]) && (action == "copy" || action == "restore" || action == "preview") {
			b, e := os.ReadFile(path)
			check(e == nil && fmt.Sprintf("%x", sha256.Sum256(b)) == n[20:84], "备份缺失或校验失败")
			data := parsed(b)
			valid(data)
			if action == "preview" {
				return M{"data": data}
			}
			if action == "copy" {
				id = fmt.Sprintf("p%d", time.Now().UnixNano())
				data["name"] = str(data["name"]) + " · 恢复副本"
			} else {
				old := read(id)
				check(old["revision"] == q["revision"], "工程已变更，请重新读取或恢复为副本")
				delete(data, "blockLocks")
				enforceLocks(old, data)
			}
			return save(id, data, "桌面恢复")
		}
		meta := M{}
		raw, _ := os.ReadFile(path + ".meta")
		if json.Unmarshal(raw, &meta) != nil || meta == nil {
			meta = M{}
		}
		meta["version"] = n
		items = append(items, meta)
	}
	check(action == "list" || action == "retention", "版本不存在或已过期")
	result["items"] = items
	return result
}
