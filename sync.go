package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Protected by the project lock. Reuse unchanged entries for the polling fallback.
type summaryEntry struct {
	file           os.FileInfo
	name, revision string
}

var projectCache = map[string]summaryEntry{}
var savedSignal = make(chan struct{}, 1)

func projectIndex() []M {
	entries, err := os.ReadDir(paths.Projects)
	check(err == nil, "无法读取工程目录")
	next := map[string]summaryEntry{}
	result := []M{}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		path := filepath.Join(paths.Projects, entry.Name())
		id := strings.TrimSuffix(entry.Name(), ".json")
		info, e := entry.Info()
		if e != nil {
			continue
		}
		item, ok := projectCache[path]
		if !ok || item.file.Size() != info.Size() || !info.ModTime().Equal(item.file.ModTime()) {
			b, e := os.ReadFile(path)
			if e != nil {
				continue
			}
			var p struct{ Name string }
			json.Unmarshal(b, &p)
			item = summaryEntry{info, strings.TrimSpace(p.Name), fmt.Sprintf("%x", sha256.Sum256(b))}
		}
		next[path] = item
		result = append(result, M{"project": id, "name": item.name, "revision": item.revision})
	}
	projectCache = next
	return result
}
