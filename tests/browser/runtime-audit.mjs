import assert from "node:assert/strict";
import { spawn, spawnSync } from "node:child_process";
import { createHash, randomBytes } from "node:crypto";
import { mkdir, mkdtemp, readFile, rm, writeFile } from "node:fs/promises";
import os from "node:os";
import path from "node:path";
import { DatabaseSync } from "node:sqlite";
import { setTimeout } from "node:timers/promises";
import { auditFolder, cliEnvironment, root } from "./fixture.mjs";

// Windows native fallback when Docker's Linux engine is unavailable.
assert.equal(process.platform, "win32");
const { server, cli } = cliEnvironment();
const archive = process.env.PORTFOLIO_ARCHIVE_BIN || path.join(root, "portfolio-archive.exe");
const username = "recovery-owner";
const password = randomBytes(24).toString("base64url");
const releaseMarker = "phase-9-isolated-native-restore";
const evidence = { conditions: { date: new Date().toISOString(), platform: os.release(),
  cpu: os.cpus()[0]?.model, logicalCPUs: os.cpus().length, runtime: "native Windows, uncapped, loopback" } };
const projectTitle = "Phase 9 synthetic recovery project";
const skillTitle = "Synthetic queue isolation";
const publicSummary = "Published recovery evidence";
const draftSummary = "Private draft recovery evidence";

function environment(data, port) {
  return { ...process.env, APP_ENV: "development", APP_HOST: "127.0.0.1", APP_PORT: String(port),
    APP_BASE_URL: `http://127.0.0.1:${port}`, DATA_DIR: data, DATABASE_PATH: path.join(data, "portfolio.db"),
    MEDIA_PATH: path.join(data, "media"), PRIVATE_UPLOAD_PATH: path.join(data, "private"),
    BACKUP_PATH: path.join(data, "backups"), MAX_UPLOAD_SIZE_MB: "2", AI_ENABLED: "false", LOG_LEVEL: "warn" };
}

function checked(file, args, env, input) {
  const result = spawnSync(file, args, { cwd: root, env, input, encoding: "utf8", windowsHide: true });
  if (result.error) throw result.error;
  assert.equal(result.status, 0, result.stderr || `Failed ${path.basename(file)} ${args[0]}`);
  return result.stdout;
}

function sample(pid) {
  return JSON.parse(checked("powershell.exe", ["-NoProfile", "-Command", `
    $p = Get-Process -Id ${pid} -ErrorAction Stop
    [pscustomobject]@{cpu=$p.TotalProcessorTime.TotalMilliseconds;rss=$p.WorkingSet64;peak=$p.PeakWorkingSet64}|ConvertTo-Json -Compress
  `], process.env));
}

function sampleCommand(file, args, env) {
  return JSON.parse(checked("pwsh.exe", ["-NoProfile", "-Command", `
    $ErrorActionPreference = 'Stop'
    $p = [System.Diagnostics.Process]::new()
    $p.StartInfo.FileName = $env:PORTFOLIO_QA_COMMAND
    foreach ($arg in (ConvertFrom-Json $env:PORTFOLIO_QA_ARGS)) { $p.StartInfo.ArgumentList.Add($arg) }
    $p.StartInfo.UseShellExecute = $false
    $p.StartInfo.CreateNoWindow = $true
    $timer = [System.Diagnostics.Stopwatch]::StartNew()
    $null = $p.Start()
    $peak = 0
    while (-not $p.HasExited) {
      $p.Refresh()
      try { $peak = [Math]::Max($peak, $p.PeakWorkingSet64) } catch {}
      Start-Sleep -Milliseconds 1
    }
    if ($p.ExitCode -ne 0) { exit $p.ExitCode }
    [pscustomobject]@{cpuMs=$p.TotalProcessorTime.TotalMilliseconds;peakRssBytes=$peak;elapsedMs=$timer.Elapsed.TotalMilliseconds}|ConvertTo-Json -Compress
  `], { ...env, PORTFOLIO_QA_COMMAND: file, PORTFOLIO_QA_ARGS: JSON.stringify(args) }));
}

async function start(env) {
  const child = spawn(server, [], { cwd: root, env, windowsHide: true, stdio: "ignore" });
  const ended = new Promise((resolve, reject) => { child.once("exit", resolve); child.once("error", reject); });
  const stop = async () => {
    if (child.exitCode === null && child.signalCode === null) child.kill();
    await ended;
  };
  try {
    for (let i = 0; i < 100; i++) {
      const status = await fetch(env.APP_BASE_URL + "/readyz").catch(() => null);
      if (status?.ok && child.exitCode === null) return { pid: child.pid, base: env.APP_BASE_URL, stop };
      if (child.exitCode !== null) break;
      await setTimeout(75);
    }
    throw new Error("Isolated runtime did not become ready");
  } catch (error) {
    await stop();
    throw error;
  }
}

