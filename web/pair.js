"use strict";
// The page for another computer of the user's: use one from here, or let one
// use this computer. Its texts are here too, so that the rest stays as it is.
// It is loaded after app.js.

PIXEL.other = `
cccccccccc....
c........c....
c.bbbbbb.c....
c.bbbbbb.cccccc
c........c....c
cccccccccc.bb.c
....cc.....bb.c
..cccccc......c
...........cc.c
..........cccc.`;

const PAIR_TEXT = {
  zh: {
    tab: "另一台电脑",
    title: "另一台电脑", lead: "把渲染、跑代码、命令行交给你的另一台电脑去跑，用它的性能。两台都装 AxonPort，配对一次就行。",
    useTitle: "用另一台电脑", useLead: "这台是你坐着用的主电脑。AI 连这台，活交给那台去跑。",
    none: "还没有连上别的电脑。",
    addTitle: "连上一台新的", addr: "那台电脑的地址", addrHint: "在那台电脑的这一页上能看到，比如 192.168.1.20。不在同一个网络时，两台都装 Tailscale，填它给的 100. 开头的地址。",
    code: "配对码", codeHint: "那台电脑上显示的 6 位数字，5 分钟内有效。",
    local: "这台电脑上的项目文件夹", localHint: "AI 送过去的文件从这里拿，拿回来的结果也放这里。", pick: "选择", connectBtn: "连接",
    waiting: "在等那台电脑上点「允许」……",
    paired: n => `连上了「${n}」。插件列表里多了一行，AI 现在能用它了。`,
    folderOf: "项目文件夹", change: "换一个", cut: "断开", cutAsk: n => `断开以后，这台和「${n}」都会忘掉对方，要用得重新配对。在那边跑着的活会停下。`,
    states: { running: "连着", starting: "正在连", retrying: "连不上，正在重试", failed: "连不上", stopped: "暂停了", waiting: "等着" },
    open: "看插件",
    helpTitle: "让另一台电脑来用这台", helpLead: "这台当帮手：别的电脑把活交过来，只在你选的文件夹里跑，系统挡住文件夹外面。",
    cant: w => `这台电脑没法把活关在文件夹里，所以不能当帮手：${w}`,
    on: "让另一台电脑来用我", off: "关着的时候，谁也连不上这台。",
    folder: "干活的文件夹", folderHint: "只用一个专门的文件夹。别的电脑送来的文件、跑出来的结果都在这里，外面的文件它改不了。",
    save: "保存", addrs: "在主电脑上填这台的地址：", noAddr: "这台电脑现在不在家里或公司的网络里，别的电脑找不到它。",
    showCode: "显示配对码", codeLeft: s => `还剩 ${s} 秒，用一次就作废`, hideCode: "收起",
    asking: (n, ip) => `「${n}」（${ip}）输对了配对码，想用这台电脑。`, askingHint: "确认是你自己的电脑再点允许。", yes: "允许", no: "不允许",
    mains: "在用这台的电脑", jobs: "交过来的活", noJobs: "还没有活。", stopAll: "全部停下", stop: "停下", output: "看输出",
    working: w => `正在为「${w}」干活`,
    stateOf: { running: "在跑", done: "跑完了", failed: "出错了", stopped: "停下了", timeout: "超时停下" },
    from: n => `来自 ${n}`, savedFolder: "文件夹已保存。",
    systems: { windows: "Windows", macos: "macOS", linux: "Linux" },
    security: "怎么保证安全", securityText: "只有输对配对码、并在这台点了「允许」的电脑才能连；两台之间的内容是加密的，而且只认对方的钥匙。只接家里或公司网络里的电脑（还有 Tailscale），不对互联网开放。要联网、装软件、碰文件夹外面的命令，会先在主电脑上弹窗问你。",
  },
  en: {
    tab: "Other computer",
    title: "Another computer", lead: "Hand renders, code and command-line work to another computer of yours, and use its power. Both run AxonPort and are paired once.",
    useTitle: "Use another computer", useLead: "This is the main computer, the one you sit at. The AI connects here, and the work runs over there.",
    none: "No other computer is paired yet.",
    addTitle: "Pair a new one", addr: "Its address", addrHint: "It is shown on this page on that computer, such as 192.168.1.20. When they are not in the same network, install Tailscale on both and use the address it gives, starting with 100.",
    code: "Pairing code", codeHint: "The six digits that the other computer shows, good for 5 minutes.",
    local: "Project folder on this computer", localHint: "Files that the AI sends over are taken from here, and results come back here.", pick: "Choose", connectBtn: "Connect",
    waiting: "Waiting for Allow on the other computer…",
    paired: n => `Paired with ${n}. It is a new row in the plugins, and the AI can use it now.`,
    folderOf: "Project folder", change: "Change", cut: "Cut off", cutAsk: n => `Then this computer and ${n} forget each other, and you have to pair them again. Jobs that run there are stopped.`,
    states: { running: "connected", starting: "connecting", retrying: "cannot reach it, trying again", failed: "cannot reach it", stopped: "paused", waiting: "waiting" },
    open: "See the plugin",
    helpTitle: "Let another computer use this one", helpLead: "This one helps: another computer hands work over, and it runs only in the folder that you choose, held there by the system.",
    cant: w => `This computer cannot keep jobs in a folder, so it cannot help: ${w}`,
    on: "Let another computer use this one", off: "While it is off, no computer can connect.",
    folder: "Work folder", folderHint: "Use a folder only for this. What the other computer sends and makes is here, and it cannot change files outside.",
    save: "Save", addrs: "On the main computer, enter this address:", noAddr: "This computer is in no home or office network now, so others cannot find it.",
    showCode: "Show a pairing code", codeLeft: s => `${s} s left, good once`, hideCode: "Hide",
    asking: (n, ip) => `${n} (${ip}) entered the right code and wants to use this computer.`, askingHint: "Make sure it is your own computer.", yes: "Allow", no: "Refuse",
    mains: "Computers that use this one", jobs: "Work handed over", noJobs: "No work yet.", stopAll: "Stop everything", stop: "Stop", output: "Output",
    working: w => `Working for ${w}`,
    stateOf: { running: "running", done: "done", failed: "failed", stopped: "stopped", timeout: "timed out" },
    from: n => `from ${n}`, savedFolder: "The folder is saved.",
    systems: { windows: "Windows", macos: "macOS", linux: "Linux" },
    security: "How it is kept safe", securityText: "Only a computer that entered the right code, and that you allowed here, can connect; what goes between them is encrypted, and each knows the other only by its key. Only computers in a home or office network (and Tailscale) are let in, nobody from the internet. A command that goes online, installs something or reaches outside the folder is asked about first, on the main computer.",
  },
};
const PT = PAIR_TEXT[LANG];
T.tab.other = PT.tab;

