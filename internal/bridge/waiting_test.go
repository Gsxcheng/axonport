package bridge

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type ready struct{ Backend }

func (ready) Info() json.RawMessage { return json.RawMessage(`{"serverInfo":{"name":"x"}}`) }
func (ready) Call(context.Context, string, json.RawMessage, Notify) (Reply, error) {
	return Reply{Result: json.RawMessage(`{"ok":1}`)}, nil
}

// A plugin that is still starting is waited for, with signs of life.
func TestWaitsForAStart(t *testing.T) {
	asked := false
	var up error
	e := Endpoint{StreamAfter: 50 * time.Millisecond, KeepAlive: 50 * time.Millisecond, Visible: func(string) bool { return true },
		Log: func(string, time.Duration, string) {},
		Gate: func(context.Context, Call) (func(string), string) {
			asked = true
			return func(string) {}, ""
		},
		Backend: func(quick bool) (Backend, error) {
			if !quick {
				time.Sleep(200 * time.Millisecond)
			}
			return ready{}, up
		}}
	do := func(method, params, accept string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":7,"method":"`+method+`","params":`+params+`}`))
		r.Header.Set("Accept", accept)
		w := httptest.NewRecorder()
		e.ServeHTTP(w, r)
		return w
	}
	const both, plain = "application/json, text/event-stream", "application/json"
	for _, c := range [][2]string{{"initialize", `{"protocolVersion":"2025-06-18"}`}, {"tools/list", `{}`}, {"tools/call", `{"name":"a","arguments":{}}`}} {
		if w := do(c[0], c[1], both); w.Code != 200 || !strings.HasPrefix(w.Body.String(), ": working") || !strings.Contains(w.Body.String(), `"result"`) {
			t.Errorf("%s: %d %s", c[0], w.Code, w.Body)
		}
		if w := do(c[0], c[1], plain); w.Code != 200 || !strings.HasPrefix(w.Body.String(), "{") || !strings.Contains(w.Body.String(), `"result"`) {
			t.Errorf("%s, no stream: %d %s", c[0], w.Code, w.Body)
		}
	}
	up, asked = errors.New("still starting"), false
	if w := do("tools/call", `{"name":"a","arguments":{}}`, plain); w.Code != 200 || !strings.Contains(w.Body.String(), `"isError":true`) || !strings.Contains(w.Body.String(), "still starting") || asked {
		t.Errorf("a call: %d %s, asked the user: %v", w.Code, w.Body, asked)
	}
	if w := do("initialize", `{}`, plain); w.Code != http.StatusServiceUnavailable || !strings.Contains(w.Body.String(), "still starting") {
		t.Errorf("a greeting: %d %s", w.Code, w.Body)
	}
}
