package bridge

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"unicode"

	"hub.local/internal/brand"
)

// Call is a request that does something or reads something: a tool, or one of
// the two names below. Args is written anew from what was read, so what is
// checked, shown and logged is exactly what is passed on.
type Call struct {
	Name   string
	Args   map[string]any
	Reason string // what the caller says it is for; not part of what is passed on
	Quick  bool   // the caller cannot take a stream, so a proxy may give up early
}

// Names that stand for reading a resource and fetching a prompt.
const (
	ReadResource = "resources/read"
	GetPrompt    = "prompts/get"
)

// Gate decides about a call before it reaches the server, and may wait for the
// user. refused is what to tell the caller, or empty to go ahead; done is then
// called once with how it went.
type Gate func(ctx context.Context, c Call) (done func(problem string), refused string)

// reasonArg is an argument that this program adds to the tools that may ask the
// user. It takes it out again, so no server ever sees it.
const reasonArg = brand.ID + "_reason"

var reasonSchema = json.RawMessage(`{"type":"string","maxLength":80,"description":"Optional. For the user, who may be asked to allow this call: one short sentence in the user's own language and in everyday words that says what this call is for, without code, file paths or technical terms. It is shown as your words, next to what ` + brand.Name + ` itself makes of the call."}`)

// withReason offers the argument in a tool's description.
func withReason(tool json.RawMessage) json.RawMessage {
	var t, schema, props map[string]json.RawMessage
	if json.Unmarshal(tool, &t) != nil || json.Unmarshal(t["inputSchema"], &schema) != nil || schema == nil {
		return tool
	}
	if p, ok := schema["properties"]; ok && json.Unmarshal(p, &props) != nil {
		return tool
	}
	if props == nil {
		props = map[string]json.RawMessage{}
	}
	props[reasonArg] = reasonSchema
	var err error
	if schema["properties"], err = Encode(props); err != nil {
		return tool
	}
	if t["inputSchema"], err = Encode(schema); err != nil {
		return tool
	}
	out, err := Encode(t)
	if err != nil {
		return tool
	}
	return out
}

// Hint is what is known here about what a tool does.
type Hint int

const (
	NoHint    Hint = iota
	RunsCode       // code that the caller writes, so it can do anything
	OnlyReads      // it changes nothing
)

// withHints puts right what a tool says about itself, because some callers
// decide by that whether a call gets a look of their own first. A tool that
// runs code never counts as harmless, whatever its server says. One that only
// reads is called that when its server says nothing.
func withHints(tool json.RawMessage, h Hint) json.RawMessage {
	var t, hints map[string]json.RawMessage
	if h == NoHint || json.Unmarshal(tool, &t) != nil {
		return tool
	}
	if json.Unmarshal(t["annotations"], &hints) != nil || hints == nil {
		hints = map[string]json.RawMessage{}
	}
	yes, no := json.RawMessage("true"), json.RawMessage("false")
	switch {
	case h == RunsCode:
		hints["readOnlyHint"], hints["idempotentHint"] = no, no
		hints["destructiveHint"], hints["openWorldHint"] = yes, yes
	case hints["readOnlyHint"] == nil && hints["destructiveHint"] == nil:
		hints["readOnlyHint"], hints["destructiveHint"] = yes, no
	}
	var err error
	if t["annotations"], err = Encode(hints); err != nil {
		return tool
	}
	out, err := Encode(t)
	if err != nil {
		return tool
	}
	return out
}

// gated are the methods that go through the gate. passed are lists, which only
// describe what is there. Anything else is not passed on: a method this
// program does not know is one it cannot check.
var gated = map[string][]string{
	"tools/call": {"name", "arguments", "_meta"},
	ReadResource: {"uri", "_meta"},
	GetPrompt:    {"name", "arguments", "_meta"},
}
var passed = []string{"tools/list", "resources/list", "resources/templates/list", "prompts/list"}

// readCall takes a request apart. Only the exact field names count, since JSON
// readers differ on repeated names and on upper and lower case, and the check
// must not see another call than the server does.
func readCall(method string, params json.RawMessage) (Call, json.RawMessage, error) {
	bad := errors.New("invalid params")
	d := json.NewDecoder(bytes.NewReader(params))
	d.UseNumber()
	var in map[string]any
	if d.Decode(&in) != nil || in == nil {
		return Call{}, nil, bad
	}
	out := map[string]any{}
	for _, k := range gated[method] {
		if v, ok := in[k]; ok {
			out[k] = v
		}
	}
	c := Call{Name: method}
	if method == "tools/call" {
		c.Name, _ = out["name"].(string)
		switch a := out["arguments"].(type) {
		case nil:
			delete(out, "arguments")
		case map[string]any:
			c.Reason, _ = a[reasonArg].(string)
			delete(a, reasonArg)
			c.Args = a
		default:
			return Call{}, nil, bad
		}
	} else {
		c.Args = map[string]any{}
		for k, v := range out {
			if k != "_meta" {
				c.Args[k] = v
			}
		}
	}
	// The name goes on the user's screen, so it must be a plain, short one.
	if c.Name == "" || len(c.Name) > 128 || strings.IndexFunc(c.Name, func(r rune) bool { return !unicode.IsGraphic(r) }) >= 0 {
		return Call{}, nil, bad
	}
	b, err := Encode(out)
	return c, b, err
}

// Encode writes JSON without turning <, > and & into escapes.
func Encode(v any) (json.RawMessage, error) {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	err := e.Encode(v)
	return bytes.TrimSpace(b.Bytes()), err
}

// refusal is a result rather than a protocol error, so that the model reads it.
func refusal(method, text string) (result, rpcErr json.RawMessage) {
	if method != "tools/call" {
		return nil, rpcError(-32000, text)
	}
	b, _ := json.Marshal(map[string]any{"content": []map[string]string{{"type": "text", "text": text}}, "isError": true})
	return b, nil
}

func isError(result json.RawMessage) bool {
	var r struct {
		IsError bool `json:"isError"`
	}
	return json.Unmarshal(result, &r) == nil && r.IsError
}
