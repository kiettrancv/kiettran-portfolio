import assert from "node:assert/strict";
import { mkdir } from "node:fs/promises";
import path from "node:path";
import { crc32 } from "node:zlib";
import { chromium } from "playwright";
import { auditFolder, chromiumOptions, launchFixture, password, username } from "./fixture.mjs";

const plain = (name, text) => ({ name, mimeType: "text/plain", buffer: Buffer.from(text) });
const binary = (name, buffer) => ({ name, mimeType: "application/octet-stream", buffer });
const xml = value => value.replaceAll("&", "&amp;").replaceAll("<", "&lt;").replaceAll(">", "&gt;");

// Small stored ZIP packages for synthetic Office fixtures. No dependency or Office process is needed.
function officeZip(files) {
  const chunks = [];
  const directory = [];
  let offset = 0;
  for (const [name, text] of Object.entries(files)) {
    const filename = Buffer.from(name);
    const data = Buffer.from(text);
    const header = Buffer.alloc(30);
    header.writeUInt32LE(0x04034b50, 0);
    header.writeUInt16LE(20, 4);
    header.writeUInt32LE(crc32(data), 14);
    header.writeUInt32LE(data.length, 18);
    header.writeUInt32LE(data.length, 22);
    header.writeUInt16LE(filename.length, 26);
    const entry = Buffer.alloc(46);
    entry.writeUInt32LE(0x02014b50, 0);
    entry.writeUInt16LE(20, 4);
    header.copy(entry, 6, 4, 28);
    entry.writeUInt32LE(offset, 42);
    chunks.push(header, filename, data);
    directory.push(entry, filename);
    offset += header.length + filename.length + data.length;
  }
  const index = Buffer.concat(directory);
  const end = Buffer.alloc(22);
  const count = Object.keys(files).length;
  end.writeUInt32LE(0x06054b50, 0);
  end.writeUInt16LE(count, 8);
  end.writeUInt16LE(count, 10);
  end.writeUInt32LE(index.length, 12);
  end.writeUInt32LE(offset, 16);
  return Buffer.concat([...chunks, index, end]);
}

const office = "http://schemas.openxmlformats.org";
const relationships = office + "/officeDocument/2006/relationships";
const packageRels = office + "/package/2006/relationships";
const spreadsheet = office + "/spreadsheetml/2006/main";
const wordprocessing = office + "/wordprocessingml/2006/main";
const openRels = '<Relationships xmlns="' + packageRels + '">';
const officeLink = target => openRels + '<Relationship Id="rId1" Type="' + relationships + '/officeDocument" Target="' + target + '"/></Relationships>';
const contentTypes = overrides => '<Types xmlns="' + office + '/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/>' + overrides + "</Types>";
const override = (name, type) => '<Override PartName="/' + name + '" ContentType="application/vnd.openxmlformats-officedocument.' + type + '+xml"/>';

function docx(lines) {
  const entries = lines.map(text => "<w:p><w:r><w:t>" + xml(text) + "</w:t></w:r></w:p>").join("");
  return officeZip({
    "[Content_Types].xml": contentTypes(override("word/document.xml", "wordprocessingml.document.main")),
    "_rels/.rels": officeLink("word/document.xml"),
    "word/document.xml": '<w:document xmlns:w="' + wordprocessing + '"><w:body>' + entries + "</w:body></w:document>",
  });
}