// Its place in the bar on the left: below Add.
TABS.splice(TABS.indexOf("add") + 1, 0, "other");
const sideFirst = side;
side = function () {
  const bar = sideFirst(), add = bar.querySelector('a[href="#/add"]'), [now] = route();
  if (add) add.after(h("a", { href: "#/other", "aria-current": now === "other" ? "page" : null, title: T.tab.other }, pixel("other", 1.5), h("span", null, T.tab.other)));
  return bar;
};

let pairState = null, pairBusy = "";
const pairForm = { addr: "", code: "", local: "" }, helperForm = { folder: null };

async function pickFolder(title, now) {
  const r = await api("pair/pick", { name: title, path: now || "" });
  return r.path || "";
}

function pairPage(main, changed) {
  // What it waits for can come when another page is shown by now.
  const draw = () => route()[0] === "other" && live(main, changed, () => pairView());
  if (changed || !pairState) {
    api("pair").then(v => { pairState = v; draw(); changed = false; }).catch(e => console.error(e));
    if (!pairState) return;
  }
  draw();
}

// Poll while the page is open; the state of the rest comes with refresh.
setInterval(async () => {
  if (route()[0] !== "other" || dead || document.hidden) return;
  try {
    const v = await api("pair");
    if (JSON.stringify(v) !== JSON.stringify(pairState)) { pairState = v; pairPage(document.getElementById("view"), false); }
  } catch { }
}, 1500);

