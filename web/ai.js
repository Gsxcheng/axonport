"use strict";
/* The page that connects AI programs. The first time it is also the guide:
   connect one, turn on a plugin, and see that it works. */

let ais = null, aiNow = "", aiMore = false;
// The letters and the color of each, and whether it lives in a terminal.
const LOOKS = {
  "claude-desktop": ["Cl", "media"], codex: ["GPT", "web"], "claude-code": ["CC", "ai", 1], antigravity: ["AG", "system"], workbuddy: ["WB", "chat"],
  cursor: ["GB", "dev"], copilot: ["VS", "data"], gemini: ["Ge", "docs", 1], codebuddy: ["CB", "dev"], trae: ["Tr", "media"], qoder: ["Qo", "web"], "qoder-cli": ["Q>", "web", 1],
  kimi: ["Ki", "data", 1], qwen: ["Qw", "chat", 1], opencode: ["OC", "system", 1], cherry: ["Ch", "docs"],
};
const FIRST = ["claude-desktop", "codex", "claude-code", "antigravity", "workbuddy"]; // these have a tab of their own
const PICKS = [["blender", "Blender", "design"], ["excel", "Excel", "docs"], ["filesystem", "", "system"]];
const nameOf = a => a.known ? T.ais[a.id][0] : a.name;
const lookOf = a => LOOKS[a.id] || [a.name.slice(0, 2), "other"];
const letters = a => pictured(h(`span.tile.mono.k-${lookOf(a)[1]}`, { "aria-hidden": "true" }, lookOf(a)[0]), a.icon);
const pasted = a => !a.known || a.paste;
const shortOf = a => a.known && T.gShort[a.id] || nameOf(a);
// What the user still has to do in the other program, we only know as done when
// it comes.
const linked = a => a.on && (a.met || !a.bundle && !pasted(a));

// connectAI shows what will be written where before anything is.
const copyFor = a => act(async () => copy((await api(`ais/${a.id}/text`)).text, T.aPasted));
const connectAI = a => act(async () => {
  if (a.paste) { await api(`ais/${a.id}/connect`, {}); await copyFor(a)(); return refresh(true); }
  const n = nameOf(a), v = a.bundle ? null : await api(`ais/${a.id}/plan`);
  dialog(T.aTitle(n), h("div", null, a.bundle ? [h("p", null, T.aBundle), h("p.quiet", null, T.aBundleUndo)]
    : [h("p", null, T.aText(n)), h("dl", null, row(T.aFile, v.file), row(T.aAdds, v.text), row(T.aOld, v.replaces)), h("p.quiet", null, T.aUndo)]),
  async () => {
    await api(`ais/${a.id}/connect`, {});
    toast(a.bundle ? T.aBundleDone : T.aDone(n));
    await refresh(true);
  }, a.bundle ? T.aBundleGo : T.aGo);
});

const cutAI = a => ask(T.aCut, a.bundle ? T.aCutBundle : T.aCutAsk(nameOf(a)), T.aCut, async () => { await api(`ais/${a.id}/disconnect`, {}); toast(T.aGone); await refresh(true); });

// otherAI makes a connection for a program that is not on the list.
function otherAI() {
  const name = h("input", { type: "text", maxLength: 40, required: true, autocomplete: "off", spellcheck: false, placeholder: "LM Studio" });
  dialog(T.aOtherTitle, h("div", null, h("p", null, T.aPasteText), field(T.connName, name)), async () => {
    const r = await api("ais", { name: name.value });
    aiNow = r.id;
    await copy(r.text, T.aPasted);
    await refresh(true);
  }, T.aPaste);
  name.focus();
}

// The AIs on the web need more than one click so far; this says what.
const webAI = () => h("div.web", null, h("p", null, state.publicBase ? T.gWebHave(state.publicBase) : T.gWebText),
  h("div.buttons", null, link(docs("从外面连", "reaching-it-from-outside"), T.gWebHow), h("button", { onclick: () => go("settings") }, T.gWebSet)));

