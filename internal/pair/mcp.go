package pair

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"runtime"
	"slices"
	"strings"
	"time"
)

type rpc struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcErr         `json:"error,omitempty"`
}

type rpcErr struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

var versions = []string{"2025-11-25", "2025-06-18", "2025-03-26", "2024-11-05"}

// Tool names. send_files and fetch_files are done by the main computer, which
// has the other end of the files.
const (
	ToolAbout  = "about_computer"
	ToolRun    = "run_command"
	ToolStatus = "job_status"
	ToolJobs   = "list_jobs"
	ToolStop   = "stop_job"
	ToolList   = "list_files"
	ToolSend   = "send_files"
	ToolFetch  = "fetch_files"
)

func shellWords() string {
	if runtime.GOOS == "windows" {
		return "This computer runs Windows. Commands go to cmd.exe unless shell is \"powershell\"."
	}
	return "This computer runs " + map[string]string{"darwin": "macOS", "linux": "Linux"}[runtime.GOOS] + ". Commands go to /bin/sh."
}

func obj(props map[string]any, required ...string) map[string]any {
	m := map[string]any{"type": "object", "properties": props, "additionalProperties": false}
	if len(required) > 0 {
		m["required"] = required
	}
	return m
}

func (h *Helper) tools() []map[string]any {
	str := func(d string) map[string]any { return map[string]any{"type": "string", "description": d} }
	paths := map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Names of files or folders, relative to the work folder. A folder goes with everything in it."}
	ro := map[string]any{"readOnlyHint": true, "openWorldHint": false}
	folder := "the work folder that the user chose on that computer"
	return []map[string]any{
		{"name": ToolAbout, "description": "Tells what the other computer is: its system, the shell that commands run in, " + folder + ", processors, memory, graphics cards, free space and the jobs that run. Call this first.",
			"inputSchema": obj(map[string]any{}), "annotations": ro},
		{"name": ToolRun, "description": "Runs a command on the other computer, in " + folder + ". " + shellWords() +
			" The command is held in that folder by the system: it cannot change files outside it. It keeps running when this call returns; " +
			"the answer says whether it ended within wait_seconds, with the end of its output, and job_status tells later. Ask the user before you use the network or install anything there; they will be asked on their computer anyway.",
			"inputSchema": obj(map[string]any{
				"command":         str("The command or script. Several lines are fine."),
				"shell":           map[string]any{"type": "string", "enum": Shells(), "description": "Which shell runs it. The first is the default."},
				"cwd":             str("A folder inside the work folder to run in, relative to it. Empty for the work folder itself."),
				"wait_seconds":    map[string]any{"type": "integer", "minimum": 0, "maximum": 120, "description": "How long this call waits for the command to end, 20 if left out."},
				"timeout_minutes": map[string]any{"type": "integer", "minimum": 0, "description": "Stop the command after this many minutes; 0 or left out for never."},
			}, "command"), "annotations": map[string]any{"destructiveHint": true, "openWorldHint": true}},
		{"name": ToolStatus, "description": "How a job of run_command stands, with the end of its output.",
			"inputSchema": obj(map[string]any{"job": str("The job, as run_command named it."), "lines": map[string]any{"type": "integer", "minimum": 1, "maximum": 400, "description": "How many of the last lines of output, 60 if left out."}}, "job"), "annotations": ro},
		{"name": ToolJobs, "description": "Lists the jobs on the other computer, the newest first.", "inputSchema": obj(map[string]any{}), "annotations": ro},
		{"name": ToolStop, "description": "Stops a job and everything it started.", "inputSchema": obj(map[string]any{"job": str("The job, as run_command named it.")}, "job"),
			"annotations": map[string]any{"destructiveHint": false, "openWorldHint": false}},
		{"name": ToolList, "description": "Lists files in " + folder + ".", "inputSchema": obj(map[string]any{"path": str("A folder in it, relative; empty for all.")}), "annotations": ro},
		{"name": ToolSend, "description": "Copies files from the project folder on the user's own computer to the work folder on the other computer. The files go straight from one computer to the other.",
			"inputSchema": obj(map[string]any{"paths": paths, "to": str("A folder in the work folder on the other computer to put them in, relative; empty for the work folder itself.")}, "paths"),
			"annotations": map[string]any{"destructiveHint": false, "openWorldHint": false}},
		{"name": ToolFetch, "description": "Copies files from the work folder on the other computer back to the project folder on the user's own computer. A file of the same name there is never replaced: the new one gets a number added to its name.",
			"inputSchema": obj(map[string]any{"paths": paths, "to": str("A folder in the project folder on the user's computer to put them in, relative; empty for the project folder itself.")}, "paths"),
			"annotations": map[string]any{"destructiveHint": true, "openWorldHint": false}},
	}
}

func text(s string, isErr bool) map[string]any {
	return map[string]any{"content": []map[string]any{{"type": "text", "text": s}}, "isError": isErr}
}

