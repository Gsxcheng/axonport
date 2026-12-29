// Passes MCP messages between the Claude desktop app, which talks over stdin
// and stdout, and AxonPort on this computer, which listens on a local port.
"use strict";
const url = process.env.AXONPORT_URL, headers = { Authorization: "Bearer " + process.env.AXONPORT_TOKEN };
const say = m => process.stdout.write(JSON.stringify(m) + "\n");
const running = new Map(); // by request id, to be cancelled
let version = "", open = 0, over = false;

// AxonPort may start at the same time as Claude, so the first try can be early.
async function post(body, signal) {
  const h = { ...headers, "Content-Type": "application/json", Accept: "application/json, text/event-stream" };
  if (version) h["MCP-Protocol-Version"] = version;
  for (let n = 0; ; n++) {
    try { return await fetch(url, { method: "POST", headers: h, body, signal }); }
    catch (e) {
      if (signal.aborted || n >= 15 || !(e.cause && e.cause.code === "ECONNREFUSED")) throw e;
      await new Promise(r => setTimeout(r, 1000));
    }
  }
}

// events reads an event stream and gives each message in it to f.
async function events(body, f) {
  const text = new TextDecoder();
  let rest = "";
  for await (const chunk of body) {
    rest += text.decode(chunk, { stream: true });
    const parts = rest.split(/\r?\n\r?\n/);
    rest = parts.pop();
    for (const p of parts) {
      const data = p.split(/\r?\n/).filter(l => l.startsWith("data:")).map(l => l.slice(5).replace(/^ /, "")).join("\n");
      if (data) f(JSON.parse(data));
    }
  }
}

async function pass(line) {
  let m;
  try { m = JSON.parse(line); } catch { return; }
  if (m.method === "notifications/cancelled" && m.params) { const c = running.get(m.params.requestId); if (c) c.abort(); return; }
  const c = new AbortController(), asks = m.id !== undefined && m.method;
  if (asks) running.set(m.id, c);
  let done = !asks;
  const give = a => { if (a.id !== undefined) done = true; if (a.id === m.id && m.method === "initialize" && a.result) version = a.result.protocolVersion; say(a); };
  try {
    const r = await post(line, c.signal);
    if (r.status === 401) throw new Error("AxonPort no longer knows this connection. Connect Claude again on the AxonPort page, then remove the old extension.");
    if (r.status === 202) await r.arrayBuffer();
    else if ((r.headers.get("content-type") || "").includes("text/event-stream")) await events(r.body, give);
    else give(JSON.parse(await r.text()));
    if (!done) throw new Error("the connection to AxonPort broke off");
  } catch (e) {
    if (!done && !c.signal.aborted) say({ jsonrpc: "2.0", id: m.id, error: { code: -32000, message: e.cause && e.cause.code === "ECONNREFUSED" ? "AxonPort is not running on this computer. Open it and try again." : e.message } });
  }
  if (asks) running.delete(m.id);
  if (m.method === "notifications/initialized") listen();
}

// listen hears about plugins that come and go.
async function listen() {
  while (!over) {
    try {
      const r = await fetch(url, { headers: { ...headers, Accept: "text/event-stream" } });
      if (r.status === 401 || r.status === 405) return;
      if (open++) say({ jsonrpc: "2.0", method: "notifications/tools/list_changed" }); // whatever happened in between
      if (r.ok) await events(r.body, say);
    } catch { }
    await new Promise(r => setTimeout(r, 3000));
  }
}

let rest = "";
process.stdin.setEncoding("utf8");
process.stdin.on("data", d => {
  const lines = (rest + d).split("\n");
  rest = lines.pop();
  for (const l of lines) if (l.trim()) pass(l);
});
process.stdin.on("end", () => { over = true; process.exit(0); });
