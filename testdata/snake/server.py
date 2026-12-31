# The same in Python, to see what becomes of files that it deletes.
import json, os, pathlib, shutil, subprocess, sys
raw = __import__("nt" if os.name == "nt" else "posix")
does = {
    "write": lambda p: open(p, "w").write("snake"),
    "replace": lambda p: (open(p + "@", "w").write("new"), os.replace(p + "@", p)),
    "remove": os.remove,
    "unlink": lambda p: pathlib.Path(p).unlink(),
    "tree": shutil.rmtree,
    "raw": raw.unlink,
    "shell": lambda p: subprocess.run(p, shell=True, check=True, stdout=subprocess.DEVNULL),
    "child": lambda p: subprocess.run([sys.executable, "-c", "import os, sys; os.remove(sys.argv[1])", p], check=True),
}
schema = {"type": "object", "properties": {"path": {"type": "string"}}}
def answer(m):
    if m["method"] == "initialize":
        return {"protocolVersion": "2025-06-18", "serverInfo": {"name": "snake", "version": "1"}, "capabilities": {"tools": {}}}
    if m["method"] == "tools/list":
        return {"tools": [{"name": n, "description": n, "inputSchema": schema} for n in does]}
    if m["method"] != "tools/call":
        return {}
    try:
        does[m["params"]["name"]](m["params"]["arguments"]["path"])
        return {"content": [{"type": "text", "text": "done"}]}
    except Exception as e:
        return {"content": [{"type": "text", "text": f"FAILED {type(e).__name__} {e}"}], "isError": True}
for line in sys.stdin.buffer:
    m = json.loads(line)
    if "id" in m:
        sys.stdout.buffer.write(json.dumps({"jsonrpc": "2.0", "id": m["id"], "result": answer(m)}, ensure_ascii=False).encode() + b"\n")
        sys.stdout.buffer.flush()
