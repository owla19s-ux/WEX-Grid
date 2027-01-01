package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func maintenanceProject(t *testing.T) string {
	prev := paths
	t.Cleanup(func() { paths = prev })
	paths.Projects = t.TempDir()
	return str(obj(run("save_project", M{"data": parsed(sample)}))["project"])
}
func rejected(t *testing.T, fn func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Fatal("should reject")
		}
	}()
	fn()
}
func TestHistoryLifecycle(t *testing.T) {
	id := maintenanceProject(t)
	list := func() []M { return history(M{"action": "list", "project": id})["items"].([]M) }
	original := read(id)
	initial := str(list()[0]["version"])
	run("save_project", M{"project": id, "data": read(id)})
	if len(list()) != 1 {
		t.Fatal("duplicate")
	}
	q := M{"project": id, "code": "AB002"}
	q["revision"] = obj(run("get_by_code", q))["revision"]
	q["changes"] = M{"name": "new title"}
	runAs("update_by_code", q, "远程 · key:Muse")
	if len(list()) != 2 || !strings.Contains(fmt.Sprint(list()[0]), "AB002 修改 name") || list()[0]["actor"] != "远程 · key:Muse" {
		t.Fatal(list())
	}
	restore := M{"project": id, "action": "restore", "version": initial, "revision": original["revision"]}
	rejected(t, func() { history(restore) })
	restore["revision"] = read(id)["revision"]
	history(restore)
	if read(id)["revision"] != original["revision"] {
		t.Fatal("restore failed")
	}
	history(M{"action": "retention", "keep": 2})
	data := read(id)
	data["name"] = "changed"
	run("save_project", M{"project": id, "data": data})
	if len(list()) != 2 {
		t.Fatal("retention")
	}
	os.Remove(projectFile(id))
	copy := M{"project": id, "action": "copy", "version": list()[1]["version"]}
	result := history(copy)
	if str(result["project"]) == id || !strings.Contains(str(read(str(result["project"]))["name"]), "恢复副本") {
		t.Fatal(result)
	}
	os.WriteFile(filepath.Join(archive(id), str(copy["version"])), []byte("{}"), 0600)
	rejected(t, func() { history(copy) })
}
func TestHistoryRespectsLocks(t *testing.T) {
	id := maintenanceProject(t)
	initial := versions(id)[0]
	p := read(id)
	obj(arr(p["blocks"])[0])["name"] = "locked"
	run("save_project", M{"project": id, "data": p})
	setBlockLock(M{"project": id, "code": "A", "kind": "content", "enabled": true, "revision": read(id)["revision"]})
	rejected(t, func() {
		history(M{"action": "restore", "version": initial, "project": id, "revision": read(id)["revision"]})
	})
	if obj(arr(read(id)["blocks"])[0])["name"] != "locked" {
		t.Fatal("lock bypass")
	}
}
func TestMaintenanceHealth(t *testing.T) {
	p := M{"blocks": []any{}, "cells": []any{
		M{"id": "X001", "file": "a/b.go", "dependencies": []any{"X002"}},
		M{"id": "X002", "file": "A\\B.go", "dependencies": []any{"X001", "X999"}},
		M{"id": "X003", "dependencies": []any{}},
	}}
	report := fmt.Sprint(inspectProject(p))
	for _, want := range []string{"路径重复", "循环依赖", "孤立格子", "失效依赖", "施工准备"} {
		if !strings.Contains(report, want) {
			t.Fatal(report)
		}
	}
}
