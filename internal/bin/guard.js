// Loaded into Node.js by AxonPort while a plugin works in a project folder.
// Nothing in there is deleted: it is moved to one folder in it, which only the
// user empties.
"use strict";
(() => {
  const cp = require("child_process"), fs = require("fs"), path = require("path"), { fileURLToPath } = require("url");
  const opt = JSON.parse("OPTIONS"), windows = process.platform === "win32", mac = process.platform === "darwin";
  const real = { ...fs }, promised = { ...fs.promises }, [deleting, guarded] = [opt.deleting, opt.guarded].map(r => new RegExp(r, "i"));
  const how = `Nothing in the project folder can be deleted by you. Move it to the folder "${opt.bin}" in there instead; only the user empties that.`;
  const fold = p => windows || mac ? p.toLowerCase() : p;
  const plain = p => { p = path.resolve(p); return windows && /^\\\\\?\\[a-z]:/i.test(p) ? p.slice(4) : p; };
  const follow = p => { try { return plain(real.realpathSync.native(p)); } catch { return p; } };
  const project = plain(opt.project), roots = [...new Set([project, follow(project)].map(fold))];
  const root = p => roots.find(r => fold(p) === r || fold(p).startsWith(r.replace(/[\\/]$/, "") + path.sep));
  const text = p => p instanceof URL ? fileURLToPath(p) : Buffer.isBuffer(p) ? p.toString() : p;

  // where is the whole path when it is in the project, or nothing.
  const where = p => {
    p = text(p);
    if (typeof p !== "string") return;
    p = plain(p);
    return [path.join(follow(path.dirname(p)), path.basename(p)), p].find(root);
  };
  const below = p => p.slice(root(p).length).replace(/^[\\/]+/, "");
  const refuse = (what, p) => { throw Object.assign(new Error(`EACCES: ${what}${how}`), { code: "EACCES", errno: -13, path: p }); };
  const lock = rel => /(^|[\\/])\.git[\\/].*\.lock$/.test(rel);
  const stat = p => { try { return real.lstatSync(p); } catch {} };

  const move = p => {
    const rel = below(p);
    if (!rel || fold(rel.split(/[\\/]/)[0]) === fold(opt.bin)) refuse("", p);
    real.lstatSync(p); // says so when it is not there
    const top = p.slice(0, p.length - rel.length);
    let to = path.join(top, opt.bin, rel);
    try { real.mkdirSync(path.dirname(to), { recursive: true }); } catch (e) {
      if (e.code !== "EEXIST" && e.code !== "ENOTDIR") throw e;
      to = path.join(top, opt.bin, path.basename(p));
    }
    const { dir, name, ext } = path.parse(to);
    for (let n = 2; stat(to); n++) to = path.join(dir, `${name} (${n})${ext}`);
    real.renameSync(p, to);
  };

  // Each gives true when it did what was asked, and false to leave it to Node.js.
  const unlink = p => {
    const q = where(p), s = q && stat(q);
    if (!q || lock(below(q)) || s && s.isDirectory()) return false;
    move(q);
    return true;
  };
  const rm = (p, o) => {
    const q = where(p), s = q && stat(q);
    if (!q || lock(below(q)) || !s || s.isDirectory() && !(o && o.recursive)) return false;
    if (s.isDirectory()) try { real.rmdirSync(q); return true; } catch {} // nothing is lost with an empty folder
    move(q);
    return true;
  };
  const rmdir = (p, o) => !!(o && o.recursive) && rm(p, o);
  const rename = (from, to) => {
    const p = where(from);
    if (p && (!where(to) || !below(p) || fold(below(p)) === fold(opt.bin))) refuse("this would take it out of the project folder. ", p);
    return false;
  };
  for (const [name, f] of Object.entries({ unlink, rm, rmdir, rename })) {
    if (!real[name]) continue;
    fs[name + "Sync"] = (...a) => f(...a) ? undefined : real[name + "Sync"](...a);
    fs[name] = (...a) => {
      const done = a[a.length - 1];
      let did;
      try { did = f(...a.slice(0, -1)); } catch (e) { return void process.nextTick(done, e); }
      return did ? void process.nextTick(done, null) : real[name](...a);
    };
    fs.promises[name] = async (...a) => f(...a) ? undefined : promised[name](...a);
  }

  const command = (parts, cwd) => {
    if (Array.isArray(parts)) parts = [String(parts[0] ?? "").split(/[\\/]/).pop(), ...parts.slice(1)].join(" ");
    if (!guarded.test(parts) && deleting.test(parts) && (where(path.join(plain(text(cwd) || "."), "x")) || roots.some(r => fold(parts).includes(r)))) refuse("this command deletes. ");
  };
  const start = cp.ChildProcess.prototype.spawn;
  cp.ChildProcess.prototype.spawn = function (o) {
    command(o.args && o.args.length ? [o.file, ...o.args.slice(1)] : [o.file], o.cwd);
    return start.call(this, o);
  };
  const { spawnSync, execFileSync, execSync } = cp;
  const more = a => a.find((x, i) => i && x && typeof x === "object" && !Array.isArray(x)) || {};
  cp.spawnSync = (...a) => { command([a[0], ...(Array.isArray(a[1]) ? a[1] : [])], more(a).cwd); return spawnSync(...a); };
  cp.execFileSync = (...a) => { command([a[0], ...(Array.isArray(a[1]) ? a[1] : [])], more(a).cwd); return execFileSync(...a); };
  cp.execSync = (...a) => { command(a[0], more(a).cwd); return execSync(...a); };
  require("module").syncBuiltinESMExports();
})();