function xlsx(rows) {
  const table = rows.map((cells, row) => '<row r="' + (row + 1) + '">' + cells.map((value, col) =>
    '<c r="' + String.fromCharCode(65 + col) + (row + 1) + '" t="inlineStr"><is><t>' + xml(value) + "</t></is></c>").join("") + "</row>").join("");
  return officeZip({
    "[Content_Types].xml": contentTypes(override("xl/workbook.xml", "spreadsheetml.sheet.main") + override("xl/worksheets/sheet1.xml", "spreadsheetml.worksheet")),
    "_rels/.rels": officeLink("xl/workbook.xml"),
    "xl/workbook.xml": '<workbook xmlns="' + spreadsheet + '" xmlns:r="' + relationships + '"><sheets><sheet name="Drafts" sheetId="1" r:id="rId1"/></sheets></workbook>',
    "xl/_rels/workbook.xml.rels": openRels + '<Relationship Id="rId1" Type="' + relationships + '/worksheet" Target="worksheets/sheet1.xml"/></Relationships>',
    "xl/worksheets/sheet1.xml": '<worksheet xmlns="' + spreadsheet + '"><sheetData>' + table + "</sheetData></worksheet>",
  });
}

function textPDF(lines) {
  const stream = "BT /F1 12 Tf 72 720 Td 18 TL " + lines.map(line => "(" + line + ") Tj T*").join(" ") + " ET";
  const objects = [
    "<< /Type /Catalog /Pages 2 0 R >>",
    "<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
    "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 4 0 R >> >> /Contents 5 0 R >>",
    "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
    "<< /Length " + stream.length + " >>\nstream\n" + stream + "\nendstream",
  ];
  let content = "%PDF-1.4\n";
  const offsets = ["0000000000 65535 f \n"];
  for (const [i, object] of objects.entries()) {
    offsets.push(String(content.length).padStart(10, "0") + " 00000 n \n");
    content += (i + 1) + " 0 obj\n" + object + "\nendobj\n";
  }
  return Buffer.from(content + "xref\n0 6\n" + offsets.join("") +
    "trailer\n<< /Size 6 /Root 1 0 R >>\nstartxref\n" + content.length + "\n%%EOF\n", "ascii");
}

const exercises = [
  {
    file: plain("systems-skill.txt", "Systems Skill Workshop\r\nUsed journald and systemd to isolate a Failed restart during a synthetic Linux workshop.\r\n"),
    kind: "skills", title: "Systems Skill Workshop", evidence: "journald and systemd",
  },
  {
    file: plain("restore-case-study.md", "# Snapshot Recovery Lab\n\nCompared SQLite backup snapshots and verified a restore in a temporary database."),
    kind: "projects", title: "Snapshot Recovery Lab", evidence: "Compared SQLite backup snapshots",
  },
  {
    file: binary("work-history.docx", docx(["Infrastructure Practicum", "Maintained synthetic Linux service inventory and checked Nginx access logs."])),
    kind: "experience", title: "Infrastructure Practicum", evidence: "checked Nginx access logs",
  },
  {
    file: binary("education.pdf", textPDF(["Applied Computing Seminar", "Studied network fundamentals and database recovery in a sample course."])),
    kind: "education", title: "Applied Computing Seminar", evidence: "network fundamentals and database recovery",
  },
  {
    file: plain("training.html", '<!doctype html><html><head><title>PRIVATE-METADATA</title><body><h1>Sample Operations Training</h1><p>Practice lab<br/>Reviewed logs and incident summaries.</p><table><tr><th>Exercise</th><td>Log review</td></tr></table><script>PRIVATE-SCRIPT</script></body></html>'),
    kind: "certifications", title: "Sample Operations Training", evidence: "Practice lab\nReviewed logs and incident summaries.",
  },
];

const dockerDetail = "Built repeatable container images in a synthetic lab.";
const structuredFiles = [
  plain("skill-proposal.json", JSON.stringify({ version: 1, records: [{ kind: "skills", title: "docker engine", summary: dockerDetail }] })),
  plain("duplicate-skill.yaml", "version: 1\nrecords:\n  - kind: skills\n    title: DOCKER\n    summary: " + dockerDetail),
  plain("artifact-study.csv", "kind,title,summary\nprojects,Artifact Review Lab,Reviewed a sample Harbor catalog and verified each digest."),
  binary("structured-drafts.xlsx", xlsx([
    ["kind", "title", "summary", "field.issuer"],
    ["projects", "Artifact Review Lab", "Compared image signature records in a synthetic registry."],
    ["certifications", "Mock Incident Exercise", "Practiced escalation during a software service drill.", "Example Training Group"],
  ])),
];