function helperRow(p) {
  const st = p.state || "stopped", plug = (state.plugins || []).find(x => x.id === p.plugin);
  return h("article.plugin", null, h("div.row", null, face(st),
    h("div.who", null, h("h2", null, p.name, h("span.pill", null, PT.systems[p.system] || p.system)),
      h("p", { class: "state" }, `${PT.states[st] || st} · ${p.addr}`),
      h("p.last", null, `${PT.folderOf}：${p.local || "—"} `, h("a", { href: "#", onclick: act(async e => { e.preventDefault(); const d = await pickFolder(PT.local, p.local); if (d) { await api("pair/local", { id: p.id, path: d }); toast(PT.savedFolder); } }) }, PT.change))),
    plug && h("a", { href: "#/plugins/" + plug.id }, PT.open),
    h("button.quiet", { onclick: () => ask(PT.cut, PT.cutAsk(p.name), PT.cut, async () => { await api("pair/forget", { id: p.id }); pairState = null; await refresh(true); }) }, PT.cut)));
}

function jobRow(j) {
  const det = h("details", { "data-id": "job-" + j.job }, h("summary", null, PT.output), h("pre.raw", { "data-log": "job-" + j.job }, "…"));
  det.addEventListener("toggle", act(async () => { if (det.open) det.querySelector("pre").textContent = (await api("pair/jobs/" + j.job)).text || " "; }));
  return h("div.job", null, h("div.top", null, h("b", null, PT.stateOf[j.state] || j.state), h("code", null, j.job), h("span.quiet", null, PT.from(j.from)), h("span.grow"),
    j.state === "running" && h("button.small", { onclick: act(async () => { await api("pair/stop", { id: j.job }); }) }, PT.stop)),
    h("pre.cmd", null, j.command.length > 400 ? j.command.slice(0, 400) + "…" : j.command), det);
}

