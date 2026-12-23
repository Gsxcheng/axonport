"use strict";
const $app = document.getElementById("app"), $toast = document.getElementById("toast");
// The session is kept for this address, so a reload or another tab still works.
let session = localStorage.getItem("session") || "", state = null, dead = false, view = "";
const open = new Set(), logOpen = new Set(), logs = {}, drafts = {};

// h("div.row", {onclick}, child, …) makes an element. Text is always set as
// text, never as HTML, because logs and manifests come from other programs.
function h(tag, props, ...kids) {
  const [name, ...cls] = tag.split(".");
  const el = document.createElement(name || "div");
  if (cls.length) el.className = cls.join(" ");
  for (const [k, v] of Object.entries(props || {})) {
    if (v == null || v === false) continue;
    if (k.startsWith("on")) el.addEventListener(k.slice(2), v);
    else if (k in el && k !== "list") el[k] = v;
    else el.setAttribute(k, v === true ? "" : v);
  }
  el.append(...kids.flat(Infinity).filter(k => k != null && k !== false));
  return el;
}

async function api(path, body, put) {
  let r;
  try {
    r = await fetch("/api/" + path, {
      method: put ? "PUT" : body ? "POST" : "GET", headers: { "X-Session": session, ...(put ? {} : { "Content-Type": "application/json" }) },
      body: put || (body ? JSON.stringify(body) : undefined),
    });
  } catch { offline(); throw new Error("offline"); }
  const j = await r.json();
  if (r.status === 401) { expired(); throw new Error("session"); }
  if (r.status === 409 && j.approve) return j;
  if (!r.ok) throw new Error(say(j.say) || j.error || r.status);
  return j;
}

// The program was closed. Look now and then whether it is back.
function offline() {
  if (dead) return;
  dead = true;
  message(T.offline, T.offlineHint);
  const again = setInterval(async () => {
    try { await fetch("/api/hello"); } catch { return; }
    clearInterval(again);
    wake();
  }, 2500);
}

function expired() {
  dead = true;
  message(T.noSession, T.noSessionHint, h("button.main.big", { onclick: async () => { await fetch("/api/reopen", { method: "POST" }); } }, T.reopen));
}

function wake() {
  dead = false; last = ""; view = "";
  $app.replaceChildren();
  refresh(true).catch(() => {});
}
// Another tab got a new session: this one can go on with it.
addEventListener("storage", e => { if (e.key === "session" && e.newValue) { session = e.newValue; if (dead) wake(); } });

let toastTimer;
$toast.popover = "manual"; // a popover shows above an open dialog
function toast(text, bad) {
  if ($toast.matches(":popover-open")) $toast.hidePopover();
  $toast.showPopover();
  $toast.textContent = text;
  $toast.className = "on" + (bad ? " bad" : "");
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => $toast.className = "", bad ? 7000 : 2600);
}
const act = f => async e => {
  const b = e && e.currentTarget;
  if (b && "disabled" in b) b.disabled = true;
  try { await f(e); } catch (err) { if (!dead) toast(err.message, true); }
  if (b && "disabled" in b) b.disabled = false;
};
async function copy(text, note) { await navigator.clipboard.writeText(text); toast(note || T.copied); }

function message(title, hint, ...more) {
  document.getElementById("asks").replaceChildren();
  $app.replaceChildren(h("main.message", null, h("h1", null, title), hint && h("p", null, hint), more));
}

function dialog(title, body, go, label, danger, onclose) {
  const d = h("dialog", { onclose: () => { d.remove(); if (onclose) onclose(); } },
    h("form", { method: "dialog", onsubmit: act(async e => { e.preventDefault(); const b = d.querySelector("[type=submit]"); b.disabled = true; try { if (await go(d) !== false) d.close(); } finally { b.disabled = false; } }) },
      h("h2", null, title), body,
      h("div.actions", null,
        h("button.plain", { type: "button", onclick: () => d.close() }, T.cancel),
        h(danger ? "button.danger" : "button.main", { type: "submit" }, label))));
  document.body.append(d);
  d.showModal();
  return d;
}
const ask = (title, text, label, go) => dialog(title, h("p", null, text), go, label, true);

/* ---- plugins ---- */

