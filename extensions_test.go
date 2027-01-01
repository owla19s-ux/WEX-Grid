package main

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPartialEdits(t *testing.T) {
	id := maintenanceProject(t)
	edit := func(op string, q M) M {
		q["project"] = id
		q["revision"] = read(id)["revision"]
		return obj(run(op, q))
	}
	edit("add_by_code", M{"items": []any{M{"id": "Z"}, M{"id": "Z001"}, M{"id": "Z002", "dependencies": []any{"Z001"}}}})
	before := read(id)["revision"]
	rejected(t, func() { edit("delete_by_code", M{"code": "Z001"}) })
	rejected(t, func() { edit("add_by_code", M{"items": []any{M{"id": "Z003"}, M{"id": "Z001"}}}) })
	if read(id)["revision"] != before {
		t.Fatal("partial write")
	}
	edit("move_by_code", M{"code": "Z", "target": "Y"})
	rejected(t, func() { run("delete_by_code", M{"project": id, "code": "Y002", "revision": before}) })
	edit("delete_by_code", M{"code": "Y002"})
	setBlockLock(M{"project": id, "code": "Y", "revision": read(id)["revision"], "kind": "structure", "enabled": true})
	rejected(t, func() { edit("delete_by_code", M{"code": "Y001"}) })
}
func TestScope(t *testing.T) {
	id := maintenanceProject(t)
	other := str(obj(run("save_project", M{"data": parsed(sample)}))["project"])
	call := func(path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		dispatchScoped(w, r, true, false, "Muse", id)
		return w
	}
	for _, op := range []string{"project_index", "list_projects"} {
		b := call("/api/"+op, "{}").Body.String()
		if strings.Contains(b, other) || !strings.Contains(b, id) {
			t.Fatal(b)
		}
	}
	if call("/api/get_project", `{"project":"`+other+`"}`).Code != 403 || call("/api/save_project", "{}").Code != 403 {
		t.Fatal("scope")
	}
	b := call("/mcp", `{"id":1,"method":"tools/call","params":{"name":"get_project","arguments":{"project":"`+other+`"}}}`).Body.String()
	if !strings.Contains(b, "未授权") {
		t.Fatal(b)
	}
}
func TestModesAndBackup(t *testing.T) {
	wd, _ := os.Getwd()
	defer os.Chdir(wd)
	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	f := defaults[0]
	defer assignMode(0, f.Modes)
	setMode(M{"id": f.ID, "modes": "—△●△—"})
	assignMode(0, f.Modes)
	loadModes()
	if definitions[0].Modes != "—△●△—" {
		t.Fatal("modes")
	}
	rejected(t, func() { setMode(M{"id": f.ID, "modes": "xxxx1"}) })
	setMode(M{"id": f.ID, "reset": true})
	if definitions[0].Modes != f.Modes {
		t.Fatal("reset")
	}
	id := maintenanceProject(t)
	paths.Backups = t.TempDir()
	p := read(id)
	p["name"] = "changed"
	run("save_project", M{"project": id, "data": p})
	if len(versions(id)) != 2 || archive(id) != filepath.Join(paths.Backups, id) {
		t.Fatal("custom backup")
	}
	rejected(t, func() { prepare(folders{filepath.Join(paths.Projects, "child"), paths.Projects, t.TempDir()}) })
}