function pairView() {
  const v = pairState;
  if (!v) return [head(PT.title, h("p", null, PT.lead))];
  if (helperForm.folder === null) helperForm.folder = v.folder || "";
  const use = h("section.box.pad", null, h("h2", null, PT.useTitle), h("p.quiet.lead", null, PT.useLead),
    v.helpers && v.helpers.length ? h("div.box.list", null, v.helpers.map(helperRow)) : h("p.quiet", null, PT.none),
    h("h3.gap", null, PT.addTitle),
    h("form", { onsubmit: act(async e => {
      e.preventDefault();
      pairBusy = PT.waiting; pairPage(document.getElementById("view"), true);
      try {
        const r = await api("pair/with", { url: pairForm.addr, text: pairForm.code, path: pairForm.local });
        const p = (await api("pair")).helpers.find(x => "other-" + x.id === r.id);
        toast(PT.paired(p ? p.name : r.id)); pairForm.code = "";
      } finally { pairBusy = ""; pairState = null; await refresh(true); pairPage(document.getElementById("view"), true); }
    }) },
      field(PT.addr, h("input", { value: pairForm.addr, placeholder: "192.168.1.20", spellcheck: false, required: true, oninput: e => { pairForm.addr = e.target.value; } }), PT.addrHint),
      field(PT.code, h("input.code", { value: pairForm.code, placeholder: "123 456", inputmode: "numeric", maxlength: 7, required: true, oninput: e => { pairForm.code = e.target.value; } }), PT.codeHint),
      field(PT.local, h("div.pickrow", null, h("input", { value: pairForm.local, spellcheck: false, required: true, oninput: e => { pairForm.local = e.target.value; } }),
        h("button", { type: "button", onclick: act(async () => { const d = await pickFolder(PT.local, pairForm.local); if (d) { pairForm.local = d; pairPage(document.getElementById("view"), true); } }) }, PT.pick)), PT.localHint),
      h("div.buttons", null, h("button.main", { type: "submit", disabled: !!pairBusy }, PT.connectBtn), pairBusy && h("span.quiet", null, pairBusy))));

  const code = v.code, left = code ? Math.max(0, Math.round((new Date(code.until) - Date.now()) / 1000)) : 0;
  const help = h("section.box.pad", null, h("h2", null, PT.helpTitle), h("p.quiet.lead", null, PT.helpLead),
    !v.can && h("p.warn", null, PT.cant(v.cantWhy)),
    v.can && [
      h("div.top", null, h("label.toggle", null, h("button.switch", { role: "switch", "aria-checked": String(v.serving), "aria-label": PT.on,
        onclick: act(async () => { await api("pair/helper", { on: !v.serving, path: helperForm.folder }); pairState = null; pairPage(document.getElementById("view"), true); }) }), h("b", null, PT.on))),
      !v.serving && h("p.quiet", null, PT.off),
      v.problem && h("p.warn", null, v.problem),
      field(PT.folder, h("div.pickrow", null, h("input", { value: helperForm.folder, spellcheck: false, oninput: e => { helperForm.folder = e.target.value; } }),
        h("button", { type: "button", onclick: act(async () => { const d = await pickFolder(PT.folder, helperForm.folder); if (d) { helperForm.folder = d; if (v.serving) { await api("pair/helper", { on: true, path: d }); toast(PT.savedFolder); } pairState = null; pairPage(document.getElementById("view"), true); } }) }, PT.pick)), PT.folderHint),
      v.serving && [
        h("p", null, v.addresses && v.addresses.length ? [PT.addrs, " ", v.addresses.map((a, i) => [i ? " · " : "", h("code.addr", null, a)])] : PT.noAddr),
        code ? h("div.paircode", null, h("div.digits", null, code.code.slice(0, 3) + " " + code.code.slice(3)), h("small.quiet", null, PT.codeLeft(left)),
          code.asking && h("div.asking", null, h("p", null, h("b", null, PT.asking(code.asking.name, code.asking.from))), h("p.quiet", null, PT.askingHint),
            h("div.buttons", null, h("button", { onclick: act(async () => { await api("pair/answer", { id: code.asking.id, answer: "no" }); }) }, PT.no),
              h("button.main", { onclick: act(async () => { await api("pair/answer", { id: code.asking.id, answer: "yes" }); }) }, PT.yes))),
          !code.asking && h("div.buttons", null, h("button", { onclick: act(async () => { await api("pair/code", { on: false }); pairState = null; }) }, PT.hideCode)))
          : h("div.buttons", null, h("button.main", { onclick: act(async () => { await api("pair/code", { on: true }); pairState = null; pairPage(document.getElementById("view"), true); }) }, PT.showCode)),
      ],
      v.mains && v.mains.length > 0 && [h("h3.gap", null, PT.mains), h("div.box.list", null, v.mains.map(m => h("article.plugin", null, h("div.row", null, face(v.working.includes(m.name) ? "running" : "stopped"),
        h("div.who", null, h("h2", null, m.name, h("span.pill", null, PT.systems[m.system] || m.system)), h("p.state", null, v.working.includes(m.name) ? PT.working(m.name) : "")),
        h("button.quiet", { onclick: () => ask(PT.cut, PT.cutAsk(m.name), PT.cut, async () => { await api("pair/forget", { id: m.id }); pairState = null; }) }, PT.cut)))))],
      (v.jobs.length > 0 || v.mains.length > 0) && [h("div.top.gap", null, h("h3", null, PT.jobs), h("span.grow"),
        v.jobs.some(j => j.state === "running") && h("button.danger", { onclick: act(async () => { await api("pair/stop", {}); }) }, PT.stopAll)),
        v.jobs.length ? h("div.jobs", null, v.jobs.map(jobRow)) : h("p.quiet", null, PT.noJobs)],
    ]);
  return [head(PT.title, h("p", null, PT.lead)), use, help,
    h("details.box.pad", { "data-id": "pair-safety" }, h("summary", null, h("b", null, PT.security)), h("p", null, PT.securityText))];
}
