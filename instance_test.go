package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRunningVersion(t *testing.T) {
	for _, tc := range []struct{ name, v, want string }{{"WEX-Grid", version, version}, {"WEX-Grid", "0.2.0", "0.2.0"}, {"other", "0.3.1", ""}, {"WEX-Grid", "invalid", ""}} {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/mcp" || r.Method != "POST" {
				t.Error("wrong probe")
			}
			fmt.Fprintf(w, `{"result":{"serverInfo":{"name":%q,"version":%q}}}`, tc.name, tc.v)
		}))
		got := runningVersion(s.URL)
		s.Close()
		if got != tc.want {
			t.Errorf("got %q want %q", got, tc.want)
		}
	}
}
