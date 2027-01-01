package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"time"
)

func ideaFile() string    { return filepath.Join(paths.Projects, ".wex-grid", "inbox.json") }
func ideaArchive() string { return filepath.Join(archiveRoot(), ".inbox") }
func decodeIdeas(b []byte) []M {
	var rows []M
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	check(json.Valid(b) && d.Decode(&rows) == nil && rows != nil, "暂存区 JSON 损坏，已停止写入")
	ids := map[string]bool{}
	for _, r := range rows {
		id := str(r["id"])
		check(id != "" && !ids[id] && isText(r["project"]) && str(r["text"]) != "", "暂存记录无效或重复")
		ids[id] = true
	}
	return rows
}
func readIdeas() ([]M, []byte) {
	b, e := os.ReadFile(ideaFile())
	if os.IsNotExist(e) {
		return []M{}, nil
	}
	check(e == nil, "无法读取暂存区")
	return decodeIdeas(b), b
}
func snapshotIdeas(b []byte) string {
	if len(b) == 0 {
		return ""
	}
	dir := ideaArchive()
	check(os.MkdirAll(dir, 0700) == nil, "无法创建暂存区备份目录")
	names := versionNames(dir)
	sum := digest(string(b))
	if len(names) > 0 && names[0][20:84] == sum {
		if prev, e := os.ReadFile(filepath.Join(dir, names[0])); e == nil && bytes.Equal(prev, b) {
			return ""
		}
	}
	path := filepath.Join(dir, fmt.Sprintf("%019d-%s.json", time.Now().UnixNano(), sum))
	putFile(path, b)
	return path
}
func saveIdeas(old []byte, rows []M) {
	data, e := json.MarshalIndent(rows, "", "  ")
	check(e == nil && os.MkdirAll(filepath.Dir(ideaFile()), 0700) == nil, "无法保存暂存区")
	snapshotIdeas(old)
	staged := snapshotIdeas(data)
	committed := false
	defer func() {
		if !committed && staged != "" {
			os.Remove(staged)
		}
	}()
	putFile(ideaFile(), data)
	committed = true
	dir := ideaArchive()
	limit := keepCount()
	for i, n := range versionNames(dir) {
		if i >= limit {
			os.Remove(filepath.Join(dir, n))
		}
	}
}

// The desktop pipe alone can read archives across project boundaries.
// Merge absent IDs only. Never replace an idea edited after a snapshot.
func ideaHistory(q M) M {
	lock.Lock()
	defer lock.Unlock()
	dir := ideaArchive()
	names := versionNames(dir)
	v := str(q["version"])
	if v == "" {
		list := []M{}
		for _, n := range names {
			ns, _ := strconv.ParseInt(n[:19], 10, 64)
			list = append(list, M{"version": n, "at": time.Unix(0, ns).Format(time.RFC3339Nano)})
		}
		return M{"versions": list, "root": dir}
	}
	check(slices.Contains(names, v), "备份不存在，请刷新")
	b, e := os.ReadFile(filepath.Join(dir, v))
	check(e == nil && digest(string(b)) == v[20:84], "暂存备份校验失败")
	recovered := decodeIdeas(b)
	if q["action"] != "restore" {
		return M{"entries": recovered}
	}
	rows, old := readIdeas()
	exists := map[string]bool{}
	for _, r := range rows {
		exists[str(r["id"])] = true
	}
	count := 0
	for _, r := range recovered {
		id := str(r["id"])
		if exists[id] || str(q["id"]) != "" && q["id"] != id {
			continue
		}
		rows = append(rows, r)
		count++
	}
	if count > 0 {
		saveIdeas(old, rows)
	}
	return M{"count": count}
}

// Upgrade older archives without making a damaged inbox prevent desktop startup.
func protectExistingIdeas() {
	defer func() {
		if r := recover(); r != nil {
			fmt.Fprintln(os.Stderr, "无法备份已有暂存区:", r)
		}
	}()
	_, b := readIdeas()
	snapshotIdeas(b)
}
