"use strict";
/* The page that connects AI programs. The first time it is also the guide:
   connect one, turn on a plugin, and see that it works. */

let ais = null, onWeb = false;
const LOOKS = { "claude-code": ["CC", "ai"], codex: ["GPT", "web"], cursor: ["GB", "dev"], copilot: ["VS", "data"], gemini: ["Ge", "docs"], "claude-desktop": ["Cl", "media"] };
const PICKS = [["blender", "Blender", "design"], ["excel", "Excel", "docs"], ["filesystem", "", "system"]];
const nameOf = a => a.known ? T.ais[a.id][0] : a.name;

// connectAI shows what will be written where before anything is.
const connectAI = a => act(async () => {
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
  const missing = ais.filter(a => a.known && !a.found).map(nameOf), name = h("input", { type: "text", maxLength: 40, required: true, autocomplete: "off", spellcheck: false, placeholder: "LM Studio" });
  dialog(T.aOtherTitle, h("div", null, T.aOtherText(missing) && h("p", null, T.aOtherText(missing)), h("p", null, T.aPasteText), field(T.connName, name)), async () => {
    const r = await api("ais", { name: name.value });
    await copy(r.text, T.aPasted);
    await refresh(true);
  }, T.aPaste);
  name.focus();
}

function aiRow(a) {
  const [text, kind] = LOOKS[a.id] || [a.name.slice(0, 2), "other"], n = nameOf(a), when = a.called || a.used;
  const status = a.lost ? h("p.bad1", null, T.aLost) : !a.on ? h("p", null, T.ais[a.id][1])
    : when ? h("p.good", null, T.aOn, " · ", T.connUsed, h("span", { "data-ago": when }, ago(when)))
      : a.met ? h("p", null, T.aIdle) : h("p.soon", null, a.known ? a.bundle ? T.aFreshBundle : T.aFresh(n) : T.aByHand);
  return h("article.plugin", null, h("div.row", null, h(`span.tile.mono.k-${kind}`, { "aria-hidden": "true" }, text), h("div.who", null, h("h2", null, n), status),
    !a.known && h("button.flat", { onclick: act(async () => copy((await api(`ais/${a.id}/text`)).text, T.aPasted)) }, T.aAgain),
    a.on ? h("button.flat", { "aria-label": `${T.aCut} ${n}`, onclick: () => cutAI(a) }, T.aCut) : h("button.main", { "aria-label": T.aTitle(n), onclick: connectAI(a) }, T.aConnect)));
}

// The AIs on the web need more than one click so far; this says what.
const webAI = () => h("div.web", null, h("p", null, state.publicBase ? T.gWebHave(state.publicBase) : T.gWebText),
  h("div.buttons", null, link(`https://github.com/Gsxcheng/axonport/blob/main/docs/${LANG === "zh" ? "reference.md#从外面连" : "reference.en.md#reaching-it-from-outside"}`, T.gWebHow), h("button", { onclick: () => go("settings") }, T.gWebSet)));

function picks() {
  const on = state.plugins.filter(p => p.state !== "stopped");
  const button = (kind, name, note, props) => h("button.pickp", props, tile(kind), h("span", null, h("b", null, name), h("small", null, note)));
  if (on.length) return h("div.picks", null, on.slice(0, 4).map(p => button(p.shelf, p.name, statusLine(p), { onclick: () => go("plugins/" + p.id) })), h("a", { href: "#/market" }, T.gMore));
  return h("div.picks", null, PICKS.map(([id, name, kind]) => {
    const have = state.plugins.find(p => p.id === id);
    if (have && !have.supported) return null;
    return button(kind, name || T.gFolder, T.gPicks[id], { onclick: act(async () => have ? start(have, "start") : preview(await api("install/market", { id: "Gsxcheng/axonport/market/" + id }))) });
  }), h("a", { href: "#/market" }, T.gAll));
}

function aiPage() {
  if (!ais) return [head(T.gTitle)];
  const found = ais.filter(a => a.found), met = ais.filter(a => a.on && a.met).sort((a, b) => (b.called || 0) - (a.called || 0))[0];
  const on = ais.some(a => a.on), running = state.plugins.some(p => p.state === "running"), done = !!met;
  const states = [on, state.plugins.some(p => p.state !== "stopped"), done], next = states.indexOf(false);
  const leave = act(async () => { await api("welcomed", {}); await refresh(true); go("plugins"); });
  const step = (i, title, note, ...body) => h(`section.box.step.${states[i] ? "ok" : i === next ? "now" : "todo"}`, null,
    h("div.steph", null, h("span.no", null, states[i] ? pixel("check", 1.6) : i + 1), h("h2", null, title), note && h("span.quiet", null, note)), body);
  const side1 = (text, web) => h("button.tab1", { "aria-pressed": String(onWeb === web), onclick: () => { onWeb = web; render(true); } }, text);
  const end = (icon, text) => h("div.end", null, icon, h("b", null, text)), big = (kind, icon) => h(`span.tile.big.k-${kind}`, null, pixel(icon, 2.5));
  return [head(done ? T.gDone : T.gTitle, h("p", null, done ? T.gDoneText : T.gText), state.welcome && h("button", { onclick: leave }, T.gSkip)),
    state.mcpError && h("section.box.release.bad", null, h("h2", null, T.portTaken(state.mcpAddr)), h("p", null, T.portHint)),
    h("div.flow", { "aria-hidden": "true" }, end(big("ai", "ai"), T.gYour), h(`i.wire${done ? ".on" : ""}`), end(face(done || running ? "running" : "stopped"), state.name), h(`i.wire${running ? ".on" : ""}`), end(big("design", "plugins"), T.gApps)),
    step(0, T.g1, on || onWeb ? "" : found.length ? T.g1Found(found.length) : T.g1None,
      h("div.where", { role: "group" }, side1(T.gHere, false), side1(T.gWeb, true)),
      onWeb ? webAI() : [h("div.ais", null, found.map(aiRow)), h("div.below", null, h("button.name", { onclick: otherAI }, T.aOther), h("span.quiet", null, T.aOtherHint))]),
    step(1, T.g2, states[1] ? "" : T.g2Text, picks()),
    step(2, T.g3, "", h("div.tryit", null, h("span", null, T.gSay), h("button.small", { onclick: act(() => copy(T.gSay)) }, T.copy)),
      h(`p.wait${done ? ".good" : ".quiet"}`, { role: "status" }, done && h("i.dot"), done ? T.gGot(nameOf(met)) : T.gWait)),
    done && state.canLoginStart && !state.loginStart && h("p.login", null, toggle(T.gLogin, false, on => api("login-start", { on }))),
    done && h("div.buttons.fin", null, h("button.main.big", { onclick: leave }, T.gToPlugins))].filter(Boolean);
}
