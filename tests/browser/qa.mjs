import assert from "node:assert/strict";
import { mkdir, writeFile } from "node:fs/promises";
import path from "node:path";
import { chromium } from "playwright";
import { createRequire } from "node:module";
import { auditFolder, chromiumOptions, demoPDF, launchFixture, password, username } from "./fixture.mjs";

const require = createRequire(import.meta.url);
const output = auditFolder;
await mkdir(output, { recursive: true });
const fixture = await launchFixture();
let browser;
let activePage;

async function signIn(page) {
  await page.goto("/admin/login");
  await page.getByLabel("Username").fill(username);
  await page.getByLabel("Password").fill(password);
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  await page.waitForURL("**/admin/dashboard");
}

function check(response, expected = 200) {
  assert.equal(response.status(), expected, response.url());
}

async function inspect(page, url, label, a11y, status = 200) {
  check(await page.goto(url), status);
  await page.locator("main").waitFor();
  await page.evaluate(() => document.fonts.ready);
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - innerWidth);
  assert(overflow < 5, `Horizontal overflow ${overflow}px on ${label}`);
  await page.screenshot({ path: path.join(output, label + ".png"), fullPage: true, animations: "disabled" });
  if (a11y) {
    await page.evaluate(require("axe-core").source);
    const result = await page.evaluate(() => axe.run({ runOnly: { type: "tag", values: ["wcag2a", "wcag2aa", "wcag21aa", "wcag22aa"] } }));
    const violations = result.violations.map(({ id, impact, nodes }) => ({ id, impact, nodes: nodes.map(({ target }) => target) }));
    await writeFile(path.join(output, label + ".axe.json"), JSON.stringify(violations, null, 2));
    assert.deepEqual(violations, [], `Accessibility violations in ${label}`);
  }
}

