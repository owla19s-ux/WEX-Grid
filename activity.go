package main

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Only successful tool calls. Never retain arguments, secrets or returned content.
var activity struct {
	sync.Mutex
	calls []M
	file  string
}

func recordCall(r *http.Request, protocol, op string, args M, external bool) {
	if op == "" || op == "project_revision" || protocol == "HTTP" && r.Header.Get("X-Grid-UI") == "1" {
		return
	}
	source := "本机"
	if external {
		source, _, _ = net.SplitHostPort(r.RemoteAddr)
	}
	project := str(args["project"])
	if !key.MatchString(project) {
		project = ""
	}
	item := M{"at": time.Now().UTC().Format(time.RFC3339), "source": source, "protocol": protocol, "tool": op, "project": project}
	activity.Lock()
	defer activity.Unlock()
	activity.calls = append([]M{item}, activity.calls...)
	if len(activity.calls) > callLimit {
		activity.calls = activity.calls[:callLimit]
	}
	if activity.file == "" {
		return
	}
	// A logging failure must not turn a successful write into a client retry.
	defer func() {
		if e := recover(); e != nil {
			fmt.Fprintln(os.Stderr, "访问记录写入失败:", e)
		}
	}()
	b, e := json.Marshal(activity.calls)
	check(e == nil && os.MkdirAll(filepath.Dir(activity.file), 0700) == nil, "访问记录目录不可用")
	putFile(activity.file, b)
}

func recentCalls() []M {
	activity.Lock()
	defer activity.Unlock()
	return append([]M{}, activity.calls...)
}

const callLimit = 200

func loadCalls(file string) {
	activity.Lock()
	defer activity.Unlock()
	activity.file = file
	activity.calls = nil
	b, e := os.ReadFile(file)
	if os.IsNotExist(e) {
		return
	}
	if e != nil || json.Unmarshal(b, &activity.calls) != nil {
		activity.calls = nil
		activity.file = ""
		fmt.Fprintln(os.Stderr, "访问记录无法读取，暂用内存记录")
		return
	}
	if len(activity.calls) > callLimit {
		activity.calls = activity.calls[:callLimit]
	}
}
