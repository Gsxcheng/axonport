// Loaded into Node.js by AxonPort when a plugin is kept in a project folder.
//
// Node.js talks with the programs that it starts through named pipes. Windows
// opens those to the user and not to a program that is held, so every such
// start fails with EPERM. Here a small helper starts the program instead,
// through pipes without a name, and passes on what goes through them.
"use strict";
const helper = process.env.AXONPORT_PIPES;
if (helper) {
  const cp = require("child_process"), crypto = require("crypto"), fs = require("fs"), net = require("net"), os = require("os"), path = require("path");
  const { PassThrough } = require("stream");
  const isPipe = s => s === "pipe" || s === "overlapped";
  const temp = () => fs.mkdtempSync(path.join(os.tmpdir(), "pipes-"));
  const clear = dir => { try { fs.rmSync(dir, { recursive: true, force: true, maxRetries: 3 }); } catch {} };

  const start = cp.ChildProcess.prototype.spawn;
  cp.ChildProcess.prototype.spawn = function (options) {
    let io = options.stdio === undefined ? "pipe" : options.stdio;
    if (isPipe(io)) io = ["pipe", "pipe", "pipe"];
    if (!Array.isArray(io)) return start.call(this, options);
    io = Array.from({ length: Math.max(3, io.length) }, (_, i) => io[i] ?? (i < 3 ? "pipe" : "ignore"));
    const through = [0, 1, 2].filter(i => isPipe(io[i]));
    if (!through.length || io.slice(3).some(isPipe) || io.includes("ipc")) return start.call(this, options);

    const dir = temp(), token = crypto.randomBytes(16).toString("hex");
    const failed = start.call(this, { ...options, file: helper, args: [helper, "--pipes", dir], windowsVerbatimArguments: false, stdio: io.map((s, i) => through.includes(i) ? "ignore" : s) });
    if (failed) { clear(dir); return failed; }
    this.spawnfile = options.file;
    this.spawnargs = options.args;

    const streams = {}, waiting = new Set(through);
    let connected;
    const all = new Promise(r => { connected = r; });
    for (const i of through) {
      const s = streams[i] = new PassThrough();
      s.ref = s.unref = () => s;
      this.stdio[i] = s;
      if (i === 0) continue;
      this._closesNeeded++;
      s.once("close", () => { if (++this._closesGot === this._closesNeeded) this.emit("close", this.exitCode, this.signalCode); });
    }
    [this.stdin, this.stdout, this.stderr] = this.stdio;
    const end = i => { if (i === 0) streams[0].destroy(); else if (!streams[i].writableEnded) streams[i].end(); };

    const server = net.createServer({ allowHalfOpen: true }, c => {
      let head = Buffer.alloc(0);
      c.on("error", () => {});
      const first = d => {
        head = Buffer.concat([head, d]);
        if (head.length < 33) return;
        c.removeListener("data", first);
        c.pause();
        const i = head[32] - 48;
        if (head.toString("latin1", 0, 32) !== token || !waiting.delete(i)) return c.destroy();
        if (!waiting.size) { server.close(); connected(); }
        if (i === 0) {
          c.resume();
          c.once("close", () => end(0));
          streams[0].pipe(c);
        } else {
          if (head.length > 33) c.unshift(head.subarray(33));
          c.once("close", () => end(i));
          c.pipe(streams[i]);
          c.once("end", () => c.end());
        }
      };
      c.on("data", first);
    });
    server.on("error", () => this.kill());
    server.listen(0, "127.0.0.1", () => {
      const ask = { port: server.address().port, token, file: options.file, args: options.args, verbatim: !!options.windowsVerbatimArguments, detached: !!options.detached, through };
      fs.writeFileSync(path.join(dir, "ask.part"), JSON.stringify(ask));
      fs.renameSync(path.join(dir, "ask.part"), path.join(dir, "ask.json"));
    });

    const over = this._handle.onexit;
    this._handle.onexit = (code, signal) => {
      let why = 0;
      try { why = +fs.readFileSync(path.join(dir, "failed"), "utf8"); } catch {}
      const done = () => {
        server.close();
        for (const i of waiting) end(i);
        clear(dir);
        over(why || code, signal);
      };
      if (why || signal || !waiting.size) return done();
      const t = setTimeout(done, 2000); // the connections are on their way
      all.then(() => { clearTimeout(t); done(); });
    };
    return failed;
  };

  // A program that Node.js waits for can write into files.
  try {
    const sync = process.binding("spawn_sync"), run = sync.spawn;
    sync.spawn = options => {
      const io = options.stdio || [];
      if (!io.some(s => s && isPipe(s.type))) return run.call(sync, options);
      const dir = temp(), files = {};
      try {
        const stdio = io.map((s, i) => {
          if (!s || !isPipe(s.type)) return s;
          const f = path.join(dir, String(i));
          fs.writeFileSync(f, s.input || "");
          files[i] = { f, fd: fs.openSync(f, i === 0 ? "r" : "r+"), out: i !== 0 };
          return { type: "fd", fd: files[i].fd };
        });
        const result = run.call(sync, { ...options, stdio });
        if (result.output || !result.error) result.output = io.map((_, i) => files[i] && files[i].out ? fs.readFileSync(files[i].f) : null);
        return result;
      } finally {
        for (const i in files) fs.closeSync(files[i].fd);
        clear(dir);
      }
    };
  } catch {}
}
