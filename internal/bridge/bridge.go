// Package bridge connects one MCP server to HTTP. The server may be a program
// that talks over stdin and stdout, or one that already speaks Streamable HTTP.
// Either way there is one connection to it, shared by every caller, and each
// caller sees a stateless Streamable HTTP server.
package bridge

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"sync/atomic"

	"hub.local/internal/brand"
)

// Versions of the protocol this bridge speaks, newest first. All of them open
// with an initialize request. Clients on the later, stateless revision fall
// back to these when they are refused.
var Versions = []string{"2025-11-25", "2025-06-18", "2025-03-26", "2024-11-05"}

type message struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   json.RawMessage `json:"error,omitempty"`
}

// Reply is what a server answered: a result or a JSON-RPC error.
type Reply struct {
	Result, Error json.RawMessage
}

// Notify receives a notification that belongs to one call.
type Notify func(method string, params json.RawMessage)

// Backend is one open connection to an MCP server.
type Backend interface {
	// Info is the result of the initialize request.
	Info() json.RawMessage
	// Call may return ErrStale, which means that a new connection should be
	// tried. A reply that comes with it is what the server had to say.
	Call(ctx context.Context, method string, params json.RawMessage, n Notify) (Reply, error)
	// Done closes when the connection is over.
	Done() <-chan struct{}
	Err() error
	Close()
}

var ErrClosed = errors.New("the MCP server has stopped")

func rpcError(code int, text string) json.RawMessage {
	b, _ := json.Marshal(map[string]any{"code": code, "message": text})
	return b
}

func initParams(version string) json.RawMessage {
	b, _ := json.Marshal(map[string]any{
		"protocolVersion": Versions[0],
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]string{"name": brand.ID, "version": version},
	})
	return b
}

// answerServer replies to a request that the server sends to its client.
func answerServer(m message) message {
	out := message{JSONRPC: "2.0", ID: m.ID}
	if m.Method == "ping" {
		out.Result = json.RawMessage(`{}`)
	} else {
		out.Error = rpcError(-32601, "not supported through "+brand.ID)
	}
	return out
}

var tokenSeq atomic.Int64

// swapToken replaces the caller's progress token with one that is unique on
// the shared connection, and returns a filter that puts the caller's back.
func swapToken(params json.RawMessage, n Notify) (json.RawMessage, string, Notify) {
	var p, meta map[string]json.RawMessage
	if n == nil || json.Unmarshal(params, &p) != nil || json.Unmarshal(p["_meta"], &meta) != nil {
		return params, "", nil
	}
	orig, ok := meta["progressToken"]
	if !ok {
		return params, "", nil
	}
	ours := strconv.Quote("ps-" + strconv.FormatInt(tokenSeq.Add(1), 10))
	meta["progressToken"] = json.RawMessage(ours)
	p["_meta"], _ = json.Marshal(meta)
	out, err := json.Marshal(p)
	if err != nil {
		return params, "", nil
	}
	return out, ours, func(method string, params json.RawMessage) {
		var q map[string]json.RawMessage
		if json.Unmarshal(params, &q) != nil || string(q["progressToken"]) != ours {
			return
		}
		q["progressToken"] = orig
		if b, err := json.Marshal(q); err == nil {
			n(method, b)
		}
	}
}

// Tool is the part of a tool's description that the interface shows.
type Tool struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

// ListTools reads every page of the tool list.
func ListTools(ctx context.Context, b Backend) ([]Tool, error) {
	var info struct {
		Capabilities map[string]json.RawMessage `json:"capabilities"`
	}
	if json.Unmarshal(b.Info(), &info) == nil {
		if _, ok := info.Capabilities["tools"]; !ok {
			return nil, nil
		}
	}
	var out []Tool
	params := json.RawMessage(`{}`)
	for range 50 {
		r, err := b.Call(ctx, "tools/list", params, nil)
		if err != nil {
			return nil, err
		}
		if r.Error != nil {
			return nil, fmt.Errorf("tools/list: %s", r.Error)
		}
		var page struct {
			Tools      []Tool `json:"tools"`
			NextCursor string `json:"nextCursor"`
		}
		if err := json.Unmarshal(r.Result, &page); err != nil {
			return nil, err
		}
		out = append(out, page.Tools...)
		if page.NextCursor == "" {
			break
		}
		params, _ = json.Marshal(map[string]string{"cursor": page.NextCursor})
	}
	return out, nil
}

func negotiated(info json.RawMessage) (string, error) {
	var r struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	if err := json.Unmarshal(info, &r); err != nil {
		return "", err
	}
	if !slices.Contains(Versions, r.ProtocolVersion) {
		return "", fmt.Errorf("the MCP server speaks protocol %q, which is not supported", r.ProtocolVersion)
	}
	return r.ProtocolVersion, nil
}

func isNull(b json.RawMessage) bool {
	b = bytes.TrimSpace(b)
	return len(b) == 0 || string(b) == "null"
}
