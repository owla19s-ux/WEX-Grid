package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestBlockLocks(t *testing.T) {
	old := paths
	defer func() { paths = old }()
	paths.Projects = t.TempDir()
	if err := os.WriteFile(projectFile("locked"), sample, 0600); err != nil {
		t.Fatal(err)
	}
	const id = "locked"
	toggle := func(code, kind string, on bool) {
		setBlockLock(M{"project": id, "code": code, "kind": kind, "enabled": on, "revision": read(id)["revision"]})
	}
	deny := func(fn func()) {
		t.Helper()
		prior := read(id)["revision"]
		defer func() {
			if x := recover(); x == nil {
				t.Fatal("unexpectedly allowed locked write")
			}
			if read(id)["revision"] != prior {
				t.Fatal("partial write")
			}
		}()
		fn()
	}
	edit := func(code string, changes M) {
		q := M{"project": id, "code": code}
		q["revision"] = obj(run("get_by_code", q))["revision"]
		q["changes"] = changes
		run("update_by_code", q)
	}
	whole := func(f func(M)) { p := read(id); f(p); run("save_project", M{"project": id, "data": p}) }
	toggle("A", "structure", true)
	for _, op := range []string{"get_project", "get_by_code", "get_design", "get_block", "export_task"} {
		code := "AB002"
		if op == "get_block" {
			code = "AB"
		}
		row := obj(run(op, M{"project": id, "code": code}))
		if obj(obj(row["blockLocks"])["A"])["structure"] != true {
			t.Fatal(op)
		}
	}
	deny(func() { run("set_block_lock", M{"project": id, "code": "A", "enabled": false}) })
	deny(func() { whole(func(p M) { p["blockLocks"] = M{} }) })
	deny(func() {
		whole(func(p M) {
			delete(p, "blockLocks")
			p["cells"] = append(arr(p["cells"]), M{"id": "AB999", "name": "new"})
		})
	})
	deny(func() { whole(func(p M) { p["layout"] = M{"AB002": M{"x": 1, "y": 1}} }) })
	deny(func() { edit("BA001", M{"dependencies": []any{"A001"}}) })
	deny(func() { edit("A001", M{"dependencies": []any{"BA001"}}) })
	edit("AB002", M{"requirements": "content allowed"})
	toggle("A", "content", true)
	deny(func() { edit("AB002", M{"requirements": "illegal"}) })
	deny(func() { whole(func(p M) { obj(arr(p["blocks"])[1])["name"] = "changed" }) })
	deny(func() {
		run("set_constraints", M{"project": id, "constraints": []any{M{"id": "R1", "targets": []any{"A"}, "content": "test"}}, "revision": rev(rules(read(id)))})
	})
	edit("BA001", M{"description": "outside"})
	toggle("AB", "content", true)
	toggle("A", "content", false)
	deny(func() { edit("AB002", M{"name": "child still locked"}) })
	toggle("AB", "content", false)
	toggle("A", "structure", false)
	edit("AB002", M{"name": "unlocked"})
	b, _ := json.Marshal(read(id))
	if !strings.Contains(string(b), "unlocked") {
		t.Fatal("unlock")
	}
}
