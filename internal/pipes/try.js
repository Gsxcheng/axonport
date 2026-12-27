// Does with other programs what plugins do, and says what is not as it is in
// Node.js without pipes.js. The names of the tests come out one by one.
"use strict";
const cp = require("child_process"), assert = require("assert"), { spawn, exec, execFile, execFileSync, spawnSync, execSync } = cp;
const node = process.execPath, win = process.platform === "win32";
const collect = c => new Promise((r, no) => {
  const got = { out: "", err: "", events: [] };
  c.stdout?.setEncoding("utf8").on("data", d => got.out += d);
  c.stderr?.setEncoding("utf8").on("data", d => got.err += d);
  c.on("error", e => { got.error = e; got.events.push("error"); });
  c.on("exit", (code, signal) => { got.code = code; got.signal = signal; got.events.push("exit"); });
  c.on("close", () => { got.events.push("close"); r(got); });
  setTimeout(() => no(new Error("it never closes: " + JSON.stringify(got))), 20000).unref();
});
const tests = {
  async output() {
    const g = await collect(spawn(node, ["-e", "console.log('a b'); console.error('\"é中\"'); process.exit(3)"]));
    assert.deepStrictEqual([g.out, g.err, g.code, g.events.join()], ["a b\n", "\"é中\"\n", 3, "exit,close"]);
  },
  async talk() { // back and forth, as with a server on stdio
    const c = spawn(node, ["-e", "require('readline').createInterface({input:process.stdin}).on('line',l=>console.log('<'+l+'>')).on('close',()=>console.log('end'))"], { stdio: ["pipe", "pipe", "inherit"] });
    const done = collect(c), line = () => new Promise(r => c.stdout.once("data", r));
    assert.strictEqual(c.stderr, null);
    c.stdin.write("one\n"); assert.strictEqual(String(await line()).trim(), "<one>");
    c.stdin.write("two\n"); assert.strictEqual(String(await line()).trim(), "<two>");
    c.stdin.end();
    const g = await done;
    assert.strictEqual(g.out.replace(/\r/g, ""), "<one>\n<two>\nend\n");
  },
  async large() {
    const c = spawn(node, ["-e", "process.stdin.pipe(process.stdout)"]), done = collect(c), text = "0123456789".repeat(400000);
    c.stdin.end(text);
    assert.strictEqual((await done).out.length, text.length);
  },
  async callback() {
    const [out] = await new Promise((r, no) => execFile(node, ["-p", "6*7"], (e, ...o) => e ? no(e) : r(o)));
    assert.strictEqual(out.trim(), "42");
  },
  async shell() {
    const [out] = await new Promise((r, no) => exec("echo hello world", (e, ...o) => e ? no(e) : r(o)));
    assert.strictEqual(out.trim(), "hello world");
  },
  async missing() {
    const g = await collect(spawn("there-is-no-such-program", ["x"]));
    assert.deepStrictEqual([g.error.code, g.error.path, g.events[0]], ["ENOENT", "there-is-no-such-program", "error"]);
  },
  async stopped() {
    const c = spawn(node, ["-e", "console.log(process.pid); setInterval(()=>{},1000)"]), done = collect(c);
    const pid = +await new Promise(r => c.stdout.once("data", r));
    assert(c.kill());
    const g = await done;
    assert.strictEqual(g.signal, "SIGTERM");
    if (win) for (let i = 0; ; i++) {
      try { process.kill(pid, 0); } catch { break; }
      if (i > 50) assert.fail("the program goes on");
      await new Promise(r => setTimeout(r, 100));
    }
  },
  async unread() { // nobody listens
    const c = spawn(node, ["-e", "console.log('x')"]);
    assert.strictEqual(await new Promise(r => c.on("close", r)), 0);
  },
  async many() {
    const all = await Promise.all(Array.from({ length: 12 }, (_, i) => collect(spawn(node, ["-p", String(i)]))));
    assert.deepStrictEqual(all.map(g => +g.out), all.map((_, i) => i));
  },
  waited() {
    assert.strictEqual(execFileSync(node, ["-p", "'é'"], { encoding: "utf8" }).trim(), "é");
    assert.strictEqual(execSync("echo hi", { encoding: "utf8" }).trim(), "hi");
    const r = spawnSync(node, ["-e", "process.stdin.pipe(process.stdout); console.error('e'); process.exitCode=4"], { input: "in", encoding: "utf8" });
    assert.deepStrictEqual([r.stdout, r.stderr.trim(), r.status], ["in", "e", 4]);
    assert.strictEqual(spawnSync("there-is-no-such-program").error.code, "ENOENT");
    assert.throws(() => execFileSync(node, ["-e", "console.error('no'); process.exit(2)"], { stdio: "pipe" }), e => e.status === 2 && String(e.stderr).trim() === "no");
  },
};
(async () => {
  let bad = 0;
  for (const [name, f] of Object.entries(tests)) {
    try { await f(); console.log("ok", name); } catch (e) { bad++; console.log("FAILED", name, e.stack); }
  }
  process.exitCode = bad;
})();