function row(page, filename) {
  return page.locator(".import-source").filter({ has: page.getByRole("heading", { name: filename, exact: true }) });
}

function proposal(page, title, source) {
  return page.locator(".import-change")
    .filter({ has: page.getByRole("heading", { name: title, exact: true }) })
    .filter({ hasText: source });
}

async function upload(page, mode, files, retain = false) {
  await page.goto("/admin/imports");
  await page.getByLabel("Mode").selectOption(mode);
  await page.locator('input[type=file][name=sources]').setInputFiles(files);
  if (retain) await page.getByLabel(/Retain originals privately/).check();
  await page.getByRole("button", { name: "Extract and review" }).click();
  await page.waitForURL(/\/admin\/imports\/\d+$/);
}

async function verifyExtraction(page, file, evidence) {
  const source = row(page, file.name);
  await source.getByText("Extracted text", { exact: true }).click();
  const extracted = await source.locator("pre").textContent();
  assert(extracted.includes(evidence), file.name + " text was missing expected evidence");
  assert(!extracted.includes("PRIVATE-"), file.name + " included omitted HTML content");
}

async function capture(page, name) {
  await page.evaluate(() => window.scrollTo({ top: 0, behavior: "instant" }));
  await page.screenshot({ path: path.join(output, name + ".png"), fullPage: true, animations: "disabled" });
}

