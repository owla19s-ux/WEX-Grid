package main

import (
	"encoding/json"
	"strings"
)

func deps(t M) []any {
	if t["dependencies"] == nil {
		return nil
	}
	return arr(t["dependencies"])
}

func content(v any) bool {
	switch x := v.(type) {
	case string:
		return strings.TrimSpace(x) != ""
	case []any:
		for _, item := range x {
			if content(item) {
				return true
			}
		}
	case M:
		for _, item := range x {
			if content(item) {
				return true
			}
		}
	}
	return false
}

func relativeFile(file string) bool {
	file = strings.ReplaceAll(file, "\\", "/")
	if strings.Contains(file, ":") {
		return false
	}
	for _, s := range strings.Split(file, "/") {
		if s == "" || s == "." || s == ".." {
			return false
		}
	}
	return true
}

// Structural validity (unique codes and existing dependency targets) is checked by valid.
func readiness(t M) M {
	missing := []string{}
	for _, k := range []string{"id", "file", "requirements", "dependencies", "acceptance"} {
		ok := content(t[k])
		switch k {
		case "id":
			ok = cell.MatchString(str(t[k]))
		case "file":
			ok = relativeFile(str(t[k]))
		case "dependencies":
			_, ok = t[k].([]any)
		}
		if !ok {
			missing = append(missing, k)
		}
	}
	msg := "五项信息已齐全"
	if len(missing) > 0 {
		msg = "尚未达到施工准备要求"
	}
	return M{"ready": len(missing) == 0, "completed": 5 - len(missing), "required": 5, "missing": missing, "message": msg}
}

func warnings(p M) []M {
	out := []M{}
	for _, v := range arr(p["cells"]) {
		t := obj(v)
		r := readiness(t)
		if r["ready"] == false {
			out = append(out, M{"code": t["id"], "missing": r["missing"]})
		}
	}
	return out
}

func coordinate(v any) bool {
	switch x := v.(type) {
	case float64:
		return true
	case json.Number:
		_, err := x.Float64()
		return err == nil
	}
	return false
}

// Versions before the dependency fix could leave obsolete link entries on disk.
func trimLinks(t M) {
	links, ok := t["links"].(M)
	if !ok {
		return
	}
	keep := map[string]bool{}
	for _, d := range deps(t) {
		keep[str(d)] = true
	}
	for k := range links {
		if !keep[k] {
			delete(links, k)
		}
	}
}
