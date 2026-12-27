"use strict";
const $app = document.getElementById("app"), $toast = document.getElementById("toast");
// The session is kept for this address, so a reload or another tab still works.
let session = localStorage.getItem("session") || "", state = null, dead = false, view = "";
const logs = {}, drafts = {}; // by plugin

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

// The program was closed. Look now and then whether it is back, and load the
// page again then, because it may be another version.
function offline() {
  if (dead) return;
  dead = true;
  const updating = state && state.update.doing === "installing";
  updating ? message(T.updating(state.update.version), T.updatingHint) : message(T.offline, T.offlineHint);
  const again = setInterval(async () => {
    try { await fetch("/api/hello"); } catch { return; }
    clearInterval(again);
    location.reload();
  }, updating ? 700 : 2500);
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
  $app.replaceChildren(h("main.message", null, h("div.box", null, face("stopped"), h("h1", null, title), hint && h("p", null, hint), more)));
}

function dialog(title, body, go, label, danger, onclose) {
  const d = h("dialog", { onclose: () => { d.remove(); if (onclose) onclose(); } },
    h("form", { method: "dialog", onsubmit: act(async e => { e.preventDefault(); const b = d.querySelector("[type=submit]"); b.disabled = true; try { if (await go(d) !== false) d.close(); } finally { b.disabled = false; } }) },
      h("h2", null, title), body,
      h("div.actions", null,
        h("button.plain", { type: "button", onclick: () => d.close() }, T.cancel),
        h(danger ? "button.danger.big" : "button.main", { type: "submit" }, label))));
  document.body.append(d);
  d.showModal();
  return d;
}
const ask = (title, text, label, go) => dialog(title, h("p", null, text), go, label, true);

/* ---- plugins ---- */

const SOCKET = `<svg viewBox="0 0 48 48" aria-hidden="true"><rect class="plate" x="2" y="2" width="44" height="44" rx="10"/><rect class="hole" x="15" y="13" width="5" height="12" rx="2"/><rect class="hole" x="28" y="13" width="5" height="12" rx="2"/><circle class="led" cx="24" cy="34" r="4"/></svg>`;
// The face of a plugin; its light shows the state.
function face(state) { const e = h(`span.socket.${state}`); e.innerHTML = SOCKET; return e; } // a constant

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
    h("div", null, a.withdrawn && h("p.warn.bad", null, h("b", null, T.pulledOn), " ", say(a.withdrawn)), h("p", null, T.approveText),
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
  if (p.detail === "project") [text, raw] = [T.hNot, say((p.project || {}).problem) ? "" : p.arg];
  if (p.detail === "command") { if (p.missing) return null; [text, raw] = [T.missingNoCmd(p.arg.split(": ").pop()), ""]; }
  return h("div.reason", null, h("b", null, text), raw && h("small", null, raw.length > 300 ? raw.slice(0, 300) + "…" : raw));
}

function ago(ms) {
  const s = Math.max(0, (Date.now() - ms) / 1000);
  return s < 60 ? T.justNow : s < 3600 ? T.minAgo(Math.floor(s / 60)) : s < 86400 ? T.hourAgo(Math.floor(s / 3600)) : T.dayAgo(Math.floor(s / 86400));
}
const outcome = c => c.status === "refused" ? `${T.status.refused}（${T.decision[c.decision] || c.decision}）` : T.status[c.status] || T.status.running;

/* ---- what a client needs ---- */

// What a client needs to reach a plugin, with the token of one connection or
// the plugin's own.
const tokenOf = async (p, c) => (await api(`plugins/${p.id}/${c && c.id ? `connections/${c.id}/token` : "token"}`, {})).token;

