package main

import (
	"net"
	"net/http"
	"sync"
	"time"
)

// Only successful tool calls. Never retain arguments, secrets or returned content.
var activity struct {
	sync.Mutex
	calls []M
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
	if len(activity.calls) > 10 {
		activity.calls = activity.calls[:10]
	}
}

func recentCalls() []M {
	activity.Lock()
	defer activity.Unlock()
	return append([]M{}, activity.calls...)
}