try {
  browser = await chromium.launch(await chromiumOptions());
  const context = await browser.newContext({ baseURL: fixture.base, reducedMotion: "reduce", viewport: { width: 1440, height: 1000 } });
  const page = await context.newPage();
  activePage = page;
  page.setDefaultTimeout(10000);
  const response = await page.goto("/");
  check(response);
  assert.match(await page.title(), /Alex Morgan|Portfolio/);
  await page.locator('a[href="/projects/registry-lab"]').first().click();
  check(await page.goto("/projects/registry-lab"));
  assert.equal(await page.locator("h1").innerText(), "Self-hosted Container Registry");
  check(await page.request.get("/admin/preview/1", { maxRedirects: 0 }), 303);
  check(await page.request.post("/admin/projects/save", { form: { title: "Unapproved" }, maxRedirects: 0 }), 401);

  await signIn(page);
  check(await page.request.post("/admin/projects/save", { form: { csrf: "invalid", title: "Invalid request" } }), 403);

  check(await page.goto("/admin/projects"));
  const selectAll = page.getByRole("checkbox", { name: "Select all", exact: true });
  const selections = page.locator('input[name="selection"]');
  const checkedSelections = page.locator('input[name="selection"]:checked');
  await selectAll.press("Space");
  assert.equal(await checkedSelections.count(), await selections.count());
  await selections.first().uncheck();
  assert(await selectAll.evaluate(checkbox => checkbox.indeterminate));
  await selectAll.press("Space");
  await selectAll.press("Space");
  assert.equal(await checkedSelections.count(), 0);

  check(await page.goto("/admin/projects?q=network-lab"));
  assert.equal(await selections.count(), 1);
  await selectAll.check();
  await page.getByRole("button", { name: "Unpublish selected", exact: true }).click();
  await page.waitForURL("**/admin/projects");
  check(await page.request.get("/projects/network-lab"), 404);
  check(await page.request.get("/projects/registry-lab"));
  check(await page.goto("/admin/projects?state=draft"));
  assert.equal(await selections.count(), 1);
  await selectAll.check();
  await page.getByRole("button", { name: "Publish selected", exact: true }).click();
  await page.waitForURL("**/admin/projects");
  check(await page.request.get("/projects/network-lab"));

  await page.goto("/admin/media");
  await page.locator('input[type="file"]').setInputFiles({ name: "sample-resume.pdf", mimeType: "application/pdf", buffer: demoPDF() });
  await page.getByLabel("Display title").fill("Fixture résumé");
  await page.getByRole("button", { name: "Upload", exact: true }).click();
  await page.getByRole("heading", { name: "Fixture résumé" }).waitFor();
  const asset = await page.locator('a[href$="/file"]').first().getAttribute("href");
  const mediaID = asset.split("/").at(-2);
  check(await page.request.get("/media/" + mediaID), 404);
  check(await page.request.get(asset));
  await page.getByLabel("Allow use in published content").check();
  await page.getByRole("button", { name: "Save file details" }).click();
  check(await page.request.get("/media/" + mediaID), 404);

  await page.goto("/admin/new/resume");
  await page.getByLabel("Title", { exact: true }).fill("Fixture résumé");
  await page.getByLabel("Media ID").selectOption(mediaID);
  await page.locator('select[name="field.current"]').selectOption("true");
  await page.getByRole("button", { name: "Save draft" }).click();
  await page.waitForURL("**/admin/edit/resume/*");
  await page.getByRole("button", { name: "Publish saved draft" }).click();
  check(await page.goto("/resume"));
  const downloadLink = page.locator(`a[href="/media/${mediaID}"],a[href="/resume/download"]`).first();
  await downloadLink.waitFor();
  const download = await page.request.get(await downloadLink.getAttribute("href"));
  check(download);
  assert.match(download.headers()["content-disposition"], /^attachment/);

  await page.goto("/admin/new/projects");
  await page.getByLabel("Title", { exact: true }).fill("Browser-tested lab");
  await page.getByLabel("Summary", { exact: true }).fill("First draft");
  await page.getByLabel("Content in Markdown").fill("## Plan\n\nSecure configuration.");
  await page.getByRole("heading", { name: "Plan", exact: true }).waitFor();
  await page.getByRole("button", { name: "Save draft" }).click();
  await page.waitForURL("**/admin/edit/projects/*");
  const editor = page.url();
  await page.getByRole("link", { name: "Preview draft" }).click();
  assert.equal(await page.locator("h1").innerText(), "Browser-tested lab");
  check(await page.request.get("/projects/browser-tested-lab"), 404);
  await page.goto(editor);
  await page.getByRole("button", { name: "Publish saved draft" }).click();
  check(await page.request.get("/projects/browser-tested-lab"));

  await page.getByLabel("Summary", { exact: true }).fill("Second draft");
  await page.getByRole("button", { name: "Save draft" }).click();
  assert.match(await (await page.request.get("/projects/browser-tested-lab")).text(), /First draft/);
  await page.getByRole("link", { name: "Revision history" }).click();
  await page.getByRole("link", { name: "Browser-tested lab" }).first().click();
  await page.getByRole("button", { name: "Restore as draft" }).click();
  assert.equal(await page.getByLabel("Summary", { exact: true }).inputValue(), "First draft");

  await page.goto("/admin/skills");
  await page.getByRole("link", { name: "Docker", exact: false }).first().click();
  await page.getByLabel("Summary", { exact: true }).fill("Updated sample skill context");
  await page.getByRole("button", { name: "Save draft" }).click();
  assert.equal(await page.getByLabel("Summary", { exact: true }).inputValue(), "Updated sample skill context");

  await importWorkflow(page);

  const longTitle = "Monitoring Linux infrastructure with bounded log retention and a reproducible incident timeline in a small homelab";
  await page.goto("/admin/new/notes");
  await page.getByLabel("Title", { exact: true }).fill(longTitle);
  await page.getByLabel("Content in Markdown").fill("A browser fixture for long content.\n\n```bash\nprintf '%s\\n' '" + "long-example-".repeat(18) + "'\n```");
  await page.getByRole("button", { name: "Save draft" }).click();
  await page.waitForURL("**/admin/edit/notes/*");
  await page.getByRole("button", { name: "Publish saved draft" }).click();
  const longSlug = await page.locator('input[name="slug"]').inputValue();
  await page.getByRole("button", { name: "Sign out" }).click();
  await page.waitForURL("**/admin/login");
  check(await page.request.get(asset, { maxRedirects: 0 }), 303);
  check(await page.request.get("/admin/dashboard", { maxRedirects: 0 }), 303);
  await context.close();

  for (const width of [375, 390, 768, 1024, 1440, 1920]) {
    const context = await browser.newContext({ baseURL: fixture.base, viewport: { width, height: 1000 }, reducedMotion: "reduce" });
    const page = await context.newPage();
    activePage = page;
    await inspect(page, "/", `home-light-${width}`, width === 375 || width === 1440);
    if (width === 1440) {
      await page.screenshot({ path: path.join(output, "portfolio-preview.png"), animations: "disabled" });
    }
    if (width === 390 || width === 1440) {
      await page.emulateMedia({ colorScheme: "dark" });
      await inspect(page, "/", `home-dark-${width}`, true);
      await inspect(page, "/projects/registry-lab", `case-study-dark-${width}`, width === 1440);
      if (width === 390) {
        await inspect(page, "/notes/" + longSlug, "long-note-390", true);
        await page.locator("pre > code .token").first().waitFor();
        const summary = page.locator(".mobile-navigation summary");
        await summary.focus();
        await page.keyboard.press("Enter");
        assert(await page.locator(".mobile-navigation").evaluate(element => element.open));
        await page.screenshot({ path: path.join(output, "mobile-menu-390.png"), animations: "disabled" });
        await page.keyboard.press("Escape");
        assert.equal(await page.locator(".mobile-navigation").evaluate(element => element.open), false);
        assert(await page.evaluate(() => matchMedia("(prefers-reduced-motion: reduce)").matches));
        const theme = page.getByRole("button", { name: /^Theme:/ });
        await theme.click();
        await theme.click();
        await page.reload();
        assert.equal(await page.locator("html").getAttribute("data-theme"), "dark");
        await inspect(page, "/missing-for-qa", "not-found-390", true, 404);
        await inspect(page, "/certifications", "empty-certifications-390", true);
      }
      await signIn(page);
      await inspect(page, "/admin/dashboard", `admin-${width}`, true);
      await inspect(page, "/admin/imports", `import-${width}`, true);
      if (width === 1440) {
        await page.emulateMedia({ colorScheme: "light" });
        await inspect(page, "/admin/dashboard", "admin-light-1440", true);
        await inspect(page, "/admin/new/projects", "editor-1440", true);
      }
    }
    await context.close();
  }
  console.log("Passed browser workflows, viewport checks and axe audits.");
} catch (error) {
  if (fixture.logs()) console.error(fixture.logs());
  if (activePage && !activePage.isClosed()) {
    await activePage.screenshot({ path: path.join(output, "failure.png"), fullPage: true }).catch(() => {});
  }
  throw error;
} finally {
  if (browser) await browser.close();
  await fixture.stop();
}