const SOCKET = `<svg viewBox="0 0 48 48" aria-hidden="true"><rect class="plate" x="2" y="2" width="44" height="44" rx="10"/><rect class="hole" x="15" y="13" width="5" height="12" rx="2"/><rect class="hole" x="28" y="13" width="5" height="12" rx="2"/><circle class="led" cx="24" cy="34" r="4"/></svg>`;

async function start(p, verb, digest) {
  const r = await api(`plugins/${p.id}/${verb}`, { digest: digest || "" });
  if (r.approve) approve(p, r.approve);
  await refresh(true);
}

const row = (k, v) => v && v.length > 0 && [h("dt", null, k), h("dd", null, v)];
// ${set:key} means nothing to most people; show the name of the setting.
const readable = (text, settings) => text.replace(/\$\{set:([^}]+)\}/g, (_, k) => `‹${say(((settings || []).find(s => s.key === k) || {}).label) || k}›`);

function whatRuns(a, settings) {
  const env = Object.entries(a.env || {}).map(([k, v]) => `${k}=${v}`).join("\n");
  return [row(T.aCommand, a.command && readable(a.command.join(" ") + (env ? "\n" + env : ""), settings)), row(T.aURL, a.url && readable(a.url, settings))];
}

function approve(p, a) {
  dialog(a.changed ? T.approveChanged(p.name) : T.approveTitle(p.name),
    h("div", null, h("p", null, T.approveText),
      h("dl", null, whatRuns(a, p.settings),
        row(T.aFolder, a.folder), row(T.aSource, a.source), row(T.aVersion, a.version), row(T.aLicense, a.license), row(T.aFree, (a.free || []).join("  ")), row(T.aAuto, (a.auto || []).join("  ")))),
    () => start(p, "start", a.digest), T.approveGo);
}

function statusLine(p) {
  if (!p.supported) return T.unsupported;
  if (p.state === "running") return [T.running, T.toolCount(p.tools.filter(t => t.level !== "off").length), p.external && !p.connectOnly && T.external].filter(Boolean).join(" · ");
  if (p.state === "starting" && Date.now() / 1000 - p.since > 8) return T.startingLong;
  if (p.state === "waiting") return p.detail === "file" ? T.waitFile(p.arg) : T.waitPort(p.arg);
  return T[p.state];
}

// reason says why a plugin that should run does not, in plain words, with what
// the program itself said below.
function reason(p) {
  if (p.state !== "failed" && p.state !== "retrying") return null;
  let text = say(p.why) || T.whyUnknown, raw = p.arg;
  if (p.detail === "folder") [text, raw] = [T.noFolder(p.arg), ""];
  if (p.detail === "setting") [text, raw] = [T.needSetting(say((p.settings.find(s => s.key === p.arg) || {}).label) || p.arg), ""];
  if (p.detail === "command") { if (p.missing) return null; [text, raw] = [T.missingNoCmd(p.arg.split(": ").pop()), ""]; }
  return h("div.reason", null, h("b", null, text), raw && h("small", null, raw.length > 300 ? raw.slice(0, 300) + "…" : raw));
}

function ago(ms) {
  const s = Math.max(0, (Date.now() - ms) / 1000);
  return s < 60 ? T.justNow : s < 3600 ? T.minAgo(Math.floor(s / 60)) : s < 86400 ? T.hourAgo(Math.floor(s / 3600)) : T.dayAgo(Math.floor(s / 86400));
}
const outcome = c => c.status === "refused" ? `${T.status.refused}（${T.decision[c.decision] || c.decision}）` : T.status[c.status] || T.status.running;

/* ---- what a client needs ---- */

async function connect(p) {
  const { token } = await api(`plugins/${p.id}/token`, {});
  const local = `http://${state.mcpAddr}/${p.id}/mcp`, remote = state.publicBase && `${state.publicBase}/${p.id}/mcp`;
  const config = t => JSON.stringify({ mcpServers: { [p.id]: { type: "http", url: local, headers: { Authorization: "Bearer " + t } } } }, null, 2);
  await copy(config(token));
  const d = dialog(T.cTitle(p.name), h("div", null,
    h("p", null, T.cLocal), h("pre.args", null, config("••••••••")),
    h("div.buttons", null, h("button", { type: "button", onclick: act(() => copy(config(token))) }, T.cAgain),
      h("button", { type: "button", onclick: act(() => copy(`claude mcp add --transport http ${p.id} ${local} --header "Authorization: Bearer ${token}"`)) }, T.cClaude)),
    h("h3.gap", null, T.cRemote),
    remote ? [h("p", null, T.cRemoteText), line(T.publicAddr, remote, h("button.small", { type: "button", onclick: act(() => copy(remote)) }, T.copy)),
      line("token", "••••••••", h("button.small", { type: "button", onclick: act(() => copy(token, T.tokenCopied)) }, T.copy))]
      : h("p", null, T.cNoRemote),
    p.state !== "running" && h("p.warn", null, T.cOff(p.name))), async () => {}, T.done);
  d.querySelector(".actions .plain").remove();
}

