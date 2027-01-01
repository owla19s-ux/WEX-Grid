package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

type folders struct {
	Backups  string `json:"backups"`
	Projects string `json:"projects"`
	Exports  string `json:"exports"`
}

var paths = folders{"", "Projects", "Exports"}
var install string

const configFile = "wex-folders.json"

func projectFile(id string) string { return filepath.Join(paths.Projects, id+".json") }
func inside(base, path string) bool {
	rel, err := filepath.Rel(base, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator))
}
func resolveDir(path string) string {
	check(filepath.IsAbs(path), "请输入绝对路径")
	check(os.MkdirAll(path, 0700) == nil, "无法创建目录 "+path)
	full, err := filepath.EvalSymlinks(filepath.Clean(path))
	check(err == nil, "目录不可用 "+path)
	return full
}
func prepare(d folders) folders {
	d.Projects = resolveDir(d.Projects)
	d.Exports = resolveDir(d.Exports)
	all := []string{install, d.Projects, d.Exports}
	if d.Backups != "" {
		d.Backups = resolveDir(d.Backups)
		all = append(all, d.Backups)
	}
	for i, x := range all {
		for _, y := range all[:i] {
			check(!inside(x, y) && !inside(y, x), "安装、工程、备份及输出目录不能相同或互相包含")
		}
	}
	return d
}
func initPaths() {
	wd, err := os.Getwd()
	check(err == nil, "无法定位安装目录")
	install = resolveDir(wd)
	home, err := os.UserHomeDir()
	check(err == nil, "无法读取用户目录")
	base := filepath.Join(home, "WEX-Grid-Data")
	paths = folders{filepath.Join(base, "Backups"), filepath.Join(base, "Projects"), filepath.Join(base, "Exports")}
	configured := false
	if b, err := os.ReadFile(configFile); err == nil {
		configured = true
		check(json.Unmarshal(b, &paths) == nil, "目录配置错误")
	} else {
		check(os.IsNotExist(err), "无法读取目录配置")
	}
	_, err = os.Stat(paths.Projects)
	fresh := os.IsNotExist(err)
	paths = prepare(paths)
	loadModes()
	protectExistingIdeas()
	loadCalls(filepath.Join(paths.Projects, ".wex-grid", "activity.json"))
	if fresh && !configured {
		// Upgrade by copying only into a newly created directory. Never move originals.
		copied := false
		if entries, e := os.ReadDir("Projects"); e == nil {
			for _, f := range entries {
				if !f.Type().IsRegular() || !strings.HasSuffix(f.Name(), ".json") {
					continue
				}
				data, e := os.ReadFile(filepath.Join("Projects", f.Name()))
				check(e == nil, "无法读取旧工程")
				writeNew(filepath.Join(paths.Projects, f.Name()), data)
				copied = true
			}
		}
		if !copied {
			writeNew(projectFile("demo"), sample)
		}
	}
}
func writeNew(path string, data []byte) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
	check(err == nil, "文件已存在或无法创建")
	_, err = f.Write(data)
	closed := f.Close()
	if err != nil || closed != nil {
		os.Remove(path)
		panic("写入失败")
	}
}
func localFiles(op string, q M) any {
	if op == "write_export" {
		lock.Lock()
		defer lock.Unlock()
		files := obj(q["files"])
		check(len(files) > 0, "请提供输出内容")
		for name := range files {
			check(filepath.IsLocal(name) && filepath.Base(name) == name && strings.HasSuffix(name, ".json") && !strings.ContainsAny(name, "/\\:*?\"<>|"), "无效输出名称")
		}
		group := str(q["group"])
		if group != "" {
			check(filepath.IsLocal(group) && filepath.Base(group) == group && !strings.ContainsAny(group, "/\\:*?\"<>|"), "工程名无效")
		} else {
			group = "工程"
		}
		scenario := str(q["scenario"])
		allowed := scenario == "暂存区" || scenario == "健康检查" || scenario == "原始数据" || scenario == "全部字段"
		for _, s := range catalog.Scenarios {
			if s == scenario {
				allowed = true
			}
		}
		check(allowed, "无效场景")
		base := filepath.Join(paths.Exports, group, scenario)
		check(inside(paths.Exports, resolveDir(base)), "输出目录越界")
		folder, err := os.MkdirTemp(base, time.Now().Format("20060102-150405-"))
		check(err == nil, "无法创建输出目录")
		done := false
		defer func() {
			if !done {
				os.RemoveAll(folder)
			}
		}()
		for name, v := range files {
			data, err := json.MarshalIndent(v, "", "  ")
			check(err == nil, "导出编码错误")
			writeNew(filepath.Join(folder, name), data)
		}
		done = true
		return M{"path": folder, "count": len(files)}
	}
	if q["action"] == "pick" {
		return M{"path": pickDirectory()}
	}
	lock.Lock()
	defer lock.Unlock()
	if q["action"] == "open" {
		path := map[string]string{"install": install, "projects": paths.Projects, "backups": paths.Backups, "exports": paths.Exports}[str(q["folder"])]
		check(path != "", "请选择已生效的目录")
		openDirectory(path)
		return M{"opened": true}
	}
	next := paths
	if q["action"] == "save" {
		if b, ok := q["backups"]; ok {
			next.Backups = str(b)
			check(next.Backups != "", "请填写备份目录")
		}
		next = prepare(folders{next.Backups, str(q["projects"]), str(q["exports"])})
		b, _ := json.MarshalIndent(next, "", "  ")
		f, e := os.CreateTemp(".", "folders-")
		check(e == nil, "安装目录不可写")
		defer os.Remove(f.Name())
		_, e = f.Write(b)
		closed := f.Close()
		check(e == nil && closed == nil && os.Rename(f.Name(), configFile) == nil, "保存目录配置失败")
	} else if b, e := os.ReadFile(configFile); e == nil {
		json.Unmarshal(b, &next)
	}
	return M{"install": install, "active": paths, "next": next, "picker": runtime.GOOS == "windows"}
}
