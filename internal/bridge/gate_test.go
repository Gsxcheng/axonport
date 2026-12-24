package bridge

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestReasonStaysHere(t *testing.T) {
	c, passed, err := readCall("tools/call", json.RawMessage(`{"name":"x","arguments":{"a":1,"axonport_reason":"because"}}`))
	if err != nil || c.Reason != "because" || len(c.Args) != 1 || strings.Contains(string(passed), "because") || strings.Contains(string(passed), reasonArg) {
		t.Errorf("%+v %s %v", c, passed, err)
	}
	if c, passed, _ = readCall("tools/call", json.RawMessage(`{"name":"x","arguments":{"axonport_reason":{"a":1}}}`)); c.Reason != "" || strings.Contains(string(passed), reasonArg) {
		t.Errorf("%+v %s", c, passed)
	}
	for in, want := range map[string]string{
		`{"name":"x","inputSchema":{"type":"object","properties":{"a":{"type":"string"}},"required":["a"]}}`: `"a":{"type":"string"}`,
		`{"name":"x","inputSchema":{"type":"object"}}`:                                                       `"properties":{"axonport_reason"`,
	} {
		if out := string(withReason(json.RawMessage(in))); !strings.Contains(out, reasonArg) || !strings.Contains(out, want) {
			t.Error(out)
		}
	}
	for _, odd := range []string{`{"name":"x"}`, `{"name":"x","inputSchema":true}`, `[]`} {
		if out := string(withReason(json.RawMessage(odd))); out != odd {
			t.Error(out)
		}
	}
}

func TestWithHints(t *testing.T) {
	hints := func(in string, h Hint) map[string]any {
		var out struct{ Annotations map[string]any }
		json.Unmarshal(withHints(json.RawMessage(in), h), &out)
		return out.Annotations
	}
	// A tool that runs code cannot call itself harmless.
	if got := hints(`{"name":"x","annotations":{"title":"T","readOnlyHint":true,"destructiveHint":false,"openWorldHint":false,"idempotentHint":true}}`, RunsCode); got["title"] != "T" ||
		got["readOnlyHint"] != false || got["destructiveHint"] != true || got["openWorldHint"] != true || got["idempotentHint"] != false {
		t.Error(got)
	}
	if got := hints(`{"name":"x"}`, OnlyReads); got["readOnlyHint"] != true || got["destructiveHint"] != false || len(got) != 2 {
		t.Error(got)
	}
	// What a server says about its own tool stays.
	if got := hints(`{"name":"x","annotations":{"destructiveHint":true}}`, OnlyReads); got["destructiveHint"] != true || len(got) != 1 {
		t.Error(got)
	}
	if got := hints(`{"name":"x"}`, NoHint); got != nil {
		t.Error(got)
	}
}