function token(html) {
  return hidden(html, "csrf");
}

function hidden(html, name) {
  const value = html.match(new RegExp(`name="${name}" value="([^"]+)"`));
  assert.ok(value, `Missing ${name} in form`);
  return value[1];
}

async function owner(base) {
  let cookie;
  const login = await fetch(base + "/admin/login");
  cookie = login.headers.getSetCookie()[0].split(";")[0];
  const auth = await fetch(base + "/admin/login", { method: "POST", redirect: "manual", headers: { Cookie: cookie },
    body: new URLSearchParams({ csrf: token(await login.text()), username, password }) });
  assert.equal(auth.status, 303);
  cookie = auth.headers.getSetCookie().find(value => value.startsWith("portfolio-session=")).split(";")[0];
  return (route, body) => fetch(base + route, { redirect: "manual", headers: { Cookie: cookie }, ...(body && { method: "POST", body }) });
}

async function phase(runtime, action) {
  const before = sample(runtime.pid);
  const start = performance.now();
  await action();
  const elapsedMs = performance.now() - start;
  const after = sample(runtime.pid);
  return { elapsedMs, cpuMs: after.cpu - before.cpu, rssAfterBytes: after.rss, lifetimePeakBytes: after.peak };
}

async function visit(runtime, count, concurrency) {
  const durations = [];
  await Promise.all(Array.from({ length: concurrency }, async (_, client) => {
    for (let i = client; i < count; i += concurrency) {
      const started = performance.now();
      const response = await fetch(runtime.base + ["/", "/projects", "/projects/registry-lab", "/about"][i % 4]);
      assert.equal(response.status, 200);
      await response.arrayBuffer();
      durations.push(performance.now() - started);
    }
  }));
  durations.sort((a, b) => a - b);
  return { count, concurrency, p50Ms: durations[Math.floor(durations.length * 0.50)], p95Ms: durations[Math.floor(durations.length * 0.95)] };
}

async function save(session, kind, formRoute, values) {
  const html = await (await session(formRoute)).text();
  const body = new URLSearchParams({ csrf: token(html), locale: "en", position: "1", enabled: "1", ...values });
  if (formRoute.includes("/edit/")) {
    body.set("id", hidden(html, "id"));
    body.set("version", hidden(html, "version"));
  }
  const result = await session(`/admin/${kind}/save`, body);
  assert.equal(result.status, 303);
  return result.headers.get("location");
}

async function publish(session, editor) {
  const html = await (await session(editor)).text();
  const result = await session(editor.replace("/edit/", "/record-action/"),
    new URLSearchParams({ csrf: token(html), version: hidden(html, "version"), action: "publish" }));
  assert.equal(result.status, 303);
}

function digest(body) {
  return createHash("sha256").update(body).digest("hex");
}

