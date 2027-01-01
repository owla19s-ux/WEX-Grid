package main

import "testing"

func TestInboxFlow(t *testing.T) {
	id := maintenanceProject(t)
	original := read(id)["revision"]
	add := obj(run("add_inbox", M{"text": "一句话", "fields": M{"file": "src/a.ts"}}))
	entries := func(scope string) []M { return obj(scopedRun("list_inbox", M{}, "Muse", scope))["entries"].([]M) }
	if len(entries(id)) != 0 || len(entries("")) != 1 {
		t.Fatal("visibility")
	}
	q := M{"id": add["id"], "revision": add["revision"], "project": "", "to_project": id}
	rejected(t, func() { scopedRun("update_inbox", q, "Muse", id) })
	run("update_inbox", q)
	row := entries(id)[0]
	if row["id"] != add["id"] || read(id)["revision"] != original {
		t.Fatal("identity or project changed")
	}
	q = M{"id": row["id"], "project": id, "revision": row["revision"], "to_project": ""}
	rejected(t, func() { scopedRun("update_inbox", q, "Muse", id) })
	q = M{"id": row["id"], "project": id, "revision": row["revision"], "code": "A999", "layer": "s1", "project_revision": "stale"}
	rejected(t, func() { run("promote_inbox", q) })
	q["project_revision"] = original
	if len(entries(id)) != 1 {
		t.Fatal("idea lost")
	}
	run("promote_inbox", q)
	item := obj(run("get_project", M{"project": id, "code": "A999"}))
	if len(entries("")) != 0 || item["file"] != "src/a.ts" || item["requirements"] != "一句话" {
		t.Fatal(item)
	}
	rejected(t, func() { run("promote_inbox", q) })
}

func TestInboxLockAndRevision(t *testing.T) {
	id := maintenanceProject(t)
	entry := obj(scopedRun("add_inbox", M{"project": id, "text": "待整理", "kind": "block"}, "Muse", id))
	q := M{"project": id, "id": entry["id"], "revision": entry["revision"], "text": "更新"}
	r := obj(run("update_inbox", q))
	rejected(t, func() { run("delete_inbox", q) })
	setBlockLock(M{"project": id, "code": "A", "revision": read(id)["revision"], "kind": "structure", "enabled": true})
	q = M{"project": id, "id": entry["id"], "revision": r["revision"], "code": "AZ", "layer": "s1", "project_revision": read(id)["revision"]}
	rejected(t, func() { run("promote_inbox", q) })
	q["code"] = "Z"
	run("promote_inbox", q)
	if obj(run("get_project", M{"project": id, "code": "Z"}))["description"] != "更新" {
		t.Fatal("block text")
	}
	if !readable("list_inbox") || readable("add_inbox") || readable("promote_inbox") {
		t.Fatal("permissions")
	}
}
