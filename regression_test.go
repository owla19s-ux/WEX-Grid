package main

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func wantRejected(t *testing.T, f func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Error("expected rejection")
		}
	}()
	f()
}
func TestDraftAndTask(t *testing.T) {
	old := paths
	defer func() { paths = old }()
	paths.Projects = t.TempDir()
	var p M
	json.Unmarshal(sample, &p)
	p["security"] = "keep"
	p["conflicts"] = "review"
	obj(arr(p["blocks"])[0])["prohibitions"] = "limits"
	c := obj(arr(p["cells"])[1])
	delete(c, "dependencies")
	c["acceptance"] = []any{" ", ""}
	saved := obj(run("save_project", M{"data": p}))
	if len(saved["warnings"].([]M)) == 0 {
		t.Fatal("missing warning")
	}
	args := M{"project": saved["project"], "code": "AB002"}
	for _, s := range append([]string{""}, catalog.Scenarios...) {
		args["scenario"] = s
		x := obj(run("export_task", args))
		r := obj(x["readiness"])
		if r["ready"] != false || strings.Join(r["missing"].([]string), ",") != "dependencies,acceptance" {
			t.Fatal(r)
		}
		if obj(x["project"])["security"] != "keep" || obj(x["project"])["conflicts"] != "review" || x["parents"].([]M)[0]["prohibitions"] != "limits" {
			t.Fatal(x)
		}
	}
	patch := func(changes M) {
		args["revision"] = obj(run("get_by_code", args))["revision"]
		args["changes"] = changes
		run("update_by_code", args)
	}
	patch(M{"dependencies": nil, "acceptance": "checked"})
	if obj(obj(run("export_task", args))["readiness"])["ready"] != false {
		t.Fatal("null treated as confirmed")
	}
	patch(M{"dependencies": []any{}})
	if obj(obj(run("export_task", args))["readiness"])["ready"] != true {
		t.Fatal("explicit empty list rejected")
	}
	patch(M{"dependencies": []any{"BA001"}, "links": M{"BA001": M{"target": "rain"}}})
	patch(M{"dependencies": []any{}})
	delete(args, "scenario")
	if len(obj(obj(obj(run("get_by_code", args))["data"])["links"])) != 0 {
		t.Fatal("stale link")
	}
	wantRejected(t, func() { patch(M{"links": M{"BA001": M{"target": "rain"}}}) })
}
func TestLongInteger(t *testing.T) {
	old := paths
	defer func() { paths = old }()
	paths.Projects = t.TempDir()
	post := func(path, body string) M {
		r := httptest.NewRequest("POST", "http://127.0.0.1:8765/api/"+path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		serve(w, r)
		if w.Code != 200 {
			t.Fatal(w.Body.String())
		}
		var x M
		json.Unmarshal(w.Body.Bytes(), &x)
		return x
	}
	raw := strings.Replace(string(sample), "{", `{"externalID":9007199254740993,`, 1)
	id := str(post("save_project", `{"data":`+raw+`}`)["project"])
	r := obj(run("get_by_code", M{"project": id, "code": "AB002"}))
	run("update_by_code", M{"project": id, "code": "AB002", "revision": r["revision"], "changes": M{"name": "new"}})
	if read(id)["externalID"] != json.Number("9007199254740993") {
		t.Fatal("integer changed")
	}
}
func TestSeparateFolders(t *testing.T) {
	wd, _ := os.Getwd()
	prev, old := paths, install
	defer func() { os.Chdir(wd); paths = prev; install = old }()
	root := t.TempDir()
	app := filepath.Join(root, "app")
	t.Setenv("HOME", root)
	t.Setenv("USERPROFILE", root)
	os.MkdirAll(filepath.Join(app, "Projects"), 0700)
	if err := os.Chdir(app); err != nil {
		t.Fatal(err)
	}
	writeNew("Projects/old.json", sample)
	initPaths()
	if _, err := os.Stat(projectFile("old")); err != nil {
		t.Fatal(err)
	}
	next := filepath.Join(root, "workspace")
	wantRejected(t, func() { prepare(folders{"", next, filepath.Join(next, "child")}) })
	wantRejected(t, func() { prepare(folders{"", app, next}) })
	localFiles("folders", M{"action": "save", "projects": next, "exports": filepath.Join(root, "delivery")})
	initPaths()
	if paths.Projects != resolveDir(next) {
		t.Fatal("settings not restored")
	}
	q := M{"files": M{"sample.json": M{"id": "A001"}}, "group": "example", "scenario": "测试验收"}
	a := str(obj(localFiles("write_export", q))["path"])
	b := str(obj(localFiles("write_export", q))["path"])
	if a == b || !inside(paths.Exports, a) || inside(paths.Projects, a) {
		t.Fatal("overlap")
	}
	if _, err := os.Stat(filepath.Join(a, "sample.json")); err != nil {
		t.Fatal(err)
	}
	q["files"] = M{"../bad.json": M{}}
	wantRejected(t, func() { localFiles("write_export", q) })
}
