package main

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

func TestCodeExchange(t *testing.T) {
	wd, _ := os.Getwd()
	defer os.Chdir(wd)
	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	os.Mkdir("Projects", 0700)
	var p M
	if err := json.Unmarshal(sample, &p); err != nil {
		t.Fatal(err)
	}
	p["custom"] = M{"note": "preserve"}
	id := obj(run("save_project", M{"data": p}))["project"]
	call := func(op, code string, a M) M { a["project"] = id; a["code"] = code; return obj(run(op, a)) }
	get := func(code string) any { return call("get_by_code", code, M{})["revision"] }
	one, two := get("AB002"), get("BA001")
	call("update_by_code", "AB002", M{"revision": one, "changes": M{"description": "updated"}})
	call("update_by_code", "BA001", M{"revision": two, "changes": M{"notes": "other"}})
	reject := func(a M) {
		defer func() {
			if recover() == nil {
				t.Fatal("expected conflict")
			}
		}()
		call("update_by_code", "AB002", a)
	}
	reject(M{"revision": one, "changes": M{"description": "stale"}})
	reject(M{"revision": get("AB002"), "changes": M{"dependencies": []any{"Z999"}}})
	call("set_constraints", "", M{"revision": call("list_constraints", "", M{})["revision"], "constraints": []any{M{"id": "R1", "targets": []any{"A"}, "content": "limit"}}})
	task := call("export_task", "AB002", M{})
	if len(arr(task["constraints"])) != 1 || len(task["dependencies"].([]M)) != 2 || obj(task["main"])["description"] != "updated" {
		t.Fatal(task)
	}
	if len(arr(call("get_block", "A", M{})["cells"])) != 2 {
		t.Fatal("subtree")
	}
	stored := read(str(id))
	for _, k := range []string{"custom", "layout"} {
		if !reflect.DeepEqual(stored[k], p[k]) {
			t.Fatal(k)
		}
	}
}
