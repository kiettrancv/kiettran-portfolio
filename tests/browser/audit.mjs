import { spawn, spawnSync } from "node:child_process";
import { mkdir, mkdtemp, readFile, rm, writeFile } from "node:fs/promises";
import { createServer } from "node:net";
import os from "node:os";
import path from "node:path";
import { setTimeout } from "node:timers/promises";
import { gzipSync } from "node:zlib";
import { chromium } from "playwright";
import lighthouse from "lighthouse";
import { auditFolder, chromiumOptions, launchFixture, password, root, username } from "./fixture.mjs";

await mkdir(auditFolder, { recursive: true });
const fixture = await launchFixture();
const profile = await mkdtemp(path.join(root, ".work", "chrome-audit-"));
let chrome;
let chromeError;
let debugPort;

async function portForAudit() {
  const listener = createServer();
  await new Promise((resolve, reject) => {
    listener.once("error", reject);
    listener.listen(0, "127.0.0.1", resolve);
  });
  const port = listener.address().port;
  await new Promise(resolve => listener.close(resolve));
  return port;
}

async function stats(pid) {
  if (process.platform === "win32") {
    const result = spawnSync("powershell.exe", ["-NoProfile", "-Command",
      `$qa = Get-Process -Id ${pid}; [PSCustomObject]@{rss=$qa.WorkingSet64; peak=$qa.PeakWorkingSet64; cpu=$qa.TotalProcessorTime.TotalMilliseconds} | ConvertTo-Json -Compress`],
    { encoding: "utf8", windowsHide: true });
    if (result.status !== 0) throw new Error(result.stderr || "Could not sample the process");
    return JSON.parse(result.stdout);
  }
  const status = await readFile(`/proc/${pid}/status`, "utf8");
  const raw = await readFile(`/proc/${pid}/stat`, "utf8");
  const fields = raw.slice(raw.lastIndexOf(")") + 2).split(" ");
  const ticks = Number(spawnSync("getconf", ["CLK_TCK"], { encoding: "utf8" }).stdout.trim());
  return {
    rss: Number(status.match(/^VmRSS:\s+(\d+)/m)[1]) * 1024,
    peak: Number(status.match(/^VmHWM:\s+(\d+)/m)[1]) * 1024,
    cpu: (Number(fields[11]) + Number(fields[12])) * 1000 / ticks,
  };
}

async function warmRequests() {
  for (let i = 0; i < 12; i++) await (await fetch(fixture.base)).arrayBuffer();
  const before = await stats(fixture.pid);
  const start = performance.now();
  const samples = [];
  await Promise.all(Array.from({ length: 4 }, async () => {
    for (let i = 0; i < 60; i++) {
      const mark = performance.now();
      const route = i % 2 ? "/" : "/projects/registry-lab";
      const response = await fetch(fixture.base + route);
      if (!response.ok) throw new Error(`Benchmark request failed at ${route}`);
      await response.arrayBuffer();
      samples.push(performance.now() - mark);
    }
  }));
  const elapsed = performance.now() - start;
  const after = await stats(fixture.pid);
  samples.sort((a, b) => a - b);
  return {
    count: samples.length,
    concurrency: 4,
    p50Ms: samples[Math.floor(samples.length * 0.50)],
    p95Ms: samples[Math.floor(samples.length * 0.95)],
    elapsedMs: elapsed,
    cpuCorePercent: (after.cpu - before.cpu) * 100 / elapsed,
    rssAfterBytes: after.rss,
    lifetimePeakBytes: after.peak,
  };
}

async function importWorkload() {
  const cookiePair = response => response.headers.getSetCookie().map(value => value.split(";")[0]).join("; ");
  const token = async response => {
    const html = await response.text();
    const found = html.match(/name="csrf" value="([^"]+)"/);
    if (!found) throw new Error("Benchmark could not obtain a form token");
    return found[1];
  };
  const login = await fetch(fixture.base + "/admin/login");
  const session = await fetch(fixture.base + "/admin/login", {
    method: "POST", redirect: "manual", headers: { Cookie: cookiePair(login) },
    body: new URLSearchParams({ username, password, csrf: await token(login) }),
  });
  if (session.status !== 303) throw new Error("Benchmark could not establish an owner session");
  const headers = { Cookie: session.headers.getSetCookie().find(line => line.startsWith("portfolio-session=")).split(";")[0] };
  const index = await fetch(fixture.base + "/admin/imports", { headers });
  const body = new FormData();
  body.set("csrf", await token(index));
  body.set("mode", "manual");
  const input = Buffer.from(("Synthetic infrastructure notes for the import workload.\n").repeat(18000));
  body.set("sources", new Blob([input], { type: "text/plain" }), "benchmark.txt");
  const before = await stats(fixture.pid);
  const start = performance.now();
  const result = await fetch(fixture.base + "/admin/imports", { headers, body, method: "POST", redirect: "manual" });
  const elapsed = performance.now() - start;
  if (result.status !== 303) throw new Error(`Benchmark import returned ${result.status}`);
  await result.arrayBuffer();
  const review = await fetch(new URL(result.headers.get("location"), fixture.base), { headers });
  if (!(await review.text()).includes("benchmark.txt")) throw new Error("Benchmark source did not reach review");
  const after = await stats(fixture.pid);
  return {
    sourceBytes: input.length,
    elapsedMs: elapsed,
    cpuMs: after.cpu - before.cpu,
    rssAfterBytes: after.rss,
    lifetimePeakBytesIncludingLogin: after.peak,
  };
}

