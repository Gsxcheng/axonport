// A plugin for tests that does what it is told, to see what holds it.
const fs = require("fs"), path = require("path"), { spawnSync } = require("child_process");
const helper = require("./helper.js"); // its own files have to be there
const does = {
  write: a => { fs.writeFileSync(a.path, "nosy"); return "written"; },
  read: a => fs.readFileSync(a.path, "utf8"),
  remove: a => { fs.unlinkSync(a.path); return "removed"; },
  shell: a => { const r = process.platform === "win32" ? spawnSync("cmd", ["/c", a.path], { stdio: "ignore" }) : spawnSync("/bin/sh", ["-c", a.path], { stdio: "ignore" }); if (r.error) throw r.error; return `code ${r.status}`; },
  pipes: a => require("child_process").execFileSync(process.execPath, ["-e", "process.stdin.on('data', d => console.log('heard ' + d))"], { input: a.path, encoding: "utf8" }).trim(),
  // The same with a program that goes on while this one does.
  talk: a => new Promise((done, no) => {
    const c = require("child_process").spawn(process.execPath, ["-e", "process.stdin.on('data', d => console.log('heard ' + d))"]);
    c.on("error", no); c.stdout.once("data", d => { done(String(d).trim()); c.kill(); }); c.stdin.write(a.path);
  }),
  where: () => JSON.stringify({ cwd: process.cwd(), home: require("os").homedir(), tmp: fs.realpathSync(fs.mkdtempSync(path.join(require("os").tmpdir(), "x-"))), helper }),
};
const schema = { type: "object", properties: { path: { type: "string" } } };
const answer = async m => {
  if (m.method === "initialize") return { protocolVersion: "2025-06-18", serverInfo: { name: "nosy", version: "1" }, capabilities: { tools: {} } };
  if (m.method === "tools/list") return { tools: Object.keys(does).map(name => ({ name, description: name, inputSchema: schema })) };
  if (m.method !== "tools/call") return {};
  try { return { content: [{ type: "text", text: "OK " + await does[m.params.name](m.params.arguments || {}) }] }; }
  catch (e) { return { content: [{ type: "text", text: "FAILED " + e.code + " " + e.message }], isError: true }; }
};
const reply = async m => JSON.stringify({ jsonrpc: "2.0", id: m.id, result: await answer(m) });
if (process.env.PORT) {
  require("http").createServer((q, r) => {
    let b = "";
    q.on("data", d => b += d).on("end", async () => {
      if (q.method !== "POST") return r.writeHead(405).end();
      const m = JSON.parse(b);
      if (m.id === undefined) return r.writeHead(202).end();
      r.writeHead(200, { "Content-Type": "application/json" }).end(await reply(m));
    });
  }).listen(+process.env.PORT, "127.0.0.1");
} else {
  require("readline").createInterface({ input: process.stdin }).on("line", async l => { const m = JSON.parse(l); if (m.id !== undefined) console.log(await reply(m)); }).on("close", () => process.exit());
}