await mkdir(path.join(root, ".work"), { recursive: true });
const fixture = await mkdtemp(path.join(root, ".work", "native-restore-"));
const source = path.join(fixture, "source");
const restored = path.join(fixture, "restored");
const port = Number(process.env.PORTFOLIO_RUNTIME_PORT || "18382");
const env = environment(source, port);
let runtime;
let recovered;
try {
  checked(cli, ["seed", "--demo"], env);
  checked(cli, ["owner", "set", username], env, password + "\n");
  runtime = await start(env);
  await setTimeout(600);
  evidence.idle = await phase(runtime, () => setTimeout(2000));
  for (let i = 0; i < 12; i++) await (await fetch(runtime.base)).arrayBuffer();
  for (const [name, count, concurrency] of [["browsing", 100, 1], ["concurrent", 240, 4]]) {
    let workload;
    const metrics = await phase(runtime, async () => { workload = await visit(runtime, count, concurrency); });
    evidence[name] = { ...workload, ...metrics };
  }
  let session, skillEditor;
  evidence.administrator = await phase(runtime, async () => {
    session = await owner(runtime.base);
    for (let i = 0; i < 12; i++) {
      const result = await session(["/admin/dashboard", "/admin/projects", "/admin/skills"][i % 3]);
      assert.equal(result.status, 200);
      await result.arrayBuffer();
    }
    skillEditor = await save(session, "skills", "/admin/new/skills", { title: skillTitle });
    await publish(session, skillEditor);
  });

  const image = await readFile(path.join(root, "docs", "qa", "portfolio-preview.png"));
  evidence.upload = { bytes: image.length, ...(await phase(runtime, async () => {
    const form = new FormData();
    form.set("csrf", token(await (await session("/admin/media")).text()));
    form.set("title", "Synthetic recovery screenshot");
    form.set("file", new Blob([image], { type: "image/png" }), "recovery.png");
    assert.equal((await session("/admin/media/upload", form)).status, 303);
  })) };
  const stagedMedia = await (await session("/admin/media")).text();
  const mediaID = stagedMedia.match(/href="\/admin\/media\/([^/]+)\/file"/)[1];
  assert.equal((await session(`/admin/media/${mediaID}/update`, new URLSearchParams({ csrf: token(stagedMedia),
    title: "Synthetic recovery screenshot", alt: "Synthetic fixture image", public: "1" }))).status, 303);
  const projectEditor = await save(session, "projects", "/admin/new/projects", { title: projectTitle, slug: "phase-9-recovery",
    summary: publicSummary, "field.cover_id": mediaID, "field.skill_ids": skillEditor.split("/").at(-1) });
  await publish(session, projectEditor);
  await save(session, "projects", projectEditor, { title: projectTitle, slug: "phase-9-recovery", summary: draftSummary,
    "field.cover_id": mediaID, "field.skill_ids": skillEditor.split("/").at(-1) });

  const sourceText = Buffer.from("Synthetic education and operating procedures, private recovery fixture.\n".repeat(14500));
  let privateFileRoute;
  evidence.import = { bytes: sourceText.length, ...(await phase(runtime, async () => {
    const form = new FormData();
    form.set("csrf", token(await (await session("/admin/imports")).text()));
    form.set("mode", "manual");
    form.set("retain", "yes");
    form.set("sources", new Blob([sourceText], { type: "text/plain" }), "private-recovery.txt");
    const response = await session("/admin/imports", form);
    assert.equal(response.status, 303);
    const review = await (await session(response.headers.get("location"))).text();
    privateFileRoute = review.match(/href="(\/admin\/imports\/\d+\/source\/\d+)"/)[1];
  })) };
  await runtime.stop();
  runtime = null;

  const snapshot = path.join(fixture, "snapshot.db");
  const bundle = path.join(fixture, "backup.tar.gz");
  const snapshotSample = sampleCommand(cli, ["snapshot", snapshot], env);
  const packSample = sampleCommand(archive, ["pack", source, snapshot, bundle, releaseMarker, path.join(root, "compose.yaml")], env);
  const archiveBytes = await readFile(bundle);
  const bundleHash = digest(archiveBytes);
  evidence.backup = { snapshot: snapshotSample, pack: packSample, bytes: archiveBytes.length, sha256: bundleHash };
  checked(archive, ["unpack", bundle, bundleHash, restored], env);
  const restoredDB = path.join(restored, "portfolio.db");
  checked(cli, ["verify-db", restoredDB], env);
  assert.equal(digest(await readFile(restoredDB)), digest(await readFile(snapshot)));
  assert.equal((await readFile(path.join(restored, "release.txt"), "utf8")).trim(), releaseMarker);

  const db = new DatabaseSync(restoredDB, { readOnly: true });
  try {
    const id = Number(projectEditor.split("/").at(-1));
    assert.equal(db.prepare("SELECT count(*) AS count FROM content_revisions WHERE record_id=?").get(id).count, 1);
    assert.equal(db.prepare("SELECT count(*) AS count FROM record_links WHERE record_id=? AND field='skill_ids'").get(id).count, 1);
    assert.equal(db.prepare("SELECT count(*) AS count FROM record_media WHERE record_id=? AND media_id=?").get(id, mediaID).count, 3);
  } finally { db.close(); }

  recovered = await start(environment(restored, port));
  const publicProject = await (await fetch(recovered.base + "/projects/phase-9-recovery")).text();
  assert.ok(publicProject.includes(publicSummary) && publicProject.includes(skillTitle));
  assert.ok(!publicProject.includes(draftSummary));
  const asset = await fetch(recovered.base + `/media/${mediaID}`);
  assert.equal(asset.status, 200);
  const servedAssetHash = digest(Buffer.from(await asset.arrayBuffer()));
  assert.equal(servedAssetHash, digest(await readFile(path.join(source, "media", mediaID))));
  assert.equal((await fetch(recovered.base + privateFileRoute, { redirect: "manual" })).status, 303);
  session = await owner(recovered.base);
  assert.ok((await (await session(projectEditor)).text()).includes(draftSummary));
  const privateFile = await session(privateFileRoute);
  assert.equal(privateFile.status, 200);
  assert.equal(digest(Buffer.from(await privateFile.arrayBuffer())), digest(sourceText));
  evidence.restore = { verified: ["database integrity and foreign keys", "snapshot byte identity", "published content",
    "separate private draft", "media bytes and draft/published/revision scopes", "related skill in published output",
    "saved revision", "owner can log in", "private source denial and owner download"] };
  await mkdir(auditFolder, { recursive: true });
  await writeFile(path.join(auditFolder, "native-runtime-audit.json"), JSON.stringify(evidence, null, 2) + "\n");
  console.log(JSON.stringify(evidence, null, 2));
} finally {
  await recovered?.stop();
  await runtime?.stop();
  await rm(fixture, { recursive: true, force: true, maxRetries: 6, retryDelay: 150 });
}