try {
  await setTimeout(350);
  const idle = await stats(fixture.pid);
  const workload = await warmRequests();
  const port = await portForAudit();
  debugPort = port;
  const options = await chromiumOptions();
  const chromePath = options.executablePath || (process.platform === "win32"
    ? path.join(process.env["ProgramFiles(x86)"] || "C:/Program Files (x86)", "Microsoft", "Edge", "Application", "msedge.exe")
    : chromium.executablePath());
  chrome = spawn(chromePath, [
    `--user-data-dir=${profile}`, `--remote-debugging-port=${port}`,
    "--headless=new", "--no-first-run", "--no-default-browser-check", "--disable-background-networking",
    "--disable-dev-shm-usage", "--no-sandbox", "about:blank",
  ], { stdio: "ignore", windowsHide: true });
  chrome.once("error", error => { chromeError = error; });
  let ready = false;
  for (let i = 0; i < 100; i++) {
    if (chromeError) throw chromeError;
    try {
      ready = (await fetch(`http://127.0.0.1:${port}/json/version`)).ok;
      if (ready) break;
    } catch {}
    await setTimeout(100);
  }
  if (!ready) throw new Error("Audit browser did not expose its debugger");
  const result = await lighthouse(fixture.base, {
    port, hostname: "127.0.0.1", output: ["json", "html"], logLevel: "error",
    onlyCategories: ["performance", "accessibility", "seo", "best-practices"],
  });
  await writeFile(path.join(auditFolder, "lighthouse.json"), result.report[0]);
  await writeFile(path.join(auditFolder, "lighthouse.html"), result.report[1]);
  const nav = result.lhr.audits["network-requests"]?.details?.items || [];
  const served = nav.filter(request => request.url.startsWith(fixture.base));
  const scripts = served.filter(request => request.resourceType === "Script");
  let gzipJS = 0;
  for (const script of scripts) {
    const body = await (await fetch(script.url)).arrayBuffer();
    gzipJS += gzipSync(Buffer.from(body)).byteLength;
  }
  const importSample = await importWorkload();
  const report = {
    conditions: {
      date: new Date().toISOString(),
      platform: process.platform,
      release: os.release(),
      cpu: os.cpus()[0]?.model,
      reportedLogicalCPUs: os.cpus().length,
      browser: result.lhr.environment?.hostUserAgent,
      page: "synthetic fixture homepage",
      cpuSampling: process.platform === "win32" ? "Windows Get-Process cumulative CPU, working set" : "Linux /proc CPU ticks, resident memory",
    },
    idleRssBytes: idle.rss,
    workload,
    importSample,
    lighthouse: Object.fromEntries(Object.entries(result.lhr.categories).map(([key, value]) => [key, value.score])),
    lcpMs: result.lhr.audits["largest-contentful-paint"]?.numericValue,
    cls: result.lhr.audits["cumulative-layout-shift"]?.numericValue,
    totalBlockingMs: result.lhr.audits["total-blocking-time"]?.numericValue,
    pageTransferBytes: served.reduce((sum, request) => sum + (request.transferSize || 0), 0),
    jsGzipBytes: gzipJS,
  };
  await writeFile(path.join(auditFolder, "metrics.json"), JSON.stringify(report, null, 2) + "\n");
  console.log(JSON.stringify(report, null, 2));
} finally {
  if (debugPort) {
    try {
      const active = await chromium.connectOverCDP(`http://127.0.0.1:${debugPort}`, { timeout: 2000 });
      const control = await active.newBrowserCDPSession();
      await control.send("Browser.close").catch(() => {});
      await active.close().catch(() => {});
    } catch {}
  }
  if (chrome && chrome.exitCode === null && chrome.signalCode === null && !chromeError) {
    const ended = new Promise(resolve => chrome.once("exit", resolve));
    chrome.kill();
    await Promise.race([ended, setTimeout(2500)]);
  }
  await fixture.stop();
  await rm(profile, { recursive: true, force: true, maxRetries: 6, retryDelay: 200 })
    .catch(error => console.error(`Could not remove this audit profile: ${error.code}`));
}