async function importWorkflow(page) {
  await page.goto("/admin/imports");
  const form = page.locator('form:has(input[type="file"])').first();
  const mode = form.locator('[name="mode"]');
  if (await mode.evaluate(element => element.tagName) === "SELECT") {
    await mode.selectOption("structured");
  } else {
    await form.locator('[name="mode"][value="structured"]').check();
  }
  const file = form.locator('input[type="file"]').first();
  await file.setInputFiles({
    name: "projects.json",
    mimeType: "application/json",
    buffer: Buffer.from(JSON.stringify({version: 1, records: [{ kind: "projects", title: "Imported browser fixture", summary: "A reviewable change." }]})),
  });
  await form.getByRole("button", { name: "Extract and review", exact: true }).click();
  await page.getByRole("heading", { name: "Imported browser fixture", exact: true }).waitFor();
  assert.equal((await page.request.get("/projects/imported-browser-fixture")).status(), 404);
  await inspect(page, new URL(page.url()).pathname, "import-review-1440", true);
  await page.locator('input[name="changes"]').first().check();
  await page.getByRole("button", { name: "Apply selected as drafts", exact: true }).click();
  await page.goto("/admin/projects");
  await page.getByRole("link", { name: "Imported browser fixture" }).click();
  await page.getByRole("button", { name: "Publish saved draft" }).click();
  check(await page.request.get("/projects/imported-browser-fixture"));
}