process.env.AI_ENABLED = "false";
process.env.PORTFOLIO_TEST_PORT ||= "18274";
const output = path.join(auditFolder, "phase9-import");
await mkdir(output, { recursive: true });
const fixture = await launchFixture();
let browser;
try {
  browser = await chromium.launch(await chromiumOptions());
  const owner = await browser.newContext({ baseURL: fixture.base, viewport: { width: 1440, height: 1000 } });
  const visitor = await browser.newContext({ baseURL: fixture.base });
  const page = await owner.newPage();
  await page.goto("/admin/login");
  await page.getByLabel("Username").fill(username);
  await page.getByLabel("Password").fill(password);
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  await page.waitForURL("**/admin/dashboard");
  await page.goto("/admin/imports");
  assert.equal(await page.getByRole("link", { name: "AI-assisted import" }).count(), 0);
  const previousPublic = await visitor.request.get("/skills");
  assert.match(await previousPublic.text(), /Docker/);

  await upload(page, "manual", exercises.map(exercise => exercise.file), true);
  for (const exercise of exercises) await verifyExtraction(page, exercise.file, exercise.evidence);
  assert.match(await row(page, "training.html").locator("pre").textContent(), /Exercise\tLog review/);
  await capture(page, "manual-extraction");
  const privateURL = await row(page, "work-history.docx").getByRole("link", { name: "Download private original" }).getAttribute("href");
  const privateResponse = await owner.request.get(privateURL);
  assert.equal(privateResponse.status(), 200);
  assert.match(privateResponse.headers()["content-disposition"], /^attachment/);
  assert.deepEqual(await privateResponse.body(), exercises[2].file.buffer);
  assert.equal((await visitor.request.get(privateURL, { maxRedirects: 0 })).status(), 303);

  for (const exercise of exercises) {
    const source = row(page, exercise.file.name);
    await source.getByLabel("Map fields for").selectOption(exercise.kind);
    await source.getByRole("button", { name: "Map source" }).click();
    const form = page.locator("#proposal-editor").locator("..").locator("form[method=post]");
    await form.getByLabel("Title", { exact: true }).fill(exercise.title);
    await form.getByLabel("Summary").fill(exercise.evidence);
    await form.getByRole("button", { name: "Compare proposal" }).click();
    await proposal(page, exercise.title, exercise.file.name).waitFor();
  }
  await page.getByRole("button", { name: "Apply all eligible as drafts" }).click();
  await page.getByText("The selected changes were saved as drafts.", { exact: false }).waitFor();
  for (const exercise of exercises) {
    const saved = proposal(page, exercise.title, exercise.file.name);
    await saved.getByRole("link", { name: "Open draft" }).waitFor();
    assert(!(await (await visitor.request.get("/" + exercise.kind)).text()).includes(exercise.title));
  }
  const projectURL = "/projects/snapshot-recovery-lab";
  assert.equal((await visitor.request.get(projectURL)).status(), 404);
  await proposal(page, "Snapshot Recovery Lab", "restore-case-study.md").getByRole("link", { name: "Open draft" }).click();
  await page.getByRole("link", { name: "Preview draft" }).click();
  assert.match(await page.locator("main").innerText(), /Compared SQLite backup snapshots/);
  await page.goBack();
  await page.getByRole("button", { name: "Publish saved draft" }).click();
  assert.match(await (await visitor.request.get(projectURL)).text(), /Snapshot Recovery Lab/);

  await upload(page, "structured", structuredFiles);
  for (const file of structuredFiles) await verifyExtraction(page, file, { "skill-proposal.json": "docker engine", "duplicate-skill.yaml": "DOCKER", "artifact-study.csv": "sample Harbor catalog", "structured-drafts.xlsx": "Example Training Group" }[file.name]);
  assert.match(await proposal(page, "docker engine", "skill-proposal.json").innerText(), /skills · update/);
  assert.match(await proposal(page, "DOCKER", "duplicate-skill.yaml").innerText(), /skills · duplicate/);
  const first = proposal(page, "Artifact Review Lab", "artifact-study.csv");
  const second = proposal(page, "Artifact Review Lab", "structured-drafts.xlsx");
  for (const competing of [first, second]) {
    assert.match(await competing.innerText(), /projects · conflict/);
    assert.equal(await competing.getByRole("checkbox").count(), 0);
  }
  await capture(page, "structured-conflict");
  await second.getByRole("button", { name: "Reject proposal" }).click();
  await first.getByRole("link", { name: "Edit proposal" }).click();
  await page.getByRole("button", { name: "Compare proposal" }).click();
  await first.getByRole("checkbox").check();
  const docker = proposal(page, "docker engine", "skill-proposal.json");
  await docker.getByRole("checkbox").check();
  const training = proposal(page, "Mock Incident Exercise", "structured-drafts.xlsx");
  assert.match(await training.innerText(), /Example Training Group/);
  await training.getByRole("checkbox").check();
  await page.getByRole("button", { name: "Apply selected as drafts" }).click();
  await training.getByRole("link", { name: "Open draft" }).waitFor();
  assert.equal((await visitor.request.get("/projects/artifact-review-lab")).status(), 404);
  const current = await (await visitor.request.get("/skills")).text();
  assert.match(current, /Docker/);
  assert(!current.includes(dockerDetail));
  await docker.getByRole("link", { name: "Open draft" }).click();
  assert.equal(await page.getByLabel("Summary", { exact: true }).inputValue(), dockerDetail);

  await upload(page, "manual", [
    plain("unsupported.rtf", "{\\rtf1 Synthetic unsupported document}"),
    binary("malformed.docx", officeZip({ "word/document.xml": "<broken>" })),
  ]);
  assert.match(await row(page, "unsupported.rtf").innerText(), /Convert the source to TXT, DOCX or CSV/);
  assert.match(await row(page, "malformed.docx").innerText(), /Unexpected Office document XML|Malformed/);
  await capture(page, "rejected-formats");
  console.log("Phase 9 import browser audit passed all nine text/document formats, review, privacy, conflict resolution, draft isolation and separate publication.");
} finally {
  try { await browser?.close(); } finally { await fixture.stop(); }
}