const line = (label, value, ...buttons) => h("div.line", null, h("span.label", null, label), h("code", null, value), ...buttons);

function details(p) {
  const local = state.mcpAddr ? `http://${state.mcpAddr}/${p.id}/mcp` : "";
  const remote = state.publicBase && `${state.publicBase}/${p.id}/mcp`;
  const copyBtn = v => h("button.small", { onclick: act(() => copy(v)) }, T.copy);
  const values = drafts[p.id] = drafts[p.id] || {};
  const fields = settingFields(p.settings, values);
  const from = p.source || {}, own = from.kind !== "builtin";
  return h("div.details", null,
    fields.length > 0 && h("section", null, h("h3", null, T.config), h("form", {
      onsubmit: act(async e => {
        e.preventDefault();
        await api(`plugins/${p.id}/settings`, { values });
        delete drafts[p.id];
        toast(p.state === "stopped" ? T.saved : T.savedRestart);
        document.activeElement.blur(); await refresh(true);
      }),
    }, fields, h("button", { type: "submit" }, T.save))),
    access(p),
    h("section", null, h("h3", null, T.addresses),
      remote ? line(T.publicAddr, remote, copyBtn(remote)) : h("div.line", null, h("span.label", null, T.publicAddr), h("span.quiet", null, T.noPublic)),
      line(T.localAddr, local, copyBtn(local)),
      h("div.buttons", null,
        h("button", { onclick: act(async () => { const r = await api(`plugins/${p.id}/token`, {}); await copy(r.token, T.tokenCopied); }) }, T.copyToken),
        h("button", { onclick: () => ask(T.resetToken, T.resetAsk, T.resetToken, async () => { const r = await api(`plugins/${p.id}/reset-token`, {}); await copy(r.token, T.tokenCopied); }) }, T.resetToken),
        h("button", { onclick: act(async () => { const r = await api(`plugins/${p.id}/test`, {}); toast(T.testOk(r.tools)); }), disabled: p.state !== "running" }, T.test))),
    h("section", null, h("h3", null, T.source),
      h("p.from", null, T.from[from.kind || "hand"], from.url && [" ", h("code", null, from.url)], from.commit && [" ", h("code", null, from.commit.slice(0, 7))], from.kind !== "text" && p.version && ` · ${T.aVersion} ${p.version}`),
      h("div.buttons", null,
        from.kind === "git" && h("button", { onclick: act(async () => { toast(T.checking); await preview(await api(`plugins/${p.id}/update`, {}), true); }) }, T.checkUpdate),
        own && from.kind !== "git" && p.transport === "stdio" && h("button", { onclick: () => editCommand(p) }, T.editCommand),
        own && from.kind !== "git" && from.kind !== "text" && h("button", { onclick: () => { way = "files"; go("add"); } }, T.newFiles),
        h("button.quiet", { onclick: () => ask(T.remove, T.removeAsk(p.name), T.remove, async () => { await api(`plugins/${p.id}/remove`, {}); open.delete(p.id); logOpen.delete(p.id); toast(T.removed); await refresh(true); }) }, T.remove))));
}

