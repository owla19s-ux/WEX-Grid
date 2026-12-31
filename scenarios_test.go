package main

import (
	"encoding/json"
	"os"
	"testing"
)

func TestFieldDirectory(t *testing.T) {
	if len(definitions) != 150 || len(catalog.Scenarios) != 5 {
		t.Fatal("incomplete catalog")
	}
	ids := map[string]bool{}
	keys := map[string]bool{}
	for _, f := range definitions {
		if ids[f.ID] || len([]rune(f.Modes)) != 5 {
			t.Fatal(f.ID)
		}
		ids[f.ID] = true
		for _, owner := range f.Owners {
			k := owner + "." + f.Key
			if keys[k] {
				t.Fatal("ambiguous", k)
			}
			keys[k] = true
		}
	}
	if obj(run("get_field_definition", M{"id": "F04-03"}))["key"] != "requirements" {
		t.Fatal("missing definition")
	}
}
func TestScenarioUpdates(t *testing.T) {
	wd, _ := os.Getwd()
	defer os.Chdir(wd)
	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	os.Mkdir("Projects", 0700)
	var p M
	json.Unmarshal(sample, &p)
	a := obj(arr(p["cells"])[1])
	delete(a, "file")
	a["evidence"] = "history"
	a["task"] = M{"reason": "preserve", "goal": "goal"}
	a["links"] = M{"A001": M{"target": "x", "direction": "y"}}
	a["triggers"] = "start"
	a["conflicts"] = "pending"
	p["constraints"] = []any{M{"id": "R1", "targets": []any{"A"}, "content": "limit"}}
	id := obj(run("save_project", M{"data": p}))["project"]
	args := M{"project": id, "scenario": "需求设计", "code": "AB002"}
	got := obj(run("get_by_code", args))
	data := obj(got["data"])
	if data["instructions"] != nil || data["requirements"] == nil || data["triggers"] != nil || data["conflicts"] == nil || len(arr(obj(got["context"])["constraints"])) != 1 {
		t.Fatal(got)
	}
	args["include_optional"] = true
	if obj(obj(run("get_by_code", args))["data"])["triggers"] == nil {
		t.Fatal("optional")
	}
	args["fields"] = []any{"F04-03"}
	data = obj(obj(run("get_by_code", args))["data"])
	if data["requirements"] == nil || data["triggers"] != nil {
		t.Fatal(data)
	}
	run("update_by_code", M{"project": id, "code": "AB002", "revision": got["revision"], "changes": M{"requirements": "updated", "task": M{"goal": "new"}, "links": M{"A001": M{"direction": "new"}}}})
	saved := obj(obj(run("get_by_code", M{"project": id, "code": "AB002"}))["data"])
	if saved["evidence"] != "history" || obj(saved["task"])["reason"] != "preserve" || obj(obj(saved["links"])["A001"])["target"] != "x" {
		t.Fatal(saved)
	}
	reduced := obj(run("get_project", M{"project": id, "scenario": "编写代码"}))
	if reduced["revision"] != nil || reduced["projection"] != true {
		t.Fatal("unsafe projection")
	}
	defer func() {
		if recover() == nil {
			t.Fatal("allowed overwrite")
		}
	}()
	run("save_project", M{"data": reduced})
}
