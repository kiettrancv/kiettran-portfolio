import assert from "node:assert/strict";
import { mkdir, writeFile } from "node:fs/promises";
import { createRequire } from "node:module";
import path from "node:path";
import { chromium } from "playwright";
import { auditFolder, chromiumOptions, demoPDF, launchFixture, password, username } from "./fixture.mjs";

const require = createRequire(import.meta.url);
const folder = path.join(auditFolder, "phase9");
const checks = [];
let activePage;
let browser;

await mkdir(folder, { recursive: true });
const fixture = await launchFixture();
const startingPID = fixture.pid;

async function pass(label, run) {
  await run();
  checks.push(label);
  console.log("PASS", label);
}

function code(response, expected = 200) {
  assert.equal(response.status(), expected, response.url());
}

async function visit(page, route, expected = 200) {
  code(await page.goto(route), expected);
}

async function signIn(page) {
  await visit(page, "/admin/login");
  await page.getByLabel("Username").fill(username);
  await page.getByLabel("Password").fill(password);
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  await page.waitForURL("**/admin/dashboard");
}

async function openEditor(page, kind, title) {
  await visit(page, "/admin/" + kind);
  if (title) {
    await page.getByRole("link", { name: title, exact: true }).click();
  } else {
    await page.getByRole("link", { name: "New record", exact: true }).click();
  }
  await page.locator(".editor-form").waitFor();
}

const field = (page, name) => page.locator('.editor-form [name="field.' + name + '"]');

async function save(page, kind) {
  await page.getByRole("button", { name: "Save draft", exact: true }).click();
  await page.waitForURL("**/admin/edit/" + kind + "/*");
  assert.equal(await page.locator('[role="alert"]').count(), 0);
  return new URL(page.url()).pathname;
}

async function publish(page) {
  await page.getByRole("button", { name: "Publish saved draft", exact: true }).click();
  assert.equal(await page.locator('[role="alert"]').count(), 0);
}

async function screenshot(page, label, fullPage = false) {
  await page.evaluate(() => document.fonts.ready);
  const over = await page.evaluate(() => document.documentElement.scrollWidth - innerWidth);
  assert(over < 4, label + " overflow " + over);
  await page.screenshot({ path: path.join(folder, label + ".png"), fullPage, animations: "disabled" });
}

async function checkAccessibility(page, name) {
  await page.evaluate(require("axe-core").source);
  const result = await page.evaluate(() => axe.run({
    runOnly: { type: "tag", values: ["wcag2a", "wcag2aa", "wcag21aa", "wcag22aa"] },
  }));
  const violations = result.violations.map(({ id, nodes }) => ({ id, nodes: nodes.map(({ target }) => target) }));
  await writeFile(path.join(folder, name + ".axe.json"), JSON.stringify(violations, null, 2));
  assert.deepEqual(violations, [], name);
}

async function image(page, diagram) {
  const data = await page.evaluate(diagram => {
    const canvas = document.createElement("canvas");
    canvas.width = 864;
    canvas.height = 486;
    const draw = canvas.getContext("2d");
    draw.fillStyle = "#edf2ec";
    draw.fillRect(0, 0, 864, 486);
    draw.fillStyle = diagram ? "#264d3b" : "#193229";
    draw.fillRect(32, 32, 800, 85);
    draw.fillStyle = "#ffffff";
    draw.font = "bold 30px sans-serif";
    draw.fillText(diagram ? "Synthetic topology · Phase 9" : "Synthetic operations screen · Phase 9", 64, 85);
    for (const x of [64, 333, 602]) {
      draw.fillStyle = diagram ? "#c3d9cb" : "#dbe8df";
      draw.fillRect(x, 176, 196, 164);
    }
    draw.fillStyle = "#183c2c";
    draw.font = "19px sans-serif";
    const names = diagram ? ["Source", "Collector", "Storage"] : ["Services", "Signals", "Logs"];
    for (const [i, name] of names.entries()) draw.fillText(name, 88 + 269 * i, 225);
    return canvas.toDataURL("image/png").split(",")[1];
  }, diagram);
  return Buffer.from(data, "base64");
}