const settingFields = (list, values) => (list || []).map(s => field(say(s.label) || s.key, h("input", {
  type: s.secret ? "password" : "text", value: values[s.key] ?? s.value ?? "", autocomplete: "off", spellcheck: false, "data-key": s.key,
  placeholder: s.secret ? (s.set ? T.secretSet : s.required ? T.required : "") : /\$\{/.test(s.default || "") ? "" : s.default || (s.required ? T.required : ""),
  oninput: e => { values[s.key] = e.target.value; },
}), say(s.hint)));

// access lists the tools with their levels. The first choice is what the plugin
// suggests, so that a plugin's later versions can still change it.
function access(p) {
  const set = (tool, level) => api(`plugins/${p.id}/access`, { tool, level });
  const pick = (tool, chosen, first, label) => h(`select.level.${chosen || first.level}`, {
    "aria-label": label, onchange: act(async e => { const v = e.target.value; e.target.blur(); await set(tool, v); await refresh(true); }),
  }, h("option", { value: "" }, first.text), ["allow", ...(p.tools.some(t => t.name === tool && t.suggested === "auto") ? ["auto"] : []), "ask", "off"].map(l => h("option", { value: l, selected: l === chosen }, T.level[l])));
  const row = t => h("li", null,
    h("div", null, h("code", null, t.name), t.description && h("small", { title: t.description }, t.description.trim().split("\n")[0])),
    pick(t.name, t.set || "", { level: t.suggested, text: T.suggested(t.only ? T.levelOnly : T.level[t.suggested]) }, t.name),
    t.known && h("ul.known", null, h("li", null, h("b", null, T.known)), t.known.map(k => h("li", null, h("span", null, say(k.what)),
      h("button.small", { onclick: act(async () => { await api(`plugins/${p.id}/forget`, { tool: t.name, kind: k.kind }); toast(T.forgot); await refresh(true); }) }, T.forget)))));
  return h("details", null, h("summary", null, `${T.access} · ${T.accessCount(...["allow", "auto", "ask"].map(l => p.tools.filter(t => t.level === l).length))}`),
    h("p.quiet", null, T.accessText),
    h("ul.access", null, p.tools.map(row),
      h("li", null, h("div", null, h("b", null, T.otherTools), h("small", null, T.otherToolsHint)),
        pick("*", p.other === "ask" ? "" : p.other, { level: "ask", text: T.suggested(T.level.ask) }, T.otherTools))));
}

/* ---- calls that wait, and calls that were made ---- */

function waiting(a) {
  const say1 = (answer, note) => act(async () => { await api(`asks/${a.id}`, { answer }); toast(note); await refresh(true); });
  const yes = [h("button.main", { onclick: say1("once", T.allowed1), disabled: true }, T.once), a.always && h("button", { onclick: say1("always", T.allowed1), disabled: true }, T.always)].filter(Boolean);
  setTimeout(() => yes.forEach(b => b.disabled = false), 1200); // against a click meant for what was here before
  return h("section.question", { "data-ask": a.id, role: "alert" },
    h("h2", null, `${a.name} · ${a.tool}`), h("p", null, T.askText, say(a.note)),
    a.why && h("div.why", null, h("ul", null, a.why.map(w => h("li", null, say(w)))), h("p", null, a.always ? T.alwaysText(a.always.map(say)) : T.onceOnly)),
    h("pre.args", { tabIndex: 0 }, a.text || T.noArgs),
    h("div.buttons", null, h("button", { onclick: say1("deny", T.denied1) }, T.deny), h("span.grow"),
      h("small", { "data-until": a.until }, T.askLeft(left(a.until))),
      yes));
}
// The questions have a place of their own, so that they show while someone
// types below and do not jump when the rest is drawn again.
function renderAsks() {
  const box = document.getElementById("asks"), now = state.asks.map(a => a.id);
  [...box.children].forEach(e => { if (!now.includes(e.dataset.ask)) e.remove(); });
  state.asks.forEach(a => { if (!box.querySelector(`[data-ask="${a.id}"]`)) box.append(waiting(a)); });
}
const left = until => Math.max(0, Math.round((until - Date.now()) / 1000));

/* ---- the record ---- */

const args = {}, opened = new Set();
let shownCalls = "";
async function calls(force) {
  const list = await api("calls"), now = JSON.stringify(list), box = document.getElementById("calls");
  if (!box || (!force && now === shownCalls)) return;
  shownCalls = now;
  const pad = n => String(n).padStart(2, "0"), names = Object.fromEntries(state.plugins.map(p => [p.id, p.name]));
  const when = ms => { const d = new Date(ms); return `${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`; };
  const item = c => {
    const pre = h("pre.args", null, args[c.id] || "");
    const e = h(`details.call.${c.status || "running"}`, null,
      h("summary", null, h("time", null, when(c.time)), h("b", null, `${names[c.plugin] || c.plugin} · ${c.tool}`), h("span", null, T.decision[c.decision] || c.decision), h("span.how", null, (T.status[c.status] || T.status.running) + (c.took >= 0.1 ? ` ${c.took.toFixed(1)}s` : ""))),
      c.detail && h("p.quiet", null, c.detail), pre);
    e.open = opened.has(c.id);
    e.addEventListener("toggle", act(async () => {
      if (!e.open) return opened.delete(c.id);
      opened.add(c.id);
      if (!args[c.id]) pre.textContent = args[c.id] = (await api("calls/" + c.id)).text || T.noArgs;
    }));
    return e;
  };
  box.replaceChildren(...(list.length ? list.map(item) : [h("p.quiet", null, T.noRecord)]));
}

const field = (label, input, hint) => h("label.field", null, h("span", null, label), input, hint && h("small", null, hint));
const toggle = (label, on, set) => h("label.toggle", null,
  h("input", { type: "checkbox", checked: on, onchange: act(async e => { await set(e.target.checked); await refresh(); }) }), label);

function card(p) {
  const on = p.state !== "stopped", isOpen = open.has(p.id), showLog = logOpen.has(p.id);
  const verb = p.connectOnly || (p.external && on) ? [T.connect, T.disconnect] : [T.start, T.stop];
  const glyph = h("div.socket"); glyph.innerHTML = SOCKET; // a constant, see above
  return h(`article.plugin.${p.state}`, null,
    h("div.row", null, glyph,
      h("div.who", null, h("h2", null, p.name), h("p", null, say(p.description)), h("p.state", null, statusLine(p)),
        p.last && h("p.last", null, T.lastCall, h("span", { "data-ago": p.last.time }, ago(p.last.time)), ` · ${p.last.tool} · ${outcome(p.last)}`)),
      p.supported && (on
        ? h("button.big", { onclick: act(async () => { await api(`plugins/${p.id}/stop`, {}); await refresh(); }) }, verb[1])
        : h("button.big.main", { onclick: act(() => start(p, "start")) }, verb[0]))),
    reason(p),
    (p.missing || []).map(m => h("div.notice", null, m.install ? T.missing(m.command) : T.missingNoCmd(m.command),
      m.install && h("div.line", null, h("code", null, m.install), h("button.small", { onclick: act(() => copy(m.install)) }, T.copy)))),
    (p.checks || []).map(c => h(`div.check.${c.ok ? "ok" : "off"}`, null, `${say(c.name)} · ${c.ok ? T.checkOn : T.checkOff}`, !c.ok && on && say(c.hint) && h("span.quiet", null, say(c.hint)))),
    h("div.tools", null,
      p.supported && h(`button.copy${p.state === "running" ? ".main" : ""}`, { onclick: act(() => connect(p)) }, T.copyForAI),
      on && !p.connectOnly && h("button", { onclick: act(() => start(p, "restart")) }, T.restart),
      h("button", { "aria-expanded": String(showLog), onclick: act(async () => { showLog ? logOpen.delete(p.id) : logOpen.add(p.id); await refresh(true); }) }, T.logs),
      h("button", { "aria-expanded": String(isOpen), onclick: act(async () => { isOpen ? open.delete(p.id) : open.add(p.id); await refresh(true); }) }, isOpen ? T.less : T.more)),
    showLog && h("pre.log", { "data-log": p.id, tabIndex: 0 }, (logs[p.id] || []).join("\n") || T.noLogs),
    isOpen && details(p));
}

/* ---- adding and updating ---- */

let way = "text";

function editCommand(p) {
  const box = h("textarea", { rows: 3, spellcheck: false });
  api(`plugins/${p.id}/command`).then(r => { box.value = r.text; });
  dialog(T.editTitle(p.name), h("div", null, h("p", null, T.editText), field(T.fCommand, box)), async () => { await preview(await api("install/text", { text: box.value, id: p.id })); }, T.next);
}

// preview shows a plugin that came in, before anything of it is in place.
async function preview(v, update) {
  const drop = () => api(`stages/${v.stage}/discard`, {}).catch(() => {});
  if (v.choices) {
    let chosen = false;
    const d = dialog(T.chooseTitle, h("div.choices", null, h("p", null, T.chooseText), v.choices.map(c => h("button.choice", { type: "button", onclick: act(async () => {
      const x = await api(`stages/${v.stage}/choose`, { path: c.path });
      chosen = true; d.close(); await preview(x);
    }) }, h("b", null, c.name), h("small", null, say(c.description) || c.path)))), async () => false, "", false, () => { if (!chosen) drop(); });
    d.querySelector("[type=submit]").remove();
    return;
  }
  if (v.same) { drop(); return toast(update ? T.upToDate : T.sameFiles); }
  const values = {}, r = v.replaces, warn = [
    !v.supported && T.unsupported, r && r.moved && T.wMoved(r.name), v.loose && T.wLoose,
  ].filter(Boolean);
  let done = false;
  const d = dialog(r ? T.updateTitle(r.name) : T.installTitle(v.name), h("div", null,
    h("p", null, r ? T.updateText : T.approveText),
    warn.map(w => h("p.warn", null, w)),
    (v.missing || []).map(m => h("div.notice.flat", null, m.install ? T.missing(m.command) : T.missingNoCmd(m.command),
      m.install && h("div.line", null, h("code", null, m.install), h("button.small", { type: "button", onclick: act(() => copy(m.install)) }, T.copy)))),
    h("dl", null, whatRuns(v, v.settings), r && r.command && row(T.aWas, r.command.join(" ")),
      row(T.aFrom, v.from.url || T.from[v.from.kind]), v.from.commit && row(T.aCommit, v.from.commit.slice(0, 12)),
      v.from.kind !== "text" && row(T.aVersion, r && r.version !== v.version ? `${r.version} → ${v.version}` : v.version), row(T.aLicense, v.license),
      v.files > 1 && row(T.aFiles, T.nFiles(v.files)), row(T.aFree, (v.free || []).join("  ")), row(T.aAuto, (v.auto || []).join("  "))),
    v.settings.length > 0 && h("section.fill", null, h("h3", null, T.fill), settingFields(v.settings, values))),
    async () => {
      const x = await api(`stages/${v.stage}/install`, { digest: v.digest, values });
      done = true;
      toast(r ? T.updated : T.created);
      await refresh(true);
      if (view !== "plugins") go("plugins");
      const c = $app.querySelector(`article[data-id="${x.id}"]`);
      if (c && c.scrollIntoView) c.scrollIntoView({ block: "center" });
    }, r ? T.updateGo : v.supported ? T.approveGo : T.create, false, () => { if (!done) drop(); });
  d.classList.add("wide");
}

function addPage() {
  const f = {};
  const input = (k, tag, props) => h(tag, { spellcheck: false, autocomplete: "off", ...props, oninput: e => { f[k] = e.target.value; } });
  const busy = h("p.busy", { hidden: true, role: "status" });
  const send = (text, get) => act(async e => {
    e.preventDefault();
    const b = e.submitter; if (b) b.disabled = true;
    busy.textContent = text; busy.hidden = false;
    try { await preview(await get(e)); } finally { busy.hidden = true; if (b) b.disabled = false; }
  });
  const file = (props, take) => h("input", { type: "file", hidden: true, ...props, onchange: act(async e => {
    const list = [...e.target.files]; e.target.value = "";
    if (list.length) await send(T.sending, () => take(list))(e);
  }) });
  const zip = file({ accept: ".zip" }, l => api("install/zip", null, l[0]));
  const folder = file({ webkitdirectory: true }, l => {
    const body = new FormData();
    l.filter(x => !/(^|\/)(\.git|\.venv|__pycache__)\//.test(x.webkitRelativePath)).forEach(x => body.append(x.webkitRelativePath, x));
    return api("install/folder", null, body);
  });
  const parts = {
    text: h("form", { onsubmit: send(T.reading, () => api("install/text", { text: f.text || "", name: f.name || "" })) },
      field(T.fPaste, input("text", "textarea", { rows: 5, required: true, placeholder: "uvx mcp-server-fetch==2025.4.7" }), T.fPasteHint),
      field(T.fName, input("name", "input", { maxLength: 60 }), T.fNameHint), h("button.main.big", { type: "submit" }, T.next)),
    files: h("div", null, h("p", null, T.filesText), h("div.buttons", null, zip, folder,
      h("button.main.big", { onclick: () => zip.click() }, T.pickZip), h("button.big", { onclick: () => folder.click() }, T.pickFolder)), h("p.quiet.gap", null, T.filesHint)),
    git: h("form", { onsubmit: send(T.fetching, () => api("install/git", { url: f.url || "" })) },
      field(T.fGit, input("url", "input", { required: true, placeholder: "https://github.com/…/…" }), T.fGitHint), h("button.main.big", { type: "submit" }, T.fetchGo)),
  };
  const show = () => { for (const k in parts) parts[k].hidden = k !== way; busy.hidden = true; };
  const kind = (k, label, hint) => h("label.kind", null, h("input", { type: "radio", name: "way", checked: k === way, onchange: () => { way = k; show(); } }), h("span", null, h("b", null, label), h("small", null, hint)));
  show();
  return [h("section.pad", null, h("h2", null, T.addTitle), h("p.quiet.lead", null, T.addText),
    h("div.kinds", null, kind("text", T.wayText, T.wayTextHint), kind("files", T.wayFiles, T.wayFilesHint), kind("git", T.wayGit, T.wayGitHint)),
    parts.text, parts.files, parts.git, busy),
  // The plugin market will have its place here, below the ways to add one by hand.
  state.builtin.length > 0 && h("section.pad.shelf", null, h("h2", null, T.builtin), h("p.quiet.lead", null, T.builtinText),
    state.builtin.map(b => h("div.item", null, h("div.who", null, h("b", null, b.name), h("p", null, say(b.description))),
      h("button", { onclick: act(async () => preview(await api("install/builtin", { id: b.path }))) }, T.create))))];
}

function settingsPage() {
  const f = { publicBase: state.publicBase, rootPlugin: (state.plugins.find(p => p.root) || {}).id || "" };
  return h("section.pad", null, h("h2", null, T.sTitle),
    h("form", { onsubmit: act(async e => { e.preventDefault(); await api("settings", f); toast(T.saved); await refresh(true); }) },
      field(T.sPublic, h("input", { value: f.publicBase, placeholder: "https://mcp.example.com", spellcheck: false, oninput: e => { f.publicBase = e.target.value; } }), T.sPublicHint),
      field(T.sRoot, h("select", { onchange: e => { f.rootPlugin = e.target.value; } }, h("option", { value: "" }, T.sNone),
        state.plugins.map(p => h("option", { value: p.id, selected: p.id === f.rootPlugin }, p.name))), T.sRootHint),
      h("button.main", { type: "submit" }, T.save)),
    h("div.rest", null,
      state.canLoginStart && toggle(T.sLogin, state.loginStart, on => api("login-start", { on })),
      h("div.buttons", null,
        h("button", { onclick: act(() => api("open-folder", { which: "plugins" })) }, T.openFolder),
        h("button", { onclick: act(() => api("open-folder", { which: "data" })) }, T.dataFolder),
        h("button", { onclick: act(async () => { await api("rescan", {}); toast(T.rescanned); await refresh(true); }) }, T.rescan),
        h("button.quiet", { onclick: () => ask(T.quit, T.quitAsk, T.quit, async () => { await api("quit", {}); dead = true; message(T.gone, T.goneHint); }) }, T.quit))),
    h("p.quiet.gap", null, `${state.name} ${state.version}`, state.denied > 0 && ` · ${T.denied(state.denied)}`));
}

/* ---- page ---- */

// The bar holds the parts of the page. A plugin market gets a tab of its own.
const TABS = ["plugins", "add", "calls", "settings"];
const route = () => { const v = location.hash.replace(/^#\/?/, ""); return TABS.includes(v) ? v : "plugins"; };
function go(v) { location.hash = "/" + v; render(true); }
addEventListener("hashchange", () => { if (state && !dead) { render(); window.scrollTo(0, 0); } });

function health() {
  const bad = state.plugins.filter(p => p.state === "failed" || p.state === "retrying"), on = state.plugins.filter(p => p.state === "running").length;
  if (state.mcpError) return ["bad", T.mcpOff];
  if (bad.length) return ["bad", T.someBad(bad.map(p => p.name))];
  return ["ok", on ? T.allFine(on) : T.noneOn];
}

function render(force) {
  const next = route(), [mood, text] = health();
  const bar = h("header", null, h("img", { src: "icon.svg", alt: "" }), h("h1", null, state.name), h(`span.mood.${mood}`, { role: "status" }, text), h("span.grow"),
    h("nav", null, TABS.map(t => h("a", { href: "#/" + t, "aria-current": t === next ? "page" : null }, T.tab[t]))));
  const old = $app.querySelector("header");
  if (!old) $app.replaceChildren(bar, h("main"));
  else if (old.outerHTML !== bar.outerHTML) old.replaceWith(bar);
  const main = $app.querySelector("main"), changed = next !== view;
  view = next;
  if (view === "plugins") return pluginsPage(main, changed || force);
  if (view === "calls") {
    if (changed) main.replaceChildren(h("section.pad", null, h("h2", null, T.record), h("p.quiet.lead", null, T.recordText), h("div", { id: "calls" })));
    return calls(changed).catch(() => {});
  }
  // The other two hold forms, which stay as they are while someone fills them in.
  if (changed || force) main.replaceChildren(...[view === "add" ? addPage() : settingsPage()].flat().filter(Boolean));
}

function pluginsPage(main, force) {
  const focus = document.activeElement;
  // Leave a form alone while someone is typing in it.
  if (!force && focus && main.contains(focus) && /INPUT|TEXTAREA|SELECT/.test(focus.tagName) && focus.type !== "checkbox") return;
  const scroll = {}, y = window.scrollY, shown = new Set([...main.querySelectorAll("details[open]")].map(d => d.closest("article").dataset.id));
  main.querySelectorAll("[data-log]").forEach(l => { scroll[l.dataset.log] = l.scrollTop + l.clientHeight >= l.scrollHeight - 8 ? -1 : l.scrollTop; });
  const reserved = /10013|forbidden/.test(state.mcpError);
  main.replaceChildren(...[
    state.mcpError && h("div.banner", null, h("b", null, reserved ? T.portReserved(state.mcpAddr) : T.portTaken(state.mcpAddr)), h("span", null, reserved ? T.portReservedHint : T.portHint), h("small", null, state.mcpError)),
    ...(state.plugins.length ? state.plugins.map(p => { const c = card(p); c.dataset.id = p.id; return c; })
      : [h("div.empty", null, h("b", null, T.empty), h("p", null, T.emptyHint), h("button.main.big", { onclick: () => go("add") }, T.tab.add))]),
    ...(state.broken || []).map(b => h("article.plugin.failed", null, h("div.row", null, h("div.who", null, h("h2", null, b.folder), h("p.state", null, `${T.broken}：${b.error}`))))),
  ].filter(Boolean));
  shown.forEach(id => { const d = main.querySelector(`article[data-id="${id}"] details`); if (d) d.open = true; });
  main.querySelectorAll("[data-log]").forEach(l => { const s = scroll[l.dataset.log]; l.scrollTop = s == null || s === -1 ? l.scrollHeight : s; });
  window.scrollTo(0, y);
}

let last = "";
async function refresh(force) {
  const next = await api("state");
  await Promise.all([...logOpen].map(async id => { try { logs[id] = await api("logs/" + id); } catch { logOpen.delete(id); } }));
  const now = JSON.stringify([next, [...logOpen].map(id => logs[id])]);
  if (dead || (!force && now === last)) return;
  last = now; state = next;
  document.title = (state.asks.length ? `(${state.asks.length}) ` : "") + state.name;
  renderAsks();
  render(force && route() === "plugins");
}

(async () => {
  document.documentElement.lang = LANG === "zh" ? "zh-CN" : "en";
  const ticket = location.hash.slice(1);
  if (/^[\w-]{40,}$/.test(ticket)) {
    history.replaceState(null, "", "/");
    const r = await fetch("/api/session", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ ticket }) });
    if (r.ok) localStorage.setItem("session", session = (await r.json()).session);
  }
  if (session) await refresh(true).catch(() => {}); else expired();
  setInterval(() => {
    document.querySelectorAll("[data-until]").forEach(e => { e.textContent = T.askLeft(left(+e.dataset.until)); });
    document.querySelectorAll("[data-ago]").forEach(e => { e.textContent = ago(+e.dataset.ago); });
  }, 1000);
  setInterval(() => { if (!dead && !document.hidden) refresh().catch(() => {}); }, 1500);
  document.addEventListener("visibilitychange", () => { if (!dead && !document.hidden) refresh().catch(() => {}); });
})();