func asJSON(v any) string {
	b, _ := json.MarshalIndent(v, "", " ")
	return string(b)
}

func (h *Helper) mcp(w http.ResponseWriter, r *http.Request, from Peer) {
	var m rpc
	if err := json.NewDecoder(io.LimitReader(r.Body, 4<<20)).Decode(&m); err != nil {
		writeJSON(w, 400, rpc{JSONRPC: "2.0", Error: &rpcErr{-32700, "parse error"}})
		return
	}
	if m.ID == nil { // a notification
		w.WriteHeader(202)
		return
	}
	res, err := h.answer(m, from)
	out := rpc{JSONRPC: "2.0", ID: m.ID, Result: res}
	if err != nil {
		out.Result, out.Error = nil, err
	}
	writeJSON(w, 200, out)
}

func (h *Helper) answer(m rpc, from Peer) (any, *rpcErr) {
	switch m.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		json.Unmarshal(m.Params, &p)
		v := versions[0]
		if slices.Contains(versions, p.ProtocolVersion) {
			v = p.ProtocolVersion
		}
		return map[string]any{"protocolVersion": v, "capabilities": map[string]any{"tools": map[string]any{}},
			"serverInfo":   map[string]any{"name": "AxonPort helper", "version": h.Version},
			"instructions": "Runs jobs on " + h.Name + ", another computer of the user, in a work folder that they chose there. " + shellWords()}, nil
	case "ping":
		return map[string]any{}, nil
	case "tools/list":
		return map[string]any{"tools": h.tools()}, nil
	case "tools/call":
		var p struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		}
		if err := json.Unmarshal(m.Params, &p); err != nil {
			return nil, &rpcErr{-32602, "bad arguments"}
		}
		s, bad := h.call(p.Name, p.Arguments, from)
		return text(s, bad), nil
	}
	return nil, &rpcErr{-32601, "no such method: " + m.Method}
}

func strArg(a map[string]any, k string) string { s, _ := a[k].(string); return s }
func intArg(a map[string]any, k string, def int) int {
	if f, ok := a[k].(float64); ok {
		return int(f)
	}
	return def
}

func (h *Helper) call(name string, a map[string]any, from Peer) (string, bool) {
	if h.Jobs == nil {
		return "That computer is not ready to run jobs: no work folder is chosen there.", true
	}
	switch name {
	case ToolAbout:
		return asJSON(h.about()), false
	case ToolRun:
		most := time.Duration(intArg(a, "timeout_minutes", 0)) * time.Minute
		j, err := h.Jobs.Start(strArg(a, "command"), strArg(a, "shell"), strArg(a, "cwd"), from.Name, most)
		if err != nil {
			return err.Error(), true
		}
		h.changed()
		wait := min(max(intArg(a, "wait_seconds", 20), 0), 120)
		h.Jobs.Wait(j.ID, time.Duration(wait)*time.Second)
		return h.status(j.ID, 60)
	case ToolStatus:
		return h.status(strArg(a, "job"), intArg(a, "lines", 60))
	case ToolJobs:
		return asJSON(map[string]any{"jobs": h.Jobs.List()}), false
	case ToolStop:
		if err := h.Jobs.Stop(strArg(a, "job")); err != nil {
			return err.Error(), true
		}
		h.changed()
		return h.status(strArg(a, "job"), 20)
	case ToolList:
		rel, err := inside(strArg(a, "path"))
		if err != nil {
			return err.Error(), true
		}
		root, err := h.root()
		if err != nil {
			return err.Error(), true
		}
		defer root.Close()
		out, cut, err := list(root, rel)
		if err != nil {
			return err.Error(), true
		}
		return asJSON(map[string]any{"entries": out, "cut": cut}), false
	case ToolSend, ToolFetch:
		return "This tool is carried out by AxonPort on the user's own computer; it reached the other computer by mistake.", true
	}
	return "no such tool: " + name, true
}

func (h *Helper) status(id string, lines int) (string, bool) {
	j, ok := h.Jobs.Get(id)
	if !ok {
		return fmt.Sprintf("There is no job %q.", id), true
	}
	out, _ := h.Jobs.Tail(id, lines)
	return asJSON(map[string]any{"job": j, "output": out}), j.State == "failed" || j.State == "timeout"
}

func (h *Helper) about() map[string]any {
	s := h.Book.Helper()
	m := map[string]any{"name": h.Name, "system": System(), "arch": runtime.GOARCH, "processors": runtime.NumCPU(),
		"shells": Shells(), "folder": s.Folder, "jobsRunning": h.Jobs.Running(), "axonport": h.Version}
	if free, ok := freeSpace(s.Folder); ok {
		m["freeGB"] = float64(free/(1<<27)) / 8
	}
	if h.About != nil {
		for k, v := range h.About() {
			m[k] = v
		}
	}
	return m
}

var _ = os.Getpid
var _ = strings.Cut