function picks() {
  const on = state.plugins.filter(p => p.state !== "stopped");
  const button = (kind, name, note, props, icon) => h("button.pickp", props, tile(kind, false, icon), h("span", null, h("b", null, name), h("small", null, note)));
  if (on.length) return h("div.picks", null, on.slice(0, 4).map(p => button(p.shelf, p.name, statusLine(p), { onclick: () => go("plugins/" + p.id) }, p.icon)), h("a", { href: "#/market" }, T.gMore));
  return h("div.picks", null, PICKS.map(([id, name, kind]) => {
    const have = state.plugins.find(p => p.id === id);
    if (have && !have.supported) return null;
    return button(kind, name || T.gFolder, T.gPicks[id], { onclick: act(async () => have ? start(have, "start") : preview(await api("install/market", { id: "Gsxcheng/axonport/market/" + id }))) }, have ? have.icon : id !== "filesystem" && "app:" + id);
  }), h("a", { href: "#/market" }, T.gAll));
}

// screen is a small drawing of the AI's own window: what to do there, or what
// it looks like when it works.
function screen(a, n) {
  const term = lookOf(a)[2], names = state.plugins.filter(p => p.state !== "stopped").map(p => p.name);
  const line = (cls, ...kids) => h("p" + cls, null, kids), brand = () => h("b.sock", null, face("running"), state.name);
  const body = a.on && !a.met && a.bundle || !a.on && a.bundle ? [h("div.ask1", null, brand(), h("p", null, T.sInstall), h("span.fake", null, T.sInstallGo))]
    : a.on && !a.met && pasted(a) ? [h("div.ask1", null, h("p", null, T.sPaste), h("pre", null, '{ "mcpServers": {\n  "axonport": { … } } }'), h("span.fake", null, T.sSave))]
      : a.on && !a.met && a.id === "workbuddy" ? [h("div.ask1", null, brand(), h("p", null, T.sTrust), h("span.fake", null, T.sTrustGo))]
        : [line(".you", term && h("b", null, "> "), T.gSay), line(".used", brand(), T.sUsed), line(".it", T.sSays(names.length ? names : ["Excel", T.gFolder]))];
  return h(`div.screen${term ? ".term" : ""}`, null, h("div.bar", null, h("i"), h("i"), h("i"), h("span", null, n)), h("div.in", null, body));
}

// guide holds the three steps for one AI, and on the right what they do.
function guide(a) {
  const n = nameOf(a), when = a.called || a.used, running = state.plugins.some(p => p.state === "running"), plugged = state.plugins.some(p => p.state !== "stopped");
  const states = [linked(a), plugged, a.on && !!a.met], next = states.indexOf(false);
  const step = (i, title, ...body) => h(`li.${states[i] ? "ok" : i === next ? "now" : "todo"}`, null, h("span.no", null, states[i] ? pixel("check", 1.6) : "0" + (i + 1)), h("div", null, h("h3", null, title), body));
  const how = a.lost ? h("p.bad1", null, T.aLost) : !a.on ? h("p.quiet", null, a.known && T.ais[a.id][1], !a.found && h("span.none", null, T.gNotHere))
    : when ? h("p.good", null, T.aOn, " · ", T.connUsed, h("span", { "data-ago": when }, ago(when)))
      : a.met ? h("p", null, T.aIdle) : h("p.soon", null, a.bundle ? T.aFreshBundle : pasted(a) ? T.gPaste[a.id] || T.aByHand : a.id === "workbuddy" ? T.aFreshTrust : T.aFresh(n));
  const end = (icon, text) => h("div.end", null, icon, h("b", null, text)), wire = on => h(`i.wire${on ? ".on" : ""}`);
  return h("div.guide", null,
    h("section.box", null, h("h2", null, T.gHead(n), h("em", null, T.gHead2)),
      h("ol", null,
        step(0, linked(a) ? T.gLinked(n) : T.aTitle(n), how, a.on && h("div.buttons", null, pasted(a) && h("button.small", { onclick: copyFor(a) }, T.aAgain), h("button.small", { "aria-label": `${T.aCut} ${n}`, onclick: () => cutAI(a) }, T.aCut))),
        step(1, T.g2, picks()),
        step(2, T.g3, h("div.tryit", null, h("span", null, T.gSay), h("button.small", { onclick: act(() => copy(T.gSay)) }, T.copy)),
          h(`p.wait${states[2] ? ".good" : ".quiet"}`, { role: "status" }, states[2] && h("i.dot"), states[2] ? T.gGot(n) : T.gWait))),
      h("div.buttons", null, !a.on && h("button.main.big", { "aria-label": T.aTitle(n), onclick: connectAI(a) }, a.paste ? T.aCopyFor(shortOf(a)) : T.aTitle(shortOf(a))),
        states.every(Boolean) && h("button.main.big", { onclick: leaveGuide }, T.gToPlugins), link(docs("连接-ai", "connecting-an-ai"), T.gDocs))),
    h("aside.box", { "aria-hidden": "true" }, h("div.flow", null, end(letters(a), shortOf(a)), wire(states[2]), end(face(states[2] || running ? "running" : "stopped"), state.name), wire(running), end(h("span.tile.k-design", null, pixel("plugins", 2)), T.gApps)),
      screen(a, n), h("small", null, T.sDrawn)));
}

