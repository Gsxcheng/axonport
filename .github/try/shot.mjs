// node shot.mjs <address with ticket> <out folder> [chrome] : pictures of the pages
import puppeteer from "puppeteer-core";
const [, , address, out, exe] = process.argv;
let launch;
if (exe) launch = { executablePath: exe, args: ["--no-sandbox"], headless: true };
else { const c = (await import("@sparticuz/chromium")).default; launch = { executablePath: await c.executablePath(), args: [...c.args, "--no-proxy-server"], headless: "shell" }; }
const b = await puppeteer.launch(launch);
const p = await b.newPage();
p.on("pageerror", e => console.log("PAGE ERROR", e.message)); p.on("console", m => /error|warn/.test(m.type()) && console.log(m.type(), m.text()));
await p.emulateMediaFeatures([{ name: "prefers-color-scheme", value: "light" }]);
await p.setExtraHTTPHeaders({ "Accept-Language": "zh-CN" });
await p.evaluateOnNewDocument(() => { Object.defineProperty(navigator, "language", { get: () => "zh-CN" }); Object.defineProperty(navigator, "languages", { get: () => ["zh-CN"] }); });
await p.setViewport({ width: 1360, height: 900, deviceScaleFactor: 1.5 });
await p.goto(address);
const wait = ms => new Promise(r => setTimeout(r, ms));
await wait(2500);
const base = address.split("#")[0];
for (const [name, hash, dark, ms] of [["ai", "#/ai", 0, 9000], ["market", "#/market", 0, 25000], ["builtin", "#/builtin", 0, 4000], ["plugins", "#/plugins", 0, 2000], ["ai-dark", "#/ai", 1, 1500], ["market-dark", "#/market", 1, 6000]]) {
  await p.emulateMediaFeatures([{ name: "prefers-color-scheme", value: dark ? "dark" : "light" }]);
  await p.evaluate(h => { location.hash = h; }, hash); await wait(ms);
  console.log(name, JSON.stringify(await p.evaluate(() => { const a = [...document.querySelectorAll("[data-icon]")]; return [a.length, a.filter(e => e.classList.contains("own")).length, a.filter(e => !e.classList.contains("own")).map(e => e.dataset.icon)]; })));
  await p.screenshot({ path: `${out}/${name}.png` });
  if (name === "ai") { await p.evaluate(() => document.querySelectorAll(".agents > button")[5]?.click()); await wait(700); await p.screenshot({ path: `${out}/ai-others.png` }); }
  if (name === "market") for (const [i, w] of [[1, "ours"], [2, "all"]]) { await p.evaluate(w => { const s = document.querySelectorAll(".tools select")[0]; if (w === "ours") { s.value = "ours"; s.dispatchEvent(new Event("change")); } else { s.value = "registry"; s.dispatchEvent(new Event("change")); } }, w); await wait(12000); await p.screenshot({ path: `${out}/market-${w}.png`, fullPage: true }); if (w === "all") { await p.evaluate(() => { const s = document.querySelectorAll(".tools select")[0]; s.value = ""; s.dispatchEvent(new Event("change")); }); await wait(500); } }
}
await b.close();
