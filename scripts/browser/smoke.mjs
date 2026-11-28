// Браузерный смоук RouteProof: адаптив, консоль, внешние запросы, тема, SSE.
//
// Требуется puppeteer и локальный Chrome (скачивается один раз):
//   cd scripts/browser && bun add puppeteer
//   BASE_URL=http://127.0.0.1:4180 bun smoke.mjs
//   BASE_URL=https://localhost INSECURE=1 bun smoke.mjs
//
// Скрипт не входит в bun run check: браузер и Chrome нужны не на каждом CI.

import puppeteer from "puppeteer";

const BASE = process.env.BASE_URL ?? "http://127.0.0.1:4180";
const INSECURE = process.env.INSECURE === "1";
const WIDTHS = (process.env.WIDTHS ?? "320,375,1440").split(",").map(Number);
const ROUTES = [
  ["/", "Live-карта"],
  ["/scenario", "Сценарий"],
  ["/quality", "Качество"],
  ["/reports", "Отчёты"],
  ["/api-access", "API"],
  ["/about", "О проекте"],
  ["/cookies", "Cookie"],
  ["/privacy", "Приватность"],
];

const browser = await puppeteer.launch({
  headless: true,
  acceptInsecureCerts: INSECURE,
  args: ["--no-sandbox", "--disable-dev-shm-usage"],
});

let failures = 0;
const fail = (message) => {
  failures += 1;
  console.log(`FAIL ${message}`);
};
const pass = (message) => console.log(`ok   ${message}`);

const page = await browser.newPage();
const consoleErrors = [];
page.on("pageerror", (error) => consoleErrors.push(error.message));
page.on("console", (message) => {
  if (message.type() === "error") consoleErrors.push(message.text());
});

await page.evaluateOnNewDocument(() => {
  try {
    localStorage.setItem("rp-cookie-consent", "all");
  } catch (error) {
    void error;
  }
});

for (const width of WIDTHS) {
  await page.setViewport({ width, height: 900, deviceScaleFactor: 1 });
  for (const [hash, name] of ROUTES) {
    consoleErrors.length = 0;
    await page.goto(`${BASE}/#${hash}`, { waitUntil: "networkidle2", timeout: 60000 });
    await new Promise((resolve) => setTimeout(resolve, 1200));
    const overflow = await page.evaluate(
      () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
    );
    if (overflow > 1) {
      fail(`${name} ${width}px: горизонтальное переполнение +${overflow}px`);
    }
    for (const error of consoleErrors) {
      // favicon и сторонние расширения в смоук не входят
      if (error.includes("favicon")) continue;
      fail(`${name} ${width}px: ошибка в консоли — ${error}`);
    }
  }
  pass(`${width}px: переполнения и ошибки консоли`);
}

// Внешние запросы: демо должно работать без интернета.
await page.setViewport({ width: 1440, height: 900 });
const external = new Set();
const onRequest = (request) => {
  const url = new URL(request.url());
  const local = new URL(BASE);
  if (url.host !== local.host && !url.protocol.startsWith("data") && url.protocol !== "blob:") {
    external.add(url.origin);
  }
};
page.on("request", onRequest);
for (const [hash, name] of [["/", "Live"], ["/scenario", "Сценарий"], ["/about", "О проекте"]]) {
  await page.goto(`${BASE}/#${hash}`, { waitUntil: "networkidle2", timeout: 60000 });
  await new Promise((resolve) => setTimeout(resolve, 1500));
  if (external.size > 0) {
    fail(`${name}: внешние запросы — ${[...external].join(", ")}`);
    external.clear();
  }
}
page.off("request", onRequest);
pass("карта и экраны не тянут внешние ресурсы");

// Тёмная тема сохраняется после F5.
await page.evaluate(() => localStorage.setItem("rp-theme", "dark"));
await page.reload({ waitUntil: "networkidle2" });
await new Promise((resolve) => setTimeout(resolve, 600));
const theme = await page.evaluate(() => ({
  cookie: document.documentElement.dataset.theme,
  meta: document.querySelector('meta[name="theme-color"]')?.getAttribute("content"),
}));
if (theme.cookie !== "dark" || theme.meta !== "#0a1120") {
  fail(`тёмная тема после F5: ${JSON.stringify(theme)}`);
} else {
  pass("тёмная тема и theme-color восстанавливаются после F5");
}

// SSE: поток запрашивается, время обновления меняется.
let streams = 0;
const countStream = (request) => {
  if (request.url().includes("/stream")) streams += 1;
};
page.on("request", countStream);
await page.goto(`${BASE}/#/`, { waitUntil: "networkidle2", timeout: 60000 });
await new Promise((resolve) => setTimeout(resolve, 2500));
const readTime = () =>
  page.evaluate(() => document.body.innerText.match(/обновлено (\d{2}:\d{2}:\d{2})/)?.[1] ?? "");
const first = await readTime();
await new Promise((resolve) => setTimeout(resolve, 2500));
const second = await readTime();
page.off("request", countStream);
if (streams === 0) {
  fail("SSE: поток /stream не запрошен");
} else if (first && second && first !== second) {
  pass(`SSE: ${streams} поток(ов), ${first} → ${second}`);
} else {
  fail(`SSE: время не обновилось (${first} / ${second})`);
}

await browser.close();
console.log(failures === 0 ? "SMOKE PASS" : `SMOKE FAIL: ${failures}`);
process.exit(failures === 0 ? 0 : 1);
