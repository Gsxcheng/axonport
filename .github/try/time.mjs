// node time.mjs <log file with the address> <out prefix> <chrome>: when each icon of "Connect AI" shows
import puppeteer from "puppeteer-core"; import fs from "fs";
const [, , log, out, exe] = process.argv;
const address = fs.readFileSync(log, "utf8").match(/http:\/\/127\.0\.0\.1:\d+\/#\S+/g).pop();
let launch = { executablePath: exe, args: ["--no-sandbox"], headless: true };
if (!exe) { const c = (await import("@sparticuz/chromium")).default; launch = { executablePath: await c.executablePath(), args: [...c.args, "--no-proxy-server"], headless: "shell" }; }
const b = await puppeteer.launch(launch), p = await b.newPage();
p.on("pageerror", e => console.log("PAGE ERROR", e.message));
await p.evaluateOnNewDocument(() => {
  Object.defineProperty(navigator, "language", { get: () => "zh-CN" }); Object.defineProperty(navigator, "languages", { get: () => ["zh-CN"] });
  window.seen = {}; window.drawnAt = 0; window.opened = 0;
  setInterval(() => {
    const others = document.querySelectorAll(".agents > button")[5];
    if (others && !drawnAt) drawnAt = performance.now();
    if (others && !document.querySelector(".agents.few") && !window.clicking) { window.clicking = 1; setTimeout(() => { window.clicking = 0; }, 300); others.click(); }
    document.querySelectorAll(".agents [data-icon].own").forEach(e => { seen[e.dataset.icon] ??= Math.round(performance.now() - drawnAt); });
  }, 20);
});
await p.setViewport({ width: 1360, height: 900, deviceScaleFactor: 1.5 });
for (const visit of [1, 2]) {
  if (visit === 1) await p.goto(address); else await p.reload();
  await p.waitForFunction(() => document.querySelectorAll(".agents.few [data-icon]").length > 5 && wanted.size === 0 && !fetching, { timeout: 90000, polling: 50 }).catch(() => console.log("STILL ASKING after 90 s"));
  await new Promise(r => setTimeout(r, 400));
  const r = await p.evaluate(() => ({ quiet: Math.round(performance.now() - drawnAt) - 400, seen, letters: [...document.querySelectorAll(".agents [data-icon]:not(.own)")].map(e => e.dataset.icon) }));
  console.log(`RESULT ${out} visit ${visit}`, JSON.stringify(r));
  await p.screenshot({ path: `${out}-visit${visit}.png` });
}
await b.close();
