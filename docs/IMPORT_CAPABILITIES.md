# Phase 9 import verification

The browser audit used synthetic Linux skills, project recovery notes, employment history, education and training. Each listed format produced content in the authenticated review screen or a verified validation result. The optional AI provider stayed disabled during the browser run.

## Capability matrix

Full support covers the workflow named in the row. Partial support means a document view is reduced to text, a limited table shape or image metadata. Structured imports use the CMS record schema.

| Format | Support | Verified behavior and boundary |
| --- | --- | --- |
| TXT | Full manual | The Studio extracted UTF-8 text from a CRLF file and used it for a skill draft. Invalid UTF-8 and text over 1 MiB are rejected. |
| Markdown | Full manual | The Studio preserved source Markdown for inspection and used its SQLite recovery notes for a project draft. Field assignment is manual. |
| JSON | Full structured v1 | The Studio parsed a version 1 envelope and matched a Docker alias to an existing skill. In manual mode the source is reviewable text. |
| YAML | Full structured v1 | The Studio parsed a version 1 envelope and flagged a matching Docker update as a duplicate. Structured YAML rejects duplicate keys, aliases and custom tags. Manual mode exposes source text. |
| CSV | Full structured table | The Studio mapped a header and content row into a project proposal and displayed the row as source evidence. Manual mode exposes source text. |
| DOCX | Partial manual | Extracted actual WordprocessingML paragraph text for an employment draft. Headers, footers, comments, embedded objects and rich formatting are outside the extraction boundary. |
| XLSX | Partial, manual or structured | Read actual worksheet scalar cells into two proposals, including a training issuer and a competing project. The supported shape uses the CSV headers on each populated sheet. Cached scalar values can be read where present. Styled values, formula evaluation, merged cell semantics and embedded content are outside the boundary. |
| Text PDF | Partial manual | A real PDF subprocess recovered course text into education evidence. Text order and glyph recovery depend on the PDF. Scanned, encrypted and malformed PDFs require conversion. |
| HTML | Partial manual | Extracted headings, text and line breaks into a training draft. The fixture confirmed that document metadata and script contents stayed out of the review and that an XHTML-style line break preserved the text boundary. This workflow extracts text from ordinary markup. |
| PNG, JPEG, WebP | Partial private intake | Go tests decoded each raster type, checked dimensions and returned image metadata. Use Media to create an asset usable in published content. OCR is outside the Studio boundary. |
| RTF, PPTX, legacy DOC and XLS, scanned PDF, SVG | Unsupported | The browser showed conversion guidance for RTF and rejected malformed DOCX. The parser recognizes a fixed suffix set. |

## Browser and Go results

The captures show [manual extraction](qa/phase9/import/manual-extraction.png), [structured conflict review](qa/phase9/import/structured-conflict.png) and [format rejection](qa/phase9/import/rejected-formats.png).

- Edge with Playwright uploaded the five manual sources in one authenticated job, opened each extracted-text view, mapped the material into five CMS entity types and applied the proposals as drafts. A separate action published the project. A visitor received a redirect to the login page when requesting a retained DOCX from its private URL.
- A second job consumed JSON, YAML, CSV and XLSX. It retained the exact duplicate as an informational item, blocked both conflicting project rows and allowed an explicit rejection and comparison to resolve the conflict. Selected drafts remained private until publication. Existing published records retained their prior content.
- A third job rejected unsupported RTF with conversion guidance and a malformed DOCX with an extraction error. Go regression tests also exercised oversized text, mismatched raster type, ZIP path validation, XML directives, JSON duplicate keys and YAML anchors.
- Local mock tests verified that the AI form displayed a recipient and required explicit consent. Only the approved text reached the mock provider. The proposal required a separate draft-application action and stayed private after apply. The adapter tests treated document instructions as data and rejected an unsupported returned type. No external provider was contacted.
- Go tests exercised stale-draft rollback, replay rejection, private original deletion and the aggregate saved-proposal byte limit.

## Audit findings

| Severity | Finding | Result |
| --- | --- | --- |
| Medium | Conflicting proposals for the same target originally left the first row eligible for bulk apply. | Fixed. Review and apply both reevaluate all overlapping actionable proposals, including existing jobs. Both rows need an explicit resolution. |
| Medium | Matching and target selection loaded the full bodies of up to 2,000 draft records per kind, and valid large snapshots could accumulate across a review. | Fixed for new reviews. Candidate lists now load only IDs, titles, slugs and status. Matching loads the selected record when necessary and saved proposed data has a 12 MiB job budget. Older saved reviews retain their existing data. Container workload verification remains a separate staging check. |
| Low | HTML extraction could concatenate text around self-closing line breaks or table cells and omit a body following an implicit head close. | Fixed and rechecked in the browser with ordinary HTML and an XHTML-style line break. |
| Low | The optional adapter has fixed output and automatic retry rules and does not expose a calibrated match score. | Documented. The review shows rule-based matches, conflicts and source excerpts. Output is bounded at 128 KiB and requests are submitted once, after consent. |

## Reproduce

Run the Go parser and transaction checks with Go 1.27.4. Build the server and CLI and point `PORTFOLIO_SERVER_BIN` and `PORTFOLIO_CLI_BIN` at them before running the fixture in the repository.

```text
go test -mod=readonly -count=1 -v ./internal/importer
node tests/browser/phase9-import.mjs
```

The browser script generates the nine files in memory, uses its own temporary seeded database and starts a loopback server on port 18274 by default. Chromium uses Edge on Windows unless `PLAYWRIGHT_CHROME_PATH` is set. Screenshots are written below the browser audit output directory.