async function upload(page, title, name, mimeType, buffer) {
  await visit(page, "/admin/media");
  await page.getByLabel("Display title").fill(title);
  await page.locator('input[type="file"]').setInputFiles({ name, mimeType, buffer });
  await page.getByRole("button", { name: "Upload", exact: true }).click();
  const card = page.locator("article.asset").filter({ has: page.getByRole("heading", { name: title, exact: true }) });
  await card.waitFor();
  const url = await card.locator('a[href$="/file"]').getAttribute("href");
  const id = url.split("/").at(-2);
  code(await page.request.get("/media/" + id), 404);
  if (mimeType.startsWith("image/")) {
    await card.getByLabel("Alternative text").fill(title);
    await card.getByLabel("Caption", { exact: true }).fill("Synthetic QA fixture");
  }
  await card.getByLabel("Allow use in published content").check();
  await card.getByRole("button", { name: "Save file details" }).click();
  code(await page.request.get("/media/" + id), 404);
  return { id, privateURL: url, publicURL: "/media/" + id };
}

async function chooseMedia(page, asset) {
  await field(page, "media_id").selectOption(asset.id);
  await field(page, "current").selectOption("true");
}

async function order(page) {
  await visit(page, "/");
  return page.locator("main > section").evaluateAll(sections => sections.map(el => el.id || "hero"));
}