async function connect(p, c) {
  const token = await tokenOf(p, c), who = c && c.id ? c.name : "";
  const local = `http://${state.mcpAddr}/${p.id}/mcp`, remote = state.publicBase && `${state.publicBase}/${p.id}/mcp`;
  const config = t => JSON.stringify({ mcpServers: { [p.id]: { type: "http", url: local, headers: { Authorization: "Bearer " + t } } } }, null, 2);
  await copy(config(token));
  const d = dialog(who ? T.cTitleFor(p.name, who) : T.cTitle(p.name), h("div", null,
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

/* ---- which AI is calling ---- */

function newConnection(p) {
  const name = h("input", { type: "text", maxLength: 40, required: true, autocomplete: "off", spellcheck: false, placeholder: "Claude Code" });
  dialog(T.connNew, h("div", null, h("p", null, T.connNewText), field(T.connName, name)), async () => {
    const r = await api(`plugins/${p.id}/connections`, { name: name.value });
    await refresh(true);
    await connect(p, { id: r.id, name: name.value });
  }, T.connMake);
  name.focus();
}

// hand asks once more before ordinary calls go by without the user.
function hand(p, c, on) {
  const set = async () => { await api(`plugins/${p.id}/connections/${c.id}/hand`, { on }); toast(on ? T.handed(c.name) : T.handBack(c.name)); await refresh(true); };
  if (!on) return set();
  dialog(T.handTitle(c.name), h("div.hand", null, h("dl", null, row(T.handRuns, T.handRunsText), row(T.handAsks, T.handAsksText)), h("p.warn", null, h("b", null, T.handBlind), " ", T.handBlindText), h("p.quiet", null, T.handShared)), set, T.handGo);
}

function connections(p) {
  const readable = p.tools.some(t => t.level === "auto");
  const item = c => h("li", null,
    h("div", null, h("b", null, c.id ? c.name : T.connOwn), h("small", null, c.used ? [T.connUsed, h("span", { "data-ago": c.used }, ago(c.used)), c.agent && ` · ${T.connSays(c.agent)}`] : T.connUnused)),
    c.id && readable ? h("label.toggle", null, h("input", { type: "checkbox", checked: c.handed, onchange: act(async e => { const on = e.target.checked; e.target.checked = c.handed; await hand(p, c, on); }) }), T.hand) : h("span.quiet", null, readable ? T.connYou : ""),
    h("button.small", { onclick: act(() => connect(p, c)) }, T.copyForAI),
    c.id && h("button.small.quiet", { onclick: () => ask(T.connRemove, T.connRemoveAsk(c.name), T.connRemove, async () => { await api(`plugins/${p.id}/connections/${c.id}/remove`, {}); toast(T.connRemoved); await refresh(true); }) }, T.connRemove));
  return h("section.box.pad", null, h("h2", null, T.conns), h("p.quiet.lead", null, T.connsText),
    h("ul.access.conns", null, p.connections.map(item)), h("div.buttons", null, h("button", { onclick: () => newConnection(p) }, T.connNew)));
}

/* ---- the project folder ---- */

let chosen = null, restoring = "";
const size = n => n > 1e9 ? `${(n / 1e9).toFixed(1)} GB` : n > 1e6 ? `${Math.round(n / 1e6)} MB` : `${Math.ceil(n / 1e3)} KB`;

function project(p) {
  const j = p.project;
  if (!j) return null;
  const post = (what, body) => api(`plugins/${p.id}/project${what}`, body || {});
  const use = async path => { await post("", { path }); await refresh(true); };
  const pick = act(async () => { const r = await post("/pick", { text: T.pPickTitle, path: j.folder || "" }); if (r.path) await use(r.path); });
  const typed = h("input", { type: "text", spellcheck: false, autocomplete: "off", placeholder: T.pPlace, "aria-label": T.pType });
  const problem = say(j.problem) && h("p.warn", null, say(j.problem));
  const own = j.kind === "plugin", title = h("h2", null, T.pTitle);
  if (j.why) return h("section.box.pad.project", null, title, h("p.quiet", null, T.hWhy[j.why]));
  const holds = h("details.holds", null, h("summary", null, T.pWho), h("dl", null, row(T.pWindows, T.pWindowsText(!!j.folder, (j.sees || []).length > 0)),
    (!own || p.tools.some(t => t.level === "auto")) && row(T.pRules, T.pRulesText), row(T.pNobody, own ? T.hNobodyText : T.pNobodyText)));
  if (j.busy) return h("section.box.pad.project", null, title, h("p.busy", null, T.pBusy[j.busy]),
    j.busy === "move" && h("div.buttons", null, h("button", { onclick: act(async () => { await post("/stop"); await refresh(true); }) }, T.pStop)));
  if (j.state === "none") return h("section.box.pad.project", null, title, h("p.lead", null, own ? T.hText : T.pText), problem,
    h("div.buttons", null, h("button.main", { onclick: pick }, T.pPick), (j.others || []).slice(0, 3).map(f => h("button", { onclick: act(() => use(f)) }, T.hSame(f)))),
    h("details.holds", null, h("summary", null, T.pType), h("form.typed", { onsubmit: act(async e => { e.preventDefault(); await use(typed.value); }) }, typed, h("button", { type: "submit" }, T.pUse))), holds);
  if (chosen === null || !(j.scenes || []).includes(chosen)) chosen = chosen === "" ? "" : j.scene || "";
  const scene = h("select", { "aria-label": T.pScene, onchange: e => { chosen = e.target.value; e.target.blur(); } }, h("option", { value: "" }, T.pEmpty), (j.scenes || []).map(n => h("option", { value: n, selected: n === chosen }, n)));
  const open = act(async () => { await post("/open", { path: scene.value }); await refresh(true); });
  const where = act(async () => { const r = await post("/pick", { text: T.pBlenderTitle, path: (j.blender || "").replace(/[^\\]+$/, "") }); if (r.path) { await post("/program", { path: r.path }); await refresh(true); } });
  const back = e => h("li", null, h("div", null, h("b", null, e.path), h("small", null, T.pWas[e.kind](e.to), " · ", h("span", { "data-ago": e.time }, ago(e.time)), " · ", size(e.size))),
    h("button.small", { disabled: !!restoring, onclick: act(async () => { restoring = e.id; try { await post("/restore", { id: e.id }); toast(T.pRestored(e.path, !own)); } finally { restoring = ""; } await refresh(true); }) }, T.pRestore));
  const old = k => k && h("details.kept", { open: keptOpen, ontoggle: e => { keptOpen = e.target.open; } }, h("summary", null, k.entries.length ? T.pKept(k.entries.length) : T.pKeptNone),
    h("p.quiet", null, T.pKeptText(k.files, size(k.used)), k.skipped > 0 && ` ${T.pSkipped(k.skipped)}`), k.entries.length > 0 && h("ul.access.olds", null, k.entries.map(back)));
  const warnings = [j.closed > 0 && h("p.warn", null, T.pLeft(j.closed, (j.left || []).join("、"), own)), (j.sees || []).length > 0 && h("div.warn.loose", null, h("p", null, T.pSees(j.sees.join("、"))), h("button", { onclick: act(async () => { await post("/shut", { on: true }); await refresh(true); }) }, T.pShut), h("small", null, T.pShutText)),
    (j.shut || []).length > 0 && h("p.quiet", null, T.pIsShut(j.shut.join("、")) + " ", h("button.small", { onclick: act(async () => { await post("/shut", { on: false }); await refresh(true); }) }, T.pUnshut))];
  const where1 = line(T.pFolder, j.folder, h("button.small", { onclick: act(() => post("/show")) }, T.pShow));
  if (own) return h(`section.box.pad.project.is-${j.state}`, null, title, where1,
    h(`p.lead${j.state === "open" ? ".good" : ""}`, null, j.state === "open" ? j.quiet ? T.hOpenQuiet : T.hOpen : T.hClosed), problem,
    h("div.quietly", null, toggle(T.hQuiet, j.quiet, on => post("/quiet", { on })), h("small", null, T.hQuietText)),
    old(j.kept), warnings, holds,
    h("div.buttons", null, h("button", { onclick: pick }, T.pOther), h("button.quiet", { onclick: () => ask(T.pEnd, T.hEndAsk, T.pEnd, () => use("")) }, T.pEnd)));
  const inside = j.state === "open" || j.state === "mute", can = j.state === "closed" && j.blender;
  // The row stays when it has to wait, and says why.
  const wait = inside ? T.pWait.open : j.state === "other" ? j.loose ? T.pWait.other : T.pWait.taken : T.pWait.none;
  return h(`section.box.pad.project.is-${j.state}`, null, title,
    where1,
    line("Blender", j.blender || T.pNoBlender, h("button.small", { onclick: where }, j.blender ? T.pBlenderOther : T.pBlenderPick)),
    h(`p.lead${j.state === "open" ? ".good" : ""}`, null, j.state === "other" && !j.loose ? T.pTaken : j.state === "closed" && j.loose ? T.pState.yours : !j.blender && !inside ? T.pState.lost : T.pState[j.state]), problem,
    say(j.note) && h("p.note", null, say(j.note)),
    j.loose && !inside && h("div.warn.loose", null, h("p", null, T.pLoose(j.file)), h("button", { onclick: act(async () => { await post("/move"); await refresh(true); }) }, T.pMove), h("small", null, T.pMoveText)),
    h("div.buttons", null, can ? scene : h("select", { "aria-label": T.pScene, disabled: true }, h("option", null, wait)),
      h("button.main", { onclick: open, disabled: !can }, inside ? T.pOpened : T.pOpen)),
    old(j.kept), warnings, holds,
    h("div.buttons", null, h("button", { onclick: act(async () => { await post("/shortcut", { name: T.pShortcutName }); toast(T.pShortcutDone); }) }, T.pShortcut),
      h("button", { onclick: pick, disabled: inside }, T.pOther),
      h("button.quiet", { disabled: inside, onclick: () => ask(T.pEnd, T.pEndAsk, T.pEnd, () => use("")) }, T.pEnd)));
}
let keptOpen = false;

const line = (label, value, ...buttons) => h("div.line", null, h("span.label", null, label), h("code", null, value), ...buttons);

function details(p) {
  const local = state.mcpAddr ? `http://${state.mcpAddr}/${p.id}/mcp` : "";
  const remote = state.publicBase && `${state.publicBase}/${p.id}/mcp`;
  const copyBtn = v => h("button.small", { onclick: act(() => copy(v)) }, T.copy);
  const values = drafts[p.id] = drafts[p.id] || {};
  // While the plugin is held, the project folder is the one it works in.
  const heldNow = p.project && p.project.kind === "plugin" && p.project.folder;
  const fields = settingFields((p.settings || []).filter(s => !(heldNow && s.key === "folder")), values);
  const from = p.source || {}, own = from.kind !== "builtin", fetched = from.kind === "git" || from.kind === "registry";
  return [
    project(p),
    fields.length > 0 && h("section.box.pad", null, h("h2", null, T.config), h("form", {
      onsubmit: act(async e => {
        e.preventDefault();
        await api(`plugins/${p.id}/settings`, { values });
        delete drafts[p.id];
        toast(p.state === "stopped" ? T.saved : T.savedRestart);
        document.activeElement.blur(); await refresh(true);
      }),
    }, fields, h("button.main", { type: "submit" }, T.save))),
    connections(p),
    h("section.box.pad", null, h("h2", null, T.access), h("p.quiet.lead", null, T.accessCount(...counts(p)), " · ", h("a", { href: "#/access" }, T.accessWhat)), access(p)),
    h("section.box.pad", null, h("h2", null, T.addresses),
      remote ? line(T.publicAddr, remote, copyBtn(remote)) : h("div.line", null, h("span.label", null, T.publicAddr), h("span.quiet", null, T.noPublic)),
      line(T.localAddr, local, copyBtn(local)),
      h("div.buttons", null,
        h("button", { onclick: act(async () => { const r = await api(`plugins/${p.id}/token`, {}); await copy(r.token, T.tokenCopied); }) }, T.copyToken),
        h("button", { onclick: () => ask(T.resetToken, T.resetAsk, T.resetToken, async () => { const r = await api(`plugins/${p.id}/reset-token`, {}); await copy(r.token, T.tokenCopied); }) }, T.resetToken),
        h("button", { onclick: act(async () => { const r = await api(`plugins/${p.id}/test`, {}); toast(T.testOk(r.tools)); }), disabled: p.state !== "running" }, T.test))),
    h("section.box.pad", null, h("h2", null, T.logs), h("pre.log", { "data-log": p.id, tabIndex: 0 }, (logs[p.id] || []).join("\n") || T.noLogs)),
    h("section.box.pad", null, h("h2", null, T.source),
      h("p.from", null, T.from[from.kind || "hand"], from.url && [" ", h("code", null, from.url)], from.commit && [" ", h("code", null, from.commit.slice(0, 7))], from.kind !== "text" && p.version && ` · ${T.aVersion} ${p.version}`),
      h("div.buttons", null,
        fetched && h("button", { onclick: updatePlugin(p) }, p.update ? T.updateTo(p.update.version) : T.checkUpdate),
        own && !fetched && p.transport === "stdio" && h("button", { onclick: () => editCommand(p) }, T.editCommand),
        own && !fetched && from.kind !== "text" && h("button", { onclick: () => { way = "files"; go("add"); } }, T.newFiles),
        h("button.quiet", { onclick: () => ask(T.remove, T.removeAsk(p.name), T.remove, async () => { await api(`plugins/${p.id}/remove`, {}); go("plugins"); toast(T.removed); await refresh(true); }) }, T.remove))),
  ].filter(Boolean);
}
const counts = p => ["allow", "auto", "ask"].map(l => p.tools.filter(t => t.level === l).length);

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
  return h("ul.access", null, p.tools.map(row),
      h("li", null, h("div", null, h("b", null, T.otherTools), h("small", null, T.otherToolsHint)),
        pick("*", p.other === "ask" ? "" : p.other, { level: "ask", text: T.suggested(T.level.ask) }, T.otherTools)));
}

function accessPage() {
  return [head(T.tab.access), h("section.box.pad", null, h("dl.levels", null, ["allow", "auto", "ask", "off"].map(l => [h("dt", null, h(`span.level.${l}`, null, T.level[l])), h("dd", null, T.levelText[l])])), h("p.quiet", null, T.accessText)),
    state.plugins.map(p => { const e = h("details.box.group", { "data-id": p.id }, h("summary", null, face(p.state), h("h2", null, p.name), h("span.quiet", null, T.accessCount(...counts(p)))), access(p)); return e; })];
}

/* ---- calls that wait, and calls that were made ---- */

// waiting is a question in the same everyday words as the small window's.
function waiting(a) {
  const say1 = (answer, note) => act(async () => { await api(`asks/${a.id}`, { answer }); toast(note); await refresh(true); });
  const yes = [h("button.main", { onclick: say1("once", T.allowed1), disabled: true }, T.once), a.often && h("button", { onclick: say1("always", T.allowed1), disabled: true }, T.always)].filter(Boolean);
  setTimeout(() => yes.forEach(b => b.disabled = false), 1200); // against a click meant for what was here before
  const mark = ["plain", "care", "danger"][a.level], mind = (a.care || []).map(say);
  if (a.tooled && say(a.note)) mind.push(say(a.note).replace(/[。.]+$/, ""));
  return h(`section.question.${mark}`, { "data-ask": a.id, role: "alert" },
    h("p.wants", null, h("b", null, a.name), ` · ${T.wants(a.from)}`),
    h("ul.do", null, a.do.map(d => h("li", null, say(d)))),
    h("p.judged", null, h("span.mark", null, T.mark[mark]), " ", T.markNote(mark, a.unsure)),
    h("dl.facts", null, row(T.fFiles, say(a.files)), row(T.fNet, say(a.net)), row(T.fMind, mind.join(T.semi))),
    h("p.reason-said", null, a.reason ? [h("b", null, T.aiSays), a.reason, h("small", null, T.unproved)] : h("small", null, T.noReason)),
    h("p.quiet", null, a.tip ? say(a.tip) : a.often ? T.alwaysText(a.often.map(say)) : T.onceOnly),
    h("details.all", null, h("summary", null, T.everything), h("p.quiet", null, a.tool), a.why && h("ul", null, a.why.map(w => h("li", null, say(w)))), h("pre.args", { tabIndex: 0 }, a.text || T.noArgs)),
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
      h("summary", null, h("time", null, when(c.time)), h("b", null, `${names[c.plugin] || c.plugin} · ${c.tool}${c.from ? ` · ${c.from}` : ""}`), h("span", null, T.decision[c.decision] || c.decision), h("span.how", null, (T.status[c.status] || T.status.running) + (c.took >= 0.1 ? ` ${c.took.toFixed(1)}s` : ""))),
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

// what stands in the way of a plugin, if anything does
const trouble = p => [
  p.withdrawn && h("div.reason", null, h("b", null, p.state === "stopped" ? T.pulledOff : T.pulledOn), h("span", null, say(p.withdrawn))),
  reason(p),
  (p.missing || []).map(m => h("div.notice", null, m.install ? T.missing(m.command) : T.missingNoCmd(m.command),
    m.install && h("div.line", null, h("code", null, m.install), h("button.small", { onclick: act(() => copy(m.install)) }, T.copy)))),
  (p.checks || []).filter(c => !c.ok && p.state !== "stopped").map(c => h("div.notice", null, `${say(c.name)} · ${T.checkOff}`, say(c.hint) && h("span.quiet", null, " ", say(c.hint))))];

// onOff starts and stops a plugin.
function onOff(p) {
  const on = p.state !== "stopped", verb = p.connectOnly || (p.external && on) ? [T.connect, T.disconnect] : [T.start, T.stop];
  return p.supported && h("button.switch", { role: "switch", "aria-checked": String(on), "aria-label": `${verb[on ? 1 : 0]} ${p.name}`, title: verb[on ? 1 : 0],
    onclick: act(async () => { if (on) { await api(`plugins/${p.id}/stop`, {}); await refresh(); } else await start(p, "start"); }) });
}
const newer = p => p.update && h("button", { onclick: updatePlugin(p) }, T.updateTo(p.update.version));

function card(p) {
  return h(`article.plugin.${p.state}`, null,
    h("div.row", null,
      h("a.open", { href: "#/plugins/" + p.id }, face(p.state),
        h("div.who", null, h("h2", null, p.name, p.update && h("span.pill", null, T.hasNew)), h("p.state", null, statusLine(p)),
          h("p.last", null, p.last ? [T.lastCall, h("span", { "data-ago": p.last.time }, ago(p.last.time)), ` · ${p.last.tool} · ${outcome(p.last)}`] : say(p.description)))),
      newer(p), p.supported && h("button.copy", { onclick: act(() => connect(p)) }, T.copyForAI), onOff(p)),
    trouble(p));
}

function pluginPage(p) {
  const on = p.state !== "stopped";
  return [h("a.back", { href: "#/plugins" }, pixel("back", 2), T.tab.plugins),
    h(`div.head.one.${p.state}`, null, face(p.state), h("div.who", null, h("h1", null, p.name), h("p.state", null, statusLine(p))), h("span.grow"),
      newer(p), p.supported && h("button.copy", { onclick: act(() => connect(p)) }, T.copyForAI),
      on && !p.connectOnly && h("button", { onclick: act(() => start(p, "restart")) }, T.restart), onOff(p)),
    say(p.description) && h("p.quiet.about", null, say(p.description)),
    trouble(p).flat().some(Boolean) && h("section.box.plugin", null, trouble(p)),
    details(p)].flat().filter(Boolean);
}

/* ---- new versions ---- */

let later = localStorage.getItem("later") || "";

// Notes are written as a list with "- " in front of each line.
const notes = t => h("ul", null, say(t).split("\n").map(l => l.replace(/^[-*]\s+/, "").trim()).filter(Boolean).map(l => h("li", null, l)));

// release is the box about this program's own versions, or nothing.
function release() {
  const u = state.update;
  const seen = h("button", { onclick: act(async () => { await api("update/seen", {}); await refresh(true); }) }, T.ok);
  const page = h("a", { href: u.page, target: "_blank", rel: "noreferrer" }, T.releasePage);
  const install = force => act(async () => {
    const r = await api("update/install", { on: force === true });
    if (r.busy) return ask(T.updateNow, T.updateBusy, T.updateNow, () => install(true)());
    await refresh(true);
  });
  if (u.doing === "downloading") return h("section.box.release", null, h("h2", null, T.downloading(u.version)), h("progress", { max: u.size, value: u.got }), h("p.quiet", null, T.updateKeep));
  if (u.doing === "installing") return h("section.box.release", null, h("h2", null, T.updating(u.version)), h("p", null, T.updatingHint));
  if (u.done) return h("section.box.release", null, h("h2", null, T.updatedTo(u.done.to)), notes(u.done.notes), h("div.buttons", null, seen));
  const raw = t => t && t[""] && h("small.raw", null, t[""]);
  if (u.failed && (!u.version || u.failed.version === u.version)) return h("section.box.release", null, h("h2", null, T.notUpdated(u.failed.version)), h("p", null, say(u.failed.why)), raw(u.failed.why),
    h("div.buttons", null, u.version && h("button", { onclick: install() }, T.again), seen, page));
  if (!u.version || (later === u.version && !u.problem)) return null;
  return h("section.box.release", null, h("h2", null, T.newVersion(u.version), h("small", null, u.date)), notes(u.notes),
    u.problem && h("p", null, h("b", null, say(u.problem))), raw(u.problem),
    h("div.buttons", null, u.can && h("button.main.big", { onclick: install() }, u.problem ? T.again : T.updateNow),
      u.can && h("button", { onclick: () => { localStorage.setItem("later", later = u.version); render(true); } }, T.later), page),
    u.can && h("p.quiet", null, T.updateKeep));
}

// checkAll asks after this program and every plugin.
const checkAll = act(async e => {
  const b = e.currentTarget, text = b.textContent;
  b.textContent = T.checking;
  try {
    const r = await api("update/check", {});
    later = ""; localStorage.removeItem("later");
    await refresh(true);
    const u = state.update, n = r.plugins + (u.version ? 1 : 0), bad = [...(u.problem ? [`${state.name}：${say(u.problem)}`] : []), ...(r.failed || []).map(T.notAsked)];
    toast(bad.length ? bad.join("  ") : n ? T.foundNew(n) : T.allNew, bad.length > 0);
  } finally { b.textContent = text; }
});
const checked = () => {
  const git = state.plugins.some(p => p.source && ["git", "registry"].includes(p.source.kind)), t = state.update.checked;
  return h("p.quiet.look", null, t ? [T.checkedAt, h("span", { "data-ago": t }, ago(t))] : T.notChecked, !git && ` · ${T.noGit}`);
};
const updatePlugin = p => act(async () => { toast(T.fetchingNew); await preview(await api(`plugins/${p.id}/update`, {}), true); });

/* ---- the market ---- */

let shop = null, asked = "";
let wide = { asked: "" }, soon = 0; // what the catalogue holds for these words

// The catalogue is searched when somebody has stopped typing.
function lookWide() {
  clearTimeout(soon);
  const words = asked.trim();
  if (words === wide.asked) return;
  wide = { asked: words, busy: words.length > 1 };
  if (!wide.busy) return;
  const mine = wide;
  soon = setTimeout(async () => {
    try { Object.assign(mine, await api("catalogue?q=" + encodeURIComponent(words))); } catch (e) { mine.problem = e.message; }
    mine.busy = false;
    if (mine === wide && route()[0] === "market") drawMarket();
  }, 400);
}

// The search box stays while the list below is drawn again.
function marketPage(main) {
  const load = async how => { shop = await api("market" + how); if (route()[0] === "market") drawMarket(); };
  const again = act(async e => { const b = e.currentTarget; b.textContent = T.checking; try { await load("?now"); toast(shop.problem ? T.mOffline : T.mFresh, !!shop.problem); } finally { b.textContent = T.mAgain; } });
  main.replaceChildren(head(T.tab.market, h("p", null, T.mText), h("button", { onclick: again }, T.mAgain)),
    h("input.search", { type: "search", placeholder: T.mSearch, "aria-label": T.mSearch, value: asked, spellcheck: false, autocomplete: "off", oninput: e => { asked = e.target.value; lookWide(); drawMarket(); } }),
    h("div", { id: "shop" }));
  drawMarket();
  load("").then(() => load("?look")).catch(() => {});
}

const system = { windows: "Windows", linux: "Linux", macos: "macOS" };

function listing(l) {
  const p = l.plugin, here = state.plugins.find(x => l.wide ? x.source && x.source.url === l.key : x.id === p.id);
  const get = act(async e => {
    const b = e.currentTarget, text = b.textContent;
    b.textContent = T.mGetting;
    try {
      if (l.wide) await preview(await api("install/catalogue", { id: l.key }), false, T.wRegistry(l.by));
      else await preview(await api("install/market", { id: l.key }), false, !l.tried && T.wStranger(l.by));
    } finally { b.textContent = text; }
    drawMarket();
  });
  return h("details.item", { "data-id": l.key, open: shown.has(l.key), ontoggle: e => { e.target.open ? shown.add(l.key) : shown.delete(l.key); } },
    h("summary.row", null, face(l.installed && here ? here.state : "stopped"),
      h("div.who", null, h("h2", null, p.name), h("p", null, say(p.description) || T.mNoWords),
        h("p.last", null, [l.tried ? p.author || l.by : l.repo, p.license || (l.wide ? "" : T.mNoLicense), l.stars > 0 && `★ ${l.stars}`].filter(Boolean).join(" · "))),
      l.installed ? h("a.pill.on", { href: "#/plugins/" + (here || p).id }, T.mHere)
        : h("button", { onclick: e => { e.preventDefault(); get(e); }, disabled: !l.supported || !!l.taken }, l.supported ? T.mGet : T.mNotHere)),
    h("div.more", null, h("dl", null,
      row(T.aCommand, l.command && readable(l.command.join(" "), p.settings)),
      row(T.mNeeds, (p.needs || []).map(n => n.command).join("  ")),
      row(T.fill, (p.settings || []).map(s => say(s.label)).join("　")),
      row(T.aAuthor, l.tried && p.author), row(T.aVersion, p.version),
      l.tried && row(T.mTried, `${l.tried.date} · ${l.tried.systems.map(s => system[s] || s).join(", ")}${l.tried.note ? "\n" + say(l.tried.note) : ""}`)),
      l.wide && h("p.quiet", null, T.wLicense),
      l.taken && h("p.warn", null, T.mTaken(l.taken)), l.loose && h("p.warn", null, T.wLoose),
      h("p.quiet", null, h("a", { href: l.url, target: "_blank", rel: "noreferrer" }, l.wide ? T.wPackage : T.mSource), p.homepage && [" · ", h("a", { href: p.homepage, target: "_blank", rel: "noreferrer" }, T.mHome)])));
}
const shown = new Set();

function drawMarket() {
  const box = document.getElementById("shop");
  if (!box) return;
  if (!shop) return box.replaceChildren(h("p.busy", null, T.reading));
  // What the program knows about its plugins is newer than what the list said.
  const at = shop.plugins.map(l => ({ ...l, installed: l.installed && state.plugins.some(p => p.id === l.plugin.id), taken: state.plugins.some(p => p.id === l.plugin.id) && l.taken }));
  const words = asked.toLowerCase().split(/\s+/).filter(Boolean);
  const text = l => [l.key, l.plugin.id, l.plugin.name, l.plugin.author, ...Object.values(typeof l.plugin.description === "string" ? { x: l.plugin.description } : l.plugin.description || {})].join(" ").toLowerCase();
  const found = at.filter(l => words.every(w => text(l).includes(w)));
  const part = (title, hint, list, none) => h("section.shop", null, h("h2", null, title), h("p.quiet", null, hint), list.length ? h("div.box", null, list.map(listing)) : none && h("p.box.pad.quiet", null, none));
  const ours = found.filter(l => l.tried), others = found.filter(l => !l.tried);
  box.replaceChildren(...[
    (ours.length || !words.length) && part(T.mOurs, T.mOursHint, ours),
    (others.length || !words.length) && part(T.mOthers, T.mOthersHint, others, T.mNobody),
    ...all(found.length),
    h("p.quiet.look", null, shop.from === "builtin" ? T.mBuiltin : [shop.from === "github" ? T.mDirect : T.mMade, h("span", { "data-ago": shop.made }, ago(shop.made))],
      " · ", h("a", { href: `https://github.com/Gsxcheng/axonport/blob/main/docs/${LANG === "zh" ? "publish.md" : "publish.en.md"}`, target: "_blank", rel: "noreferrer" }, T.mPublish)),
  ].filter(Boolean));
}

// all is the catalogue below what the market itself has.
function all(above) {
  const w = wide, words = asked.trim().length > 1;
  const list = (w.plugins || []).map(l => ({ ...l, wide: true, installed: state.plugins.some(p => p.source && p.source.kind === "registry" && p.source.url === l.key) }));
  const note = !words ? T.wAsk : w.busy ? T.wBusy : w.problem ? w.problem : list.length ? "" : above ? T.wNone : T.mNothing;
  return [h("section.shop", null, h("h2", null, T.wTitle), h("p.quiet", null, T.wHint),
    note ? h("p.box.pad.quiet", { role: "status" }, note) : h("div.box", null, list.map(listing)),
    !note && h("p.quiet.look", null, T.wFound(list.length, w.found, w.all), " · ", T.mMade, h("span", { "data-ago": w.made }, ago(w.made))))];
}

/* ---- adding and updating ---- */

let way = "text";

function editCommand(p) {
  const box = h("textarea", { rows: 3, spellcheck: false });
  api(`plugins/${p.id}/command`).then(r => { box.value = r.text; });
  dialog(T.editTitle(p.name), h("div", null, h("p", null, T.editText), field(T.fCommand, box)), async () => { await preview(await api("install/text", { text: box.value, id: p.id })); }, T.next);
}

// preview shows a plugin that came in, before anything of it is in place.
async function preview(v, update, caution) {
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
  if (update && v.replaces.same) { // the click was for this, and it asks for nothing new
    await api(`stages/${v.stage}/install`, { digest: v.digest, values: {} });
    toast(T.updated);
    return refresh(true);
  }
  const values = {}, r = v.replaces, warn = [
    caution, !v.supported && T.unsupported, r && r.moved && T.wMoved(r.name), v.loose && T.wLoose,
  ].filter(Boolean);
  let done = false;
  const d = dialog(r ? T.updateTitle(r.name) : T.installTitle(v.name), h("div", null,
    h("p", null, r ? T.updateText : T.approveText),
    v.withdrawn && h("p.warn.bad", null, h("b", null, T.pulledOn), " ", say(v.withdrawn)),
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
      if (route()[1] !== x.id) go("plugins/" + x.id);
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
  return [head(T.addTitle, h("p", null, T.addText)), h("section.box.pad", null,
    h("div.kinds", null, kind("text", T.wayText, T.wayTextHint), kind("files", T.wayFiles, T.wayFilesHint), kind("git", T.wayGit, T.wayGitHint)),
    parts.text, parts.files, parts.git, busy),
  h("p.quiet.look", null, T.lookInMarket, " ", h("a", { href: "#/market" }, T.tab.market))];
}

const themes = ["", "light", "dark"];
function theme(t) { if (t) document.documentElement.dataset.theme = t; else delete document.documentElement.dataset.theme; }
theme(localStorage.getItem("theme"));

function settingsPage() {
  const f = { publicBase: state.publicBase, rootPlugin: (state.plugins.find(p => p.root) || {}).id || "" }, n = { ...state.network }, u = state.update;
  const choose = (list, now, set) => h("select", { onchange: act(e => set(e.target.value)) }, list.map(([v, text]) => h("option", { value: v, selected: v === now }, text)));
  return [head(T.sTitle), h("section.box.pad", null, h("h2", null, T.sPublicTitle),
    h("form", { onsubmit: act(async e => { e.preventDefault(); await api("settings", f); toast(T.saved); await refresh(true); }) },
      field(T.sPublic, h("input", { value: f.publicBase, placeholder: "https://mcp.example.com", spellcheck: false, oninput: e => { f.publicBase = e.target.value; } }), T.sPublicHint),
      field(T.sRoot, h("select", { onchange: e => { f.rootPlugin = e.target.value; } }, h("option", { value: "" }, T.sNone),
        state.plugins.map(p => h("option", { value: p.id, selected: p.id === f.rootPlugin }, p.name))), T.sRootHint),
      h("button.main", { type: "submit" }, T.save))),
    h("section.box.pad", null, h("h2", null, T.uTitle),
      field(T.uMode, choose([["tell", T.uTell], ...(u.can ? [["auto", T.uAuto]] : []), ["off", T.uOff]], u.mode, async v => { await api("update/mode", { which: v }); toast(T.saved); await refresh(); }), T.uModeHint),
      h("div.buttons", null, h("button", { onclick: checkAll }, T.checkAll)), checked()),
    h("section.box.pad", null, h("h2", null, T.nTitle),
      h("form", { onsubmit: act(async e => { e.preventDefault(); await api("network", { network: n }); toast(T.savedRestart); await refresh(true); render(true); }) },
        field(T.nProxy, h("input", { value: n.proxy || "", placeholder: "127.0.0.1:7890", spellcheck: false, "data-key": "proxy", oninput: e => { n.proxy = e.target.value; } }), T.nProxyHint),
        field(T.nPrefix, h("input", { value: n.prefix || "", placeholder: "https://…/", spellcheck: false, "data-key": "prefix", oninput: e => { n.prefix = e.target.value; } }), T.nPrefixHint),
        h("label.toggle", null, h("input", { type: "checkbox", checked: !!n.china, onchange: e => { n.china = e.target.checked; } }), T.nChina),
        h("div.buttons", null, h("button", { type: "submit" }, T.save)))),
    h("section.box.pad", null, h("h2", null, T.tab.program),
      field(T.look, choose(themes.map(t => [t, T.theme[t]]), localStorage.getItem("theme") || "", v => { v ? localStorage.setItem("theme", v) : localStorage.removeItem("theme"); theme(v); })),
      state.canLoginStart && toggle(T.sLogin, state.loginStart, on => api("login-start", { on })),
      h("div.buttons", null,
        h("button", { onclick: act(() => api("open-folder", { which: "plugins" })) }, T.openFolder),
        h("button", { onclick: act(() => api("open-folder", { which: "data" })) }, T.dataFolder),
        h("button", { onclick: act(async () => { await api("rescan", {}); toast(T.rescanned); await refresh(true); }) }, T.rescan),
        h("button.quiet", { onclick: () => ask(T.quit, T.quitAsk, T.quit, async () => { await api("quit", {}); dead = true; message(T.gone, T.goneHint); }) }, T.quit))),
    h("p.quiet", null, `${state.name} ${state.version} · `, h("a", { href: "third-party.txt", target: "_blank" }, T.licenses), state.denied > 0 && ` · ${T.denied(state.denied)}`)];
}

/* ---- page ---- */

// The bar on the left holds the parts of the page.
const TABS = ["plugins", "market", "add", "access", "calls", "settings"];
const route = () => { const [v, id] = location.hash.replace(/^#\/?/, "").split("/"); return TABS.includes(v) ? [v, v === "plugins" && state.plugins.some(p => p.id === id) ? id : ""] : ["plugins", ""]; };
function go(v) { location.hash = "/" + v; render(true); }
addEventListener("hashchange", () => { if (state && !dead) { refresh(true).catch(() => {}); window.scrollTo(0, 0); } });

function health() {
  const bad = state.plugins.filter(p => p.state === "failed" || p.state === "retrying"), on = state.plugins.filter(p => p.state === "running").length;
  if (state.mcpError) return ["bad", T.mcpOff, 1];
  if (bad.length) return ["bad", T.someBad(bad.map(p => p.name)), bad.length];
  return [on ? "ok" : "", on ? T.allFine(on) : T.noneOn, 0];
}

const head = (title, below, ...right) => h("div.head", null, h("div", null, h("h1", null, title), below), h("span.grow"), right);

function side() {
  const [now] = route(), [, , bad] = health(), u = state.update;
  const item = t => h("a", { href: "#/" + t, "aria-current": t === now ? "page" : null, title: T.tab[t] }, pixel(t, 1.5), h("span", null, T.tab[t]), t === "plugins" && bad > 0 && h("em", null, bad));
  const logo = h("img", { src: "icon.svg", alt: "", width: 40, height: 40 });
  return h("aside.side", null, h("a.brand", { href: "#/plugins", "aria-label": state.name }, logo, pixel("word", 2)),
    h("nav", null, item("plugins"), item("market"), item("add"), h("span.group", null, T.tab.control), item("access"), item("calls"), h("span.group", null, T.tab.program), item("settings")),
    h("div.foot", null, u.version && !u.done && h("a.new", { href: "#/plugins", title: T.isOut(u.version), onclick: () => { later = ""; localStorage.removeItem("later"); if (route()[0] === "plugins") render(true); } }, h("span", null, T.isOut(u.version))), h("b", null, state.version)));
}

function render(force) {
  const [name, id] = route(), next = name + "/" + id, bar = side();
  const old = $app.querySelector(".side");
  if (!old) $app.replaceChildren(bar, h("main", { id: "page" }, h("div", { id: "asks" }), h("div", { id: "view" })));
  else if (old.outerHTML !== bar.outerHTML) old.replaceWith(bar);
  renderAsks();
  const main = document.getElementById("view"), changed = next !== view;
  view = next;
  if (name === "plugins" || name === "access") return live(main, changed || force, () => id ? pluginPage(state.plugins.find(p => p.id === id)) : name === "access" ? accessPage() : pluginsPage());
  if (name === "calls") {
    if (changed) main.replaceChildren(head(T.record), h("section.box.pad", null, h("p.quiet.lead", null, T.recordText), h("div", { id: "calls" })));
    return calls(changed).catch(() => {});
  }
  if (name === "market") return changed ? marketPage(main) : drawMarket();
  // The other two hold forms, which stay as they are while someone fills them in.
  if (changed || force) main.replaceChildren(...[name === "add" ? addPage() : settingsPage()].flat(Infinity).filter(Boolean));
}

// live draws a page that follows the state, and keeps what its reader does:
// forms that have the keyboard, what is folded out, and where logs stand.
function live(main, force, make) {
  const focus = document.activeElement;
  if (!force && focus && main.contains(focus) && /INPUT|TEXTAREA|SELECT/.test(focus.tagName) && focus.type !== "checkbox") return;
  const scroll = {}, y = window.scrollY, shown = [...main.querySelectorAll("details[open][data-id]")].map(d => d.dataset.id);
  main.querySelectorAll("[data-log]").forEach(l => { scroll[l.dataset.log] = l.scrollTop + l.clientHeight >= l.scrollHeight - 8 ? -1 : l.scrollTop; });
  main.replaceChildren(...make().flat(Infinity).filter(Boolean));
  shown.forEach(id => { const d = main.querySelector(`details[data-id="${id}"]`); if (d) d.open = true; });
  main.querySelectorAll("[data-log]").forEach(l => { const s = scroll[l.dataset.log]; l.scrollTop = s == null || s === -1 ? l.scrollHeight : s; });
  window.scrollTo(0, y);
}

function pluginsPage() {
  const reserved = /10013|forbidden/.test(state.mcpError), [mood, text] = health();
  return [head(T.tab.plugins, h(`p.status.${mood || "none"}`, { role: "status" }, h("span", null, "STATUS"), h("i.dot"), text),
      state.plugins.length > 0 && h("button", { onclick: checkAll, disabled: state.looking || state.update.doing === "checking" }, T.checkAll),
      h("button.main", { onclick: () => go("add") }, T.addTitle)),
    release(),
    state.mcpError && h("section.box.release", null, h("h2", null, reserved ? T.portReserved(state.mcpAddr) : T.portTaken(state.mcpAddr)), h("p", null, reserved ? T.portReservedHint : T.portHint), h("small.raw", null, state.mcpError)),
    h("section.box", null, state.plugins.length ? state.plugins.map(p => { const c = card(p); c.dataset.id = p.id; return c; })
      : h("div.empty", null, face("stopped"), h("h2", null, T.empty), h("p.quiet", null, T.emptyHint), h("button.main", { onclick: () => go("add") }, T.tab.add)),
      (state.broken || []).map(b => h("article.plugin.failed", null, h("div.row", null, face("failed"), h("div.who", null, h("h2", null, b.folder), h("p.state", null, `${T.broken}：${b.error}`)))))),
    state.plugins.length > 0 && checked()];
}

let last = "";
async function refresh(force) {
  const next = await api("state");
  if (!state) state = next;
  const id = route()[1];
  if (id) try { logs[id] = await api("logs/" + id); } catch { }
  const now = JSON.stringify([next, logs[id]]);
  if (dead || (!force && now === last)) return;
  last = now; state = next;
  document.title = (state.asks.length ? `(${state.asks.length}) ` : "") + state.name;
  render(force && (route()[0] === "plugins" || route()[0] === "access"));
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
