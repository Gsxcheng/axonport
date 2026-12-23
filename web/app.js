"use strict";
const $app = document.getElementById("app"), $toast = document.getElementById("toast");
let session = sessionStorage.getItem("s") || "", state = null, dead = false;
const open = new Set(), logs = {};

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
  el.append(...kids.flat().filter(k => k != null && k !== false));
  return el;
}

async function api(path, body) {
  let r;
  try {
    r = await fetch("/api/" + path, {
      method: body ? "POST" : "GET", headers: { "X-Session": session, "Content-Type": "application/json" },
      body: body ? JSON.stringify(body) : undefined,
    });
  } catch { if (!dead) message(T.noSession, T.noSessionHint); dead = true; throw new Error("offline"); }
  const j = await r.json();
  if (r.status === 401) { dead = true; message(T.noSession, T.noSessionHint); throw new Error("session"); }
  if (r.status === 409 && j.approve) return j;
  if (!r.ok) throw new Error(j.error || r.status);
  return j;
}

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

function message(title, hint) {
  $app.replaceChildren(h("main.message", null, h("h1", null, title), hint && h("p", null, hint)));
}

function dialog(title, body, go, label, danger) {
  const d = h("dialog", { onclose: () => d.remove() },
    h("form", { method: "dialog", onsubmit: act(async e => { e.preventDefault(); if (await go(d) !== false) d.close(); }) },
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
  await refresh();
}

function approve(p, a) {
  const row = (k, v) => v && [h("dt", null, k), h("dd", null, v)];
  const env = Object.entries(a.env || {}).map(([k, v]) => `${k}=${v}`).join("\n");
  dialog(a.changed ? T.approveChanged(p.name) : T.approveTitle(p.name),
    h("div", null, h("p", null, T.approveText),
      h("dl", null, row(T.aCommand, a.command && a.command.join(" ") + (env ? "\n" + env : "")), row(T.aURL, a.url),
        row(T.aFolder, a.folder), row(T.aSource, a.source), row(T.aVersion, a.version), row(T.aLicense, a.license), row(T.aFree, (a.free || []).join("  ")), row(T.aAuto, (a.auto || []).join("  ")))),
    () => start(p, "start", a.digest), T.approveGo);
}

function statusLine(p) {
  if (!p.supported) return T.unsupported;
  if (p.state === "running") return [T.running, T.toolCount(p.tools.filter(t => t.level !== "off").length), p.external && !p.connectOnly && T.external].filter(Boolean).join(" · ");
  if (p.state === "starting" && Date.now() / 1000 - p.since > 8) return T.startingLong;
  if (p.state === "waiting") return p.detail === "file" ? T.waitFile(p.arg) : T.waitPort(p.arg);
  if (p.state === "failed" && p.detail === "folder") return T.noFolder(p.arg);
  if (p.state === "failed" && p.detail === "setting") return T.needSetting(say((p.settings.find(s => s.key === p.arg) || {}).label) || p.arg);
  if (p.state === "failed" || p.state === "retrying") return p.missing ? T.failed : `${T[p.state]}：${p.arg}`;
  return T[p.state];
}

const line = (label, value, ...buttons) => h("div.line", null, h("span.label", null, label), h("code", null, value), ...buttons);

function details(p) {
  const local = state.mcpAddr ? `http://${state.mcpAddr}/${p.id}/mcp` : "";
  const remote = state.publicBase && `${state.publicBase}/${p.id}/mcp`;
  const copyBtn = v => h("button.small", { onclick: act(() => copy(v)) }, T.copy);
  const values = {};
  const fields = (p.settings || []).map(s => field(say(s.label) || s.key, h("input", {
    type: s.secret ? "password" : "text", value: s.value || "", autocomplete: "off", spellcheck: false,
    placeholder: s.secret ? (s.set ? T.secretSet : "") : /\$\{/.test(s.default || "") ? "" : s.default || (s.required ? T.required : ""),
    oninput: e => { values[s.key] = e.target.value; },
  }), say(s.hint)));
  return h("div.details", null,
    h("section", null,
      remote ? line(T.publicAddr, remote, copyBtn(remote)) : h("div.line", null, h("span.label", null, T.publicAddr), h("span.quiet", null, T.noPublic)),
      line(T.localAddr, local, copyBtn(local)),
      h("div.buttons", null,
        h("button", { onclick: act(async () => { const r = await api(`plugins/${p.id}/token`, {}); await copy(r.token, T.tokenCopied); }) }, T.copyToken),
        h("button", { onclick: act(async () => { const r = await api(`plugins/${p.id}/test`, {}); toast(T.testOk(r.tools)); }), disabled: p.state !== "running" }, T.test),
        p.state !== "stopped" && !p.connectOnly && h("button", { onclick: act(() => start(p, "restart")) }, T.restart))),
    fields.length > 0 && h("section", null, h("h3", null, T.config), h("form", {
      onsubmit: act(async e => {
        e.preventDefault();
        await api(`plugins/${p.id}/settings`, { values });
        toast(p.state === "stopped" ? T.saved : T.savedRestart);
        document.activeElement.blur(); await refresh(true);
      }),
    }, fields, h("button", { type: "submit" }, T.save))),
    access(p),
    h("section", null, h("h3", null, T.logs), h("pre.log", { "data-log": p.id, tabIndex: 0 }, (logs[p.id] || []).join("\n") || T.noLogs)),
    h("div.foot", null,
      toggle(T.autostart, p.autostart, on => api(`plugins/${p.id}/autostart`, { on })),
      h("span.grow"),
      h("button.link", { onclick: () => ask(T.resetToken, T.resetAsk, T.resetToken, async () => { const r = await api(`plugins/${p.id}/reset-token`, {}); await copy(r.token, T.tokenCopied); }) }, T.resetToken),
      h("button.link", { onclick: () => ask(T.remove, T.removeAsk(p.name), T.remove, async () => { await api(`plugins/${p.id}/remove`, {}); open.delete(p.id); await refresh(true); }) }, T.remove)));
}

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

async function record() {
  const list = await api("calls"), pad = n => String(n).padStart(2, "0");
  const when = ms => { const d = new Date(ms); return `${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`; };
  const item = c => {
    const pre = h("pre.args");
    return h(`details.call.${c.status || "running"}`, { ontoggle: act(async e => { if (e.target.open && !pre.textContent) pre.textContent = (await api("calls/" + c.id)).text || T.noArgs; }) },
      h("summary", null, h("time", null, when(c.time)), h("b", null, `${c.plugin} · ${c.tool}`), h("span", null, T.decision[c.decision] || c.decision), h("span.how", null, (T.status[c.status] || T.status.running) + (c.took >= 0.1 ? ` ${c.took.toFixed(1)}s` : ""))),
      c.detail && h("p.quiet", null, c.detail), pre);
  };
  const d = dialog(T.record, h("div.record", null, h("p", null, T.recordText), list.length ? list.map(item) : h("p.quiet", null, T.noRecord)), async () => {}, T.close);
  d.classList.add("wide");
  d.querySelector(".actions .plain").remove();
}

const field = (label, input, hint) => h("label.field", null, h("span", null, label), input, hint && h("small", null, hint));
const toggle = (label, on, set) => h("label.toggle", null,
  h("input", { type: "checkbox", checked: on, onchange: act(async e => { await set(e.target.checked); await refresh(); }) }), label);

function card(p) {
  const on = p.state !== "stopped", isOpen = open.has(p.id);
  const verb = p.connectOnly || (p.external && on) ? [T.connect, T.disconnect] : [T.start, T.stop];
  const glyph = h("div.socket"); glyph.innerHTML = SOCKET; // a constant, see above
  return h(`article.plugin.${p.state}`, null,
    h("div.row", null, glyph,
      h("div.who", null, h("h2", null, p.name), h("p", null, say(p.description)), h("p.state", null, statusLine(p))),
      p.supported && (on
        ? h("button.big", { onclick: act(async () => { await api(`plugins/${p.id}/stop`, {}); await refresh(); }) }, verb[1])
        : h("button.big.main", { onclick: act(() => start(p, "start")) }, verb[0])),
      h("button.small.more", { "aria-expanded": String(isOpen), onclick: act(async () => { isOpen ? open.delete(p.id) : open.add(p.id); await refresh(true); }) }, isOpen ? T.less : T.more)),
    (p.missing || []).map(m => h("div.notice", null, m.install ? T.missing(m.command) : T.missingNoCmd(m.command),
      m.install && h("div.line", null, h("code", null, m.install), h("button.small", { onclick: act(() => copy(m.install)) }, T.copy)))),
    (p.checks || []).map(c => h(`div.check.${c.ok ? "ok" : "off"}`, null, `${say(c.name)} · ${c.ok ? T.checkOn : T.checkOff}`, !c.ok && on && say(c.hint) && h("span.quiet", null, say(c.hint)))),
    isOpen && details(p));
}

/* ---- dialogs ---- */

function addPlugin() {
  const f = { transport: "stdio" };
  const input = (k, props) => h(props && props.rows ? "textarea" : "input", { spellcheck: false, autocomplete: "off", ...props, oninput: e => { f[k] = e.target.value; } });
  const id = input("id", { required: true, pattern: "[a-z0-9][a-z0-9\\-]*" });
  const name = h("input", { required: true, autocomplete: "off", oninput: e => {
    f.name = e.target.value;
    if (!id.dataset.own) f.id = id.value = f.name.toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-+|-+$/g, "").slice(0, 40);
  } });
  id.addEventListener("input", () => { id.dataset.own = "1"; });
  const parts = { stdio: h("div", null, field(T.fCommand, input("command", { placeholder: "uvx" })), field(T.fArgs, input("args", { rows: 3, placeholder: "some-mcp-server==1.0.0" })), field(T.fEnv, input("env", { rows: 2 }), T.fEnvHint)),
    http: h("div", { hidden: true }, field(T.fURL, input("url", { placeholder: "http://127.0.0.1:8000/mcp" })), field(T.fToken, input("token", { type: "password" }), T.fTokenHint)) };
  const kind = (k, label, hint) => h("label.kind", null, h("input", { type: "radio", name: "kind", checked: k === "stdio", onchange: () => {
    f.transport = k; for (const n in parts) parts[n].hidden = n !== k;
  } }), h("span", null, h("b", null, label), h("small", null, hint)));
  const lines = s => (s || "").split("\n").map(x => x.trim()).filter(Boolean);
  dialog(T.addTitle, h("div", null,
    h("p", null, T.addText, " ", h("button.link", { type: "button", onclick: act(() => api("open-folder", { which: "plugins" })) }, T.openFolder)),
    h("div.kinds", null, kind("stdio", T.kindStdio, T.kindStdioHint), kind("http", T.kindHTTP, T.kindHTTPHint)),
    field(T.fName, name), field(T.fId, id, T.fIdHint), parts.stdio, parts.http), async () => {
    const m = { schema: 1, id: f.id, name: f.name, version: "0.1.0", transport: f.transport };
    if (f.transport === "stdio") {
      m.run = { command: (f.command || "").trim(), args: lines(f.args), env: Object.fromEntries(lines(f.env).map(x => { const i = x.indexOf("="); return i < 0 ? [x, ""] : [x.slice(0, i).trim(), x.slice(i + 1).trim()]; })) };
    } else {
      m.http = { url: (f.url || "").trim() };
      if (f.token) {
        m.http.headers = { Authorization: "Bearer ${set:token}" };
        m.settings = [{ key: "token", label: "Token", secret: true }];
      }
    }
    await api("plugins", { manifest: m });
    if (f.token) await api(`plugins/${m.id}/settings`, { values: { token: f.token } });
    open.add(m.id);
    toast(T.created);
    await refresh(true);
  }, T.create);
}

function settings() {
  const f = { publicBase: state.publicBase, rootPlugin: (state.plugins.find(p => p.root) || {}).id || "" };
  const d = dialog(T.sTitle, h("div", null,
    field(T.sPublic, h("input", { value: f.publicBase, placeholder: "https://mcp.example.com", spellcheck: false, oninput: e => { f.publicBase = e.target.value; } }), T.sPublicHint),
    field(T.sRoot, h("select", { onchange: e => { f.rootPlugin = e.target.value; } }, h("option", { value: "" }, T.sNone),
      state.plugins.map(p => h("option", { value: p.id, selected: p.id === f.rootPlugin }, p.name))), T.sRootHint),
    state.canLoginStart && toggle(T.sLogin, state.loginStart, on => api("login-start", { on })),
    h("div.buttons", null,
      h("button", { type: "button", onclick: act(() => api("open-folder", { which: "data" })) }, T.dataFolder),
      h("button", { type: "button", onclick: () => { d.close(); ask(T.quit, T.quitAsk, T.quit, async () => { await api("quit", {}); dead = true; message(T.gone); }); } }, T.quit))),
    async () => { await api("settings", f); toast(T.saved); await refresh(true); }, T.save);
}

/* ---- page ---- */

function render() {
  const focus = document.activeElement;
  // Leave a form alone while someone is typing in it.
  if (focus && $app.contains(focus) && /INPUT|TEXTAREA|SELECT/.test(focus.tagName) && focus.type !== "checkbox") return;
  const scroll = {}, y = window.scrollY, shown = new Set([...$app.querySelectorAll("details[open]")].map(d => d.closest("article").dataset.id));
  $app.querySelectorAll("[data-log]").forEach(l => { scroll[l.dataset.log] = l.scrollTop + l.clientHeight >= l.scrollHeight - 8 ? -1 : l.scrollTop; });
  const reserved = /10013|forbidden/.test(state.mcpError);
  $app.replaceChildren(
    h("header", null, h("img", { src: "icon.svg", alt: "" }), h("h1", null, state.name),
      h(`span.port.${state.mcpError ? "bad" : "ok"}`, null, state.mcpError ? T.mcpOff : T.mcpOn(state.mcpAddr)),
      h("span.grow"),
      h("button", { onclick: act(record) }, T.record), h("button", { onclick: addPlugin }, T.add), h("button", { onclick: settings }, T.settings)),
    h("main", null,
      state.mcpError && h("div.banner", null, h("b", null, reserved ? T.portReserved(state.mcpAddr) : T.portTaken(state.mcpAddr)), h("span", null, reserved ? T.portReservedHint : T.portHint), h("small", null, state.mcpError)),
      state.plugins.length ? state.plugins.map(p => { const c = card(p); c.dataset.id = p.id; return c; })
        : h("div.empty", null, h("b", null, T.empty), h("p", null, T.emptyHint)),
      (state.broken || []).map(b => h("article.plugin.failed", null, h("div.row", null, h("div.who", null, h("h2", null, b.folder), h("p.state", null, `${T.broken}：${b.error}`)))))),
    h("footer", null, h("button.link", { onclick: act(async () => { await api("rescan", {}); await refresh(true); }) }, T.rescan),
      h("button.link", { onclick: act(() => api("open-folder", { which: "plugins" })) }, T.openFolder),
      h("span.grow"), state.denied > 0 && h("span", null, T.denied(state.denied)), h("span", null, "v" + state.version)));
  shown.forEach(id => { const d = $app.querySelector(`article[data-id="${id}"] details`); if (d) d.open = true; });
  $app.querySelectorAll("[data-log]").forEach(l => { const s = scroll[l.dataset.log]; l.scrollTop = s == null || s === -1 ? l.scrollHeight : s; });
  window.scrollTo(0, y);
}

let last = "";
async function refresh(force) {
  const next = await api("state");
  await Promise.all([...open].map(async id => { try { logs[id] = await api("logs/" + id); } catch { open.delete(id); } }));
  const now = JSON.stringify([next, [...open].map(id => logs[id])]);
  if (!force && now === last) return;
  last = now; state = next; document.title = (state.asks.length ? `(${state.asks.length}) ` : "") + state.name;
  if (!dead) renderAsks();
  if (!dead) render();
}

(async () => {
  document.documentElement.lang = LANG === "zh" ? "zh-CN" : "en";
  const ticket = location.hash.slice(1);
  if (ticket) {
    history.replaceState(null, "", "/");
    const r = await fetch("/api/session", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ ticket }) });
    if (r.ok) sessionStorage.setItem("s", session = (await r.json()).session);
  }
  if (!session) return message(T.noSession, T.noSessionHint);
  await refresh(true).catch(() => {});
  setInterval(() => document.querySelectorAll("[data-until]").forEach(e => { e.textContent = T.askLeft(left(+e.dataset.until)); }), 1000);
  setInterval(() => { if (!dead && !document.hidden) refresh().catch(() => {}); }, 1500);
})();