try {
  browser = await chromium.launch(await chromiumOptions());
  await pass("Desktop, tablet and mobile composition, theme, keyboard and motion", async () => {
    for (const [width, height, name] of [[1440, 960, "desktop"], [768, 900, "tablet"], [390, 844, "mobile"]]) {
      const context = await browser.newContext({ baseURL: fixture.base, viewport: { width, height }, reducedMotion: "reduce" });
      const page = await context.newPage();
      activePage = page;
      await visit(page, "/");
      await screenshot(page, "home-" + name, true);
      await checkAccessibility(page, "home-" + name);
      if (width === 768) {
        assert.equal(await page.locator(".work-grid-three .project-card").first().evaluate(el => getComputedStyle(el).gridColumnEnd), "-1");
      }
      if (width === 390) {
        const menu = page.locator(".mobile-navigation summary");
        await menu.focus();
        await page.keyboard.press("Enter");
        await page.getByRole("navigation", { name: "Main" }).getByRole("link", { name: "Projects", exact: true }).waitFor();
        await page.keyboard.press("Escape");
        assert.equal(await menu.evaluate(el => document.activeElement === el && !el.parentElement.open), true);
        await page.emulateMedia({ colorScheme: "dark" });
        await screenshot(page, "home-mobile-dark", true);
        await checkAccessibility(page, "home-mobile-dark");
      }
      if (width === 1440) {
        await page.emulateMedia({ reducedMotion: "no-preference" });
        const cover = page.locator(".project-cover").first();
        await cover.scrollIntoViewIfNeeded();
        const bounds = await cover.boundingBox();
        assert(bounds);
        const center = { x: bounds.x + bounds.width / 2, y: bounds.y + bounds.height / 2 };
        await page.mouse.move(center.x, center.y);
        await page.waitForFunction(() => getComputedStyle(document.querySelector(".cover-art")).transform.includes("1.025"), undefined, { timeout: 3000 });
        await page.mouse.click(center.x, center.y);
        await page.waitForURL("**/projects/registry-lab");
        assert.equal(await page.locator("h1").innerText(), "Self-hosted Container Registry");
        await screenshot(page, "project-desktop", true);
        await checkAccessibility(page, "project-desktop");
      }
      await context.close();
    }
  });

  const context = await browser.newContext({ baseURL: fixture.base, viewport: { width: 1440, height: 960 }, reducedMotion: "reduce" });
  const page = await context.newPage();
  activePage = page;
  let cover, diagram, projectEditor, secondResume;
  const projectTitle = "Phase 9 telemetry case study";
  const projectURL = "/projects/phase-9-telemetry-case-study";
  const workURL = "/admin/sections";

  await pass("Owner session and compact CMS navigation", async () => {
    code(await page.request.get("/admin/dashboard", { maxRedirects: 0 }), 303);
    await signIn(page);
    assert.equal(await page.locator('script[src*="/htmx-"]').count(), 0);
    await screenshot(page, "admin-desktop");
    await page.setViewportSize({ width: 390, height: 844 });
    const modules = page.getByRole("button", { name: "Modules", exact: true });
    await modules.focus();
    await page.keyboard.press("Enter");
    const backups = page.getByRole("navigation", { name: "CMS modules" }).getByRole("link", { name: "Backups", exact: true });
    await backups.waitFor();
    const position = await backups.boundingBox();
    assert(position.x >= 0 && position.x + position.width <= 390);
    await screenshot(page, "admin-mobile-navigation");
    await checkAccessibility(page, "admin-mobile-navigation");
    await page.keyboard.press("Escape");
    assert.equal(await modules.getAttribute("aria-expanded"), "false");
    await page.setViewportSize({ width: 1440, height: 960 });
  });

  await pass("Edit profile and explicitly hide or reveal contact fields", async () => {
    await openEditor(page, "profile", "Alex Morgan");
    await field(page, "role").fill("Phase 9 Platform Engineer");
    await field(page, "email").fill("phase9@example.invalid");
    await field(page, "show_email").selectOption("false");
    const editor = await save(page, "profile");
    assert(!(await (await page.request.get("/")).text()).includes("Phase 9 Platform Engineer"));
    await publish(page);
    const home = await (await page.request.get("/")).text();
    assert(home.includes("Phase 9 Platform Engineer"));
    assert(!(await (await page.request.get("/contact")).text()).includes("phase9@example.invalid"));
    await visit(page, editor);
    await field(page, "show_email").selectOption("true");
    await field(page, "phone").fill("+1 202 555 0106");
    await field(page, "show_phone").selectOption("true");
    await save(page, "profile");
    await publish(page);
    await visit(page, "/contact");
    await page.locator('a[href="mailto:phase9@example.invalid"]').waitFor();
    await page.locator('a[href^="tel:+12025550106"]').waitFor();
  });

  await pass("Edit education and employment", async () => {
    await openEditor(page, "education", "Information Technology");
    await field(page, "school").fill("Phase 9 Technical Institute");
    await field(page, "major").fill("Synthetic systems curriculum");
    await field(page, "hide_major").selectOption("true");
    await save(page, "education");
    await publish(page);
    await visit(page, "/education");
    assert((await page.locator("main").innerText()).includes("Phase 9 Technical Institute"));
    assert(!(await page.locator("main").innerText()).includes("Synthetic systems curriculum"));
    await openEditor(page, "experience", "Infrastructure Engineer");
    await field(page, "company").fill("Phase 9 Example Operations");
    await page.locator("#body").fill("Maintained a synthetic monitoring fixture.");
    await save(page, "experience");
    await publish(page);
    await visit(page, "/experience");
    assert((await page.locator("main").innerText()).includes("Phase 9 Example Operations"));
  });

  await pass("Create, edit and publish a skill", async () => {
    await openEditor(page, "skills");
    await page.locator("#title").fill("Service observability");
    await field(page, "category").fill("Monitoring");
    const editor = await save(page, "skills");
    await publish(page);
    await visit(page, editor);
    await page.locator("#summary").fill("Synthetic health and latency monitoring context.");
    await save(page, "skills");
    await publish(page);
    await visit(page, "/skills");
    assert((await page.locator("main").innerText()).includes("Service observability"));
  });

  await pass("Upload a screenshot and diagram, then preview and publish a linked project", async () => {
    cover = await upload(page, "Synthetic operations screen", "operations.png", "image/png", await image(page, false));
    diagram = await upload(page, "Synthetic topology", "topology.png", "image/png", await image(page, true));
    await openEditor(page, "projects");
    await page.locator("#title").fill(projectTitle);
    await page.locator("#summary").fill("First independently verified summary.");
    await page.locator("#body").fill("## Verification plan\n\nA synthetic service and monitoring check.");
    await page.getByRole("heading", { name: "Verification plan" }).waitFor();
    await field(page, "cover_id").selectOption(cover.id);
    await field(page, "diagram_id").selectOption(diagram.id);
    await field(page, "gallery_ids").selectOption(cover.id);
    await field(page, "skill_ids").selectOption({ label: "Service observability" });
    await field(page, "category").fill("Monitoring");
    await page.locator('[name="featured"]').check();
    projectEditor = await save(page, "projects");
    await page.getByRole("link", { name: "Preview draft", exact: true }).click();
    assert.equal(await page.locator("h1").innerText(), projectTitle);
    await page.locator('img[src="' + diagram.privateURL + '"]').first().waitFor();
    code(await page.request.get(projectURL), 404);
    code(await page.request.get(diagram.publicURL), 404);
    await visit(page, projectEditor);
    await publish(page);
    await visit(page, projectURL);
    await page.locator('img[src="' + diagram.publicURL + '"]').first().waitFor();
    await page.locator('img[src="' + cover.publicURL + '"]').first().waitFor();
    assert((await page.locator("main").innerText()).includes("Service observability"));
    await screenshot(page, "project-uploaded-diagram", true);
    code(await page.request.get("/projects"));
    code(await page.request.get("/"));
  });

  await pass("Restore a project revision as draft without replacing the published snapshot", async () => {
    await visit(page, projectEditor);
    await page.locator("#summary").fill("Second independently verified summary.");
    await save(page, "projects");
    await publish(page);
    await page.getByRole("link", { name: "Revision history", exact: true }).click();
    await page.locator("tbody tr").filter({ has: page.getByRole("cell", { name: "1", exact: true }) }).getByRole("link", { name: projectTitle }).click();
    await page.getByRole("button", { name: "Restore as draft", exact: true }).click();
    await page.waitForURL("**/admin/edit/projects/*");
    assert.equal(await page.locator("#summary").inputValue(), "First independently verified summary.");
    assert((await (await page.request.get(projectURL)).text()).includes("Second independently verified summary."));
    await publish(page);
    assert((await (await page.request.get(projectURL)).text()).includes("First independently verified summary."));
  });

  await pass("Reorder partially configured homepage sections and change navigation", async () => {
    await openEditor(page, "sections");
    await page.locator("#title").fill("Independently verified work");
    await page.locator('[name="slug"]').fill("work");
    await page.locator('[name="position"]').fill("45");
    const editor = await save(page, "sections");
    await publish(page);
    assert.deepEqual(await order(page), ["hero", "experience", "skills", "work", "contact"]);
    await visit(page, editor);
    await page.locator('[name="position"]').fill("15");
    await save(page, "sections");
    await publish(page);
    assert.deepEqual(await order(page), ["hero", "work", "experience", "skills", "contact"]);
    await visit(page, workURL);
    await page.getByRole("link", { name: "Independently verified work", exact: true }).waitFor();
    await openEditor(page, "sections");
    await page.locator("#title").fill("Introduction");
    await page.locator('[name="slug"]').fill("hero");
    await field(page, "secondary_cta_label").fill("About this portfolio");
    await field(page, "secondary_cta_url").fill("/about");
    await save(page, "sections");
    await publish(page);
    await visit(page, "/");
    assert.equal(await page.locator(".hero-actions").getByRole("link", { name: "About this portfolio" }).getAttribute("href"), "/about");
    await openEditor(page, "navigation");
    await page.locator("#title").fill("Portfolio work");
    await field(page, "url").fill("/projects");
    await field(page, "location").selectOption("header");
    const navEditor = await save(page, "navigation");
    await publish(page);
    await visit(page, navEditor);
    await page.locator("#title").fill("Audit case studies");
    await save(page, "navigation");
    await publish(page);
    await visit(page, "/");
    assert.equal(await page.locator(".desktop-navigation").getByRole("link", { name: "Audit case studies" }).getAttribute("href"), "/projects");
  });

  await pass("Replace the current résumé PDF through the CMS", async () => {
    const first = await upload(page, "Initial audit résumé", "first.pdf", "application/pdf", demoPDF("First synthetic resume"));
    await openEditor(page, "resume");
    await page.locator("#title").fill("Phase 9 résumé");
    await chooseMedia(page, first);
    const editor = await save(page, "resume");
    await publish(page);
    assert((await (await page.request.get(first.publicURL)).text()).includes("First synthetic resume"));
    secondResume = await upload(page, "Revised audit résumé", "second.pdf", "application/pdf", demoPDF("Second synthetic resume"));
    await visit(page, editor);
    await chooseMedia(page, secondResume);
    await save(page, "resume");
    await publish(page);
    await visit(page, "/resume");
    await page.locator('a[href="' + secondResume.publicURL + '"]').waitFor();
    const download = await page.request.get(secondResume.publicURL);
    code(download);
    assert.match(download.headers()["content-disposition"], /^attachment/);
    assert((await download.text()).includes("Second synthetic resume"));
    code(await page.request.get(first.publicURL), 404);
  });

  await pass("Archive confirmed content, revoke public assets and safely delete unused media", async () => {
    const unused = await upload(page, "Unreferenced fixture", "unused.png", "image/png", await image(page, true));
    const card = page.locator("article.asset").filter({ has: page.getByRole("heading", { name: "Unreferenced fixture", exact: true }) });
    await card.getByText("Delete file", { exact: true }).click();
    await card.getByLabel("Permanently delete this file").check();
    await card.getByRole("button", { name: "Delete", exact: true }).click();
    assert.equal(await card.count(), 0);
    code(await page.request.get(unused.privateURL), 404);
    await visit(page, projectEditor);
    await page.getByText("Archive record", { exact: true }).click();
    await page.getByLabel("Archive and remove from public view").check();
    await page.getByRole("button", { name: "Archive", exact: true }).click();
    code(await page.request.get(projectURL), 404);
    code(await page.request.get(cover.publicURL), 404);
    await visit(page, projectEditor);
    await page.getByText("This record is archived.", { exact: true }).waitFor();
    await visit(page, "/admin/media");
    const protectedAsset = page.locator("article.asset").filter({ has: page.getByRole("heading", { name: "Synthetic operations screen", exact: true }) });
    assert.equal(await protectedAsset.getByText("Delete file", { exact: true }).count(), 0);
  });

  await pass("Persist content, ordering, media and archived revisions across a real server restart", async () => {
    assert.equal(fixture.pid, startingPID, "normal edits did not restart the server");
    await fixture.restart();
    assert.notEqual(fixture.pid, startingPID);
    await visit(page, "/admin/dashboard");
    assert.deepEqual(await order(page), ["hero", "work", "experience", "skills", "contact"]);
    assert((await (await page.request.get("/experience")).text()).includes("Phase 9 Example Operations"));
    code(await page.request.get(secondResume.publicURL));
    code(await page.request.get(projectURL), 404);
    await visit(page, projectEditor);
    await page.getByRole("link", { name: "Review earlier versions", exact: true }).click();
    assert(await page.getByRole("link", { name: projectTitle, exact: true }).count() > 0);
  });

  await pass("Studio access with AI disabled and signed-out private routes", async () => {
    await visit(page, "/admin/imports");
    assert.equal(await page.getByRole("link", { name: "AI-assisted import" }).count(), 0);
    await screenshot(page, "import-studio-desktop");
    await checkAccessibility(page, "import-studio-desktop");
    await page.getByRole("button", { name: "Sign out", exact: true }).click();
    code(await page.request.get("/admin/imports", { maxRedirects: 0 }), 303);
    code(await page.request.get(diagram.privateURL, { maxRedirects: 0 }), 303);
  });

  await writeFile(path.join(folder, "cms-results.json"), JSON.stringify({ browser: browser.version(), checks }, null, 2));
} catch (error) {
  if (activePage && !activePage.isClosed()) {
    await activePage.screenshot({ path: path.join(folder, "failure.png"), fullPage: true }).catch(() => {});
  }
  if (fixture.logs()) console.error(fixture.logs());
  throw error;
} finally {
  if (browser) await browser.close();
  await fixture.stop();
}
