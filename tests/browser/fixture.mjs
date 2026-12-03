import { spawn, spawnSync } from "node:child_process";
import { randomBytes } from "node:crypto";
import { mkdtemp, mkdir, rm } from "node:fs/promises";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { setTimeout } from "node:timers/promises";

export const root = fileURLToPath(new URL("../../", import.meta.url));
export const username = "fixture-owner";
export const password = randomBytes(24).toString("base64url");

export function cliEnvironment() {
  const suffix = process.platform === "win32" ? ".exe" : "";
  return {
    server: process.env.PORTFOLIO_SERVER_BIN || path.join(root, "portfolio" + suffix),
    cli: process.env.PORTFOLIO_CLI_BIN || path.join(root, "portfolio-cli" + suffix),
  };
}

export async function launchFixture() {
  const { server, cli } = cliEnvironment();
  const parent = path.join(root, ".work");
  await mkdir(parent, { recursive: true });
  const data = await mkdtemp(path.join(parent, "browser-db-"));
  const port = process.env.PORTFOLIO_TEST_PORT || "18271";
  const base = `http://127.0.0.1:${port}`;
  const env = {
    ...process.env,
    APP_ENV: "development",
    APP_HOST: "127.0.0.1",
    APP_PORT: port,
    APP_BASE_URL: base,
    DATABASE_PATH: path.join(data, "portfolio.db"),
    MEDIA_PATH: path.join(data, "media"),
    PRIVATE_UPLOAD_PATH: path.join(data, "private"),
    BACKUP_PATH: path.join(data, "backups"),
    DATA_DIR: data,
    LOG_LEVEL: "warn",
    MAX_UPLOAD_SIZE_MB: "2",
    AI_ENABLED: "false",
  };
  function call(args, input) {
    const result = spawnSync(cli, args, { cwd: root, env, input, encoding: "utf8" });
    if (result.error) throw result.error;
    if (result.status !== 0) throw new Error(`CLI ${args.join(" ")} failed: ${result.stderr}`);
  }
  let processHandle;
  let logs = "";
  const stopProcess = async () => {
    if (processHandle && processHandle.exitCode === null && processHandle.signalCode === null) {
      const ended = new Promise(resolve => processHandle.once("exit", resolve));
      processHandle.kill();
      await Promise.race([ended, setTimeout(2500)]);
    }
    processHandle = undefined;
  };
  const stop = async () => {
    await stopProcess();
    await rm(data, { recursive: true, force: true, maxRetries: 3, retryDelay: 150 });
  };
  const startProcess = async () => {
    processHandle = spawn(server, [], { cwd: root, env, stdio: ["ignore", "ignore", "pipe"], windowsHide: true });
    processHandle.stderr.on("data", chunk => { logs = (logs + chunk).slice(-16000); });
    let launchError;
    processHandle.once("error", error => { launchError = error; });
    for (let i = 0; i < 60; i++) {
      if (launchError) throw launchError;
      if (processHandle.exitCode !== null) throw new Error(logs.trim() || "Application stopped before readiness");
      try {
        if ((await fetch(base + "/readyz")).ok) {
          return;
        }
      } catch {
        await setTimeout(100);
      }
    }
    throw new Error("Application startup timed out\n" + logs);
  };
  try {
    call(["seed", "--demo"]);
    call(["owner", "set", username], password + "\n");
    await startProcess();
    return {
      base, data, stop, logs: () => logs,
      get pid() { return processHandle?.pid; },
      async restart() {
        await stopProcess();
        await startProcess();
      },
    };
  } catch (error) {
    await stop();
    throw error;
  }
}

export function demoPDF(text = "Synthetic portfolio resume") {
  const line = text.replace(/[\\()]/g, "\\$&");
  const stream = `BT /F1 18 Tf 72 720 Td (${line}) Tj ET`;
  const objects = [
    "<< /Type /Catalog /Pages 2 0 R >>",
    "<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
    "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 4 0 R >> >> /Contents 5 0 R >>",
    "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
    `<< /Length ${stream.length} >>\nstream\n${stream}\nendstream`,
  ];
  let content = "%PDF-1.4\n";
  const offsets = ["0000000000 65535 f \n"];
  for (const [i, value] of objects.entries()) {
    offsets.push(String(content.length).padStart(10, "0") + " 00000 n \n");
    content += `${i + 1} 0 obj\n${value}\nendobj\n`;
  }
  const start = content.length;
  content += `xref\n0 6\n${offsets.join("")}trailer\n<< /Size 6 /Root 1 0 R >>\nstartxref\n${start}\n%%EOF\n`;
  return Buffer.from(content, "ascii");
}

export async function chromiumOptions() {
  if (process.env.PLAYWRIGHT_CHROME_PATH) return { executablePath: process.env.PLAYWRIGHT_CHROME_PATH };
  return process.platform === "win32" ? { channel: "msedge" } : {};
}

export const auditFolder = process.env.PORTFOLIO_QA_DIR || path.join(root, ".work", "qa");