const docs = (zh, en) => `https://github.com/Gsxcheng/axonport/blob/main/docs/${LANG === "zh" ? "reference.md#" + zh : "reference.en.md#" + en}`;
const leaveGuide = () => act(async () => { await api("welcomed", {}); await refresh(true); go("plugins"); })();

function aiPage() {
  if (!ais) return [head(T.gTitle)];
  const met = ais.some(a => a.on && a.met), others = ais.filter(a => !FIRST.includes(a.id)).sort((a, b) => b.on - a.on || b.found - a.found);
  const firsts = FIRST.map(id => ais.find(a => a.id === id)).filter(Boolean);
  if (!ais.some(a => a.id === aiNow)) {
    const a = [...firsts, ...others].sort((a, b) => b.on - a.on || b.found - a.found)[0];
    aiNow = a.id; aiMore = others.includes(a);
  }
  [...firsts, ...others].forEach(a => want(a.icon)); // also of those behind "Others", so that they are there when it opens
  const now = ais.find(a => a.id === aiNow);
  if (!others.includes(now)) aiMore = false;
  const choose = (a, m) => () => { aiNow = a.id; aiMore = m; render(true); };
  const tab = (cls, a, on, m) => h(`button${cls}`, { "aria-pressed": String(on), onclick: choose(a, m) }, letters(a), h("span", null, shortOf(a)), linked(a) ? h("i.has.on", { title: T.aOn }, pixel("check", 1.1)) : a.found && h("i.has", { title: T.gHas }));
  return [head(met ? T.gDone : T.gTitle, h("p", null, met ? T.gDoneText : T.gText), state.welcome && h("button", { onclick: leaveGuide }, T.gSkip)),
    state.mcpError && h("section.box.release.bad", null, h("h2", null, T.portTaken(state.mcpAddr)), h("p", null, T.portHint)),
    h("div.agents", { role: "group", "aria-label": T.g1 }, firsts.map(a => tab("", a, now === a, false)),
      h("button", { "aria-pressed": String(aiMore), onclick: choose(others[0], true) }, h("span.tile", null, pixel("ai", 1.5)), h("span", null, T.gOthers), others.some(linked) ? h("i.has.on", null, pixel("check", 1.1)) : others.some(a => a.found) && h("i.has", { title: T.gHas }))),
    aiMore && h("div.agents.few", { role: "group", "aria-label": T.gOthers }, others.map(a => tab("", a, now === a, true)), h("button.flat", { onclick: otherAI }, "+ " + T.gOther)),
    h("p.legend", null, h("span", null, h("i.has"), T.gHas), h("span", null, h("i.has.on", null, pixel("check", 1.1)), T.aOn)),
    guide(now),
    met && state.canLoginStart && !state.loginStart && h("p.login", null, toggle(T.gLogin, false, on => api("login-start", { on }))),
    h("details.all.web", null, h("summary", null, T.gWeb), webAI())].filter(Boolean);
}
