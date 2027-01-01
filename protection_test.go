package main

import (
	"bytes"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestToolDocumentation(t *testing.T) {
	data, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatal(err)
	}
	tools := obj(mcp(M{"method": "tools/list"}, "test"))["tools"].([]M)
	table := map[string]bool{}
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "| `") {
			table[strings.Split(line, "`")[1]] = true
		}
	}
	if len(table) != len(tools) {
		t.Fatalf("README %d tools/list %d", len(table), len(tools))
	}
	for _, tool := range tools {
		if !table[str(tool["name"])] {
			t.Error(tool["name"])
		}
	}
}

func TestInboxRecovery(t *testing.T) {
	maintenanceProject(t)
	paths.Backups = t.TempDir()
	first := obj(run("add_inbox", M{"text": "old"}))
	obj(run("add_inbox", M{"text": "missing"}))
	v := versionNames(ideaArchive())[0]
	run("update_inbox", M{"project": "", "id": first["id"], "revision": first["revision"], "text": "new"})
	rows, _ := readIdeas()
	run("delete_inbox", M{"project": "", "id": rows[0]["id"], "revision": rev(rows[0])})
	restore := M{"action": "restore", "version": v}
	if ideaHistory(restore)["count"] != 1 || ideaHistory(restore)["count"] != 0 {
		t.Fatal("restore must be idempotent")
	}
	rows, _ = readIdeas()
	if rows[0]["text"] != "new" || rows[1]["text"] != "missing" {
		t.Fatal(rows)
	}
	if err := os.Remove(ideaFile()); err != nil {
		t.Fatal(err)
	}
	if ideaHistory(restore)["count"] != 2 {
		t.Fatal("missing file")
	}
	if err := os.WriteFile(filepath.Join(ideaArchive(), v), []byte("[]"), 0600); err != nil {
		t.Fatal(err)
	}
	rejected(t, func() { ideaHistory(restore) })
	rejected(t, func() { ideaHistory(M{"version": "../anything"}) })
	rejected(t, func() { run("inbox_history", M{}) })
}

func TestInboxRetentionAndFailure(t *testing.T) {
	maintenanceProject(t)
	paths.Backups = t.TempDir()
	history(M{"action": "retention", "keep": 2})
	for i := 0; i < 4; i++ {
		run("add_inbox", M{"text": fmt.Sprint(i)})
	}
	if len(versionNames(ideaArchive())) != 2 {
		t.Fatal("retention")
	}
	_, before := readIdeas()
	paths.Backups = ideaFile()
	rejected(t, func() { run("add_inbox", M{"text": "fail"}) })
	_, after := readIdeas()
	if !bytes.Equal(after, before) {
		t.Fatal("lost inbox")
	}
}

func TestPersistentActivity(t *testing.T) {
	activity.Lock()
	old, file := activity.calls, activity.file
	activity.Unlock()
	defer func() { activity.Lock(); activity.calls, activity.file = old, file; activity.Unlock() }()
	path := filepath.Join(t.TempDir(), "activity.json")
	loadCalls(path)
	r := httptest.NewRequest("POST", "/api/get_project", nil)
	r.Header.Set("Authorization", "Bearer never-log")
	recordCall(r, "HTTP", "get_project", M{"project": "demo", "secret": "never-log"}, false)
	loadCalls(path)
	b, e := os.ReadFile(path)
	if e != nil || bytes.Contains(b, []byte("never-log")) || len(recentCalls()) != 1 {
		t.Fatal("persistence or privacy")
	}
	activity.Lock()
	activity.calls = make([]M, callLimit)
	activity.Unlock()
	recordCall(r, "HTTP", "get_block", M{}, false)
	loadCalls(path)
	if len(recentCalls()) != callLimit || recentCalls()[0]["tool"] != "get_block" {
		t.Fatal("limit")
	}
}

func TestIndependentFilesAreAdvisory(t *testing.T) {
	row := M{"id": "A001", "file": "a.go", "requirements": "function", "dependencies": []any{}, "acceptance": "check"}
	result := inspectProject(M{"blocks": []any{M{"id": "A"}}, "cells": []any{row}})
	if len(result["issues"].([]M)) != 0 || len(result["notices"].([]M)) != 1 {
		t.Fatal(result)
	}
}
