# Content Import Studio

The Studio converts source material into reviewable draft changes. Authenticated owners can upload multiple files, drop files onto the upload area, or paste plain text, Markdown, or structured data. Explicit publication uses the standard CMS workflow after import. The import code writes drafts through the same validation and optimistic version checks as the editor.

## Owner workflow

1. Choose manual mapping or structured import, add sources, and choose whether to retain the original files privately.
2. The server validates each source, extracts a bounded text or tabular representation, and records an outcome for each file. Processing is synchronous and a bounded semaphore protects CPU and memory. An interrupted extraction becomes a failed job at the next startup.
3. Manual mapping displays the extracted text and lets the owner choose an entity type, enter editable fields, and compare the result with a matching draft. Structured import maps the versioned source format directly to proposals. Each proposal records the source and a short excerpt.
4. Review current and proposed data side by side. A proposal is either new, an update, a duplicate, or in conflict. The owner can select individual proposals, edit proposed values, and resolve an ambiguous match with an explicit target.
5. Apply selected proposals as drafts in a single short transaction. If one proposal fails validation or an existing draft changed, the transaction rolls back and the owner can return to review. Publishing and preview remain standard CMS actions.
6. The job history reports review, applied, cancelled, and failed outcomes. Retained sources can be retried in a fresh job or downloaded as private attachments. Deleting a source removes its original, extracted text and proposals. Indexed retention runs at startup and at most hourly while the Studio is visited. The defaults are 30 days for sources and 90 days for job history.

An omitted field leaves the existing value in place. An omitted record has no effect. Empty optional fields can be cleared deliberately in the content editor.

## Parser registry

Register each format with its allowed suffix and MIME types, resource constraints, and a parser receiving a context and bounded source. Return normalized text, zero or more structured record candidates, or validated image metadata. Use server-controlled MIME detection and fast signature checks for binary formats. Treat client MIME and filenames as display hints. Unrecognized or mismatched formats receive a conversion suggestion.

| Source | Extraction | Supported boundary |
|---|---|---|
| TXT, Markdown | UTF-8 text with normalized line endings | Plain text evidence. Markdown formatting can be retained in a draft body. |
| JSON | Go `encoding/json` | Version 1 envelope with known fields, scalar field values, one document, bounded nesting and record count. |
| YAML | Go YAML node decoder | Same envelope as JSON. Reject alias nodes, anchors, merge keys, custom tags, duplicate keys, multiple documents, and excessive depth. |
| CSV | Go `encoding/csv` | Bounded record count and column count. The header distinguishes structured data from text for manual mapping. |
| DOCX | Go `archive/zip` and `encoding/xml` | Stream text runs and paragraph boundaries in `word/document.xml`. Other Office parts are never executed or loaded by reference. |
| XLSX | Go `archive/zip` and `encoding/xml` | Read worksheet scalar cells and bounded shared strings for text or the same column mapping as CSV. Formula cells can contribute cached scalar values only. Merged cells and styling have no semantic effect. |
| PDF | Pure Go PDF reader in a short-lived invocation of the server binary | Extract text page by page with page count, source size, output, and wall-clock bounds. Convert scanned, encrypted, malformed, or unsupported documents to text or DOCX before import. |
| HTML | Go HTML5 tokenizer | Extract text and block breaks. Skip scripts, styles, templates, comments, and document metadata. Ignore attributes and references. |
| PNG, JPEG, WebP | Go image decoders | Validate format and dimensions. Keep originals only in private storage if the owner chooses retention. Use the authenticated media library to create normalized publishable assets. |

Office containers are read from memory or a bounded private file by ZIP filename. Reject unsafe or duplicate paths, archive entries with unexpected file types, Office macro parts, and entries or aggregate sizes above policy caps. The decoder reads only approved parts and verifies expanded byte counts while it streams. `encoding/xml` uses its strict mode with an empty custom entity map, and the importer rejects directives. It never resolves external Office relationships, fetches linked resources, or evaluates macros or spreadsheet formulas. [Go archive/zip](https://pkg.go.dev/archive/zip), [Go encoding/xml](https://pkg.go.dev/encoding/xml), [WordprocessingML structure](https://learn.microsoft.com/en-us/office/open-xml/word/structure-of-a-wordprocessingml-document), [SpreadsheetML structure](https://learn.microsoft.com/en-us/office/open-xml/spreadsheet/structure-of-a-spreadsheetml-document)

PDF parsing uses `github.com/ledongthuc/pdf` at the verified `v0.0.0-20261125152515-e8918f005efa` revision under BSD-3-Clause. The package reads page text without a browser, CGO, or PDF toolchain. Whole-document `GetPlainText` buffers results, so the worker reads one page at a time and the parent caps output. Some of the library's internal parsing has no cancellation support. A child process can be terminated on timeouts without leaving a parsing goroutine in the server. The application container remains the overall memory boundary. The `pdfcpu` API primarily covers manipulation and validation and does not document a plain-text extraction entry point. [PDF reader source](https://github.com/ledongthuc/pdf/tree/e8918f005efa), [PDF reader license](https://github.com/ledongthuc/pdf/blob/e8918f005efa/LICENSE), [pdfcpu API](https://pkg.go.dev/github.com/pdfcpu/pdfcpu/pkg/api)

YAML uses the YAML organization's active `go.yaml.in/yaml/v4` branch and the verified `v4.0.0` release. It provides parser-time nesting controls and configurable alias limits. The upstream module is Apache-2.0 with applicable MIT notices for libyaml-derived material. HTML tokenization and WebP decoding use Go project modules `golang.org/x/net` and `golang.org/x/image`, both BSD-3-Clause. The exact module graph is pinned in `go.mod` and `go.sum`. [Go YAML release](https://github.com/yaml/go-yaml/releases/tag/v4.0.0), [Go YAML loader limits](https://pkg.go.dev/go.yaml.in/yaml/v4/plugin/loaderlimits), [Go HTML tokenizer](https://pkg.go.dev/golang.org/x/net/html), [Go WebP decoder](https://pkg.go.dev/golang.org/x/image/webp)

## Structured import version 1

JSON and YAML use a `version` integer and a `records` sequence. Each row uses `kind`, `title`, and optional `slug`, `summary`, `body`, and `fields`. Kind and field identifiers come from the CMS editor, and matching occurs within the English draft records. CSV and XLSX use these common columns, and entity-specific fields are identified by a `field.` prefix. Each structured source has a finite row budget and is limited to reviewed CMS entities.

```json
{
  "version": 1,
  "records": [
    {
      "kind": "skills",
      "title": "Docker",
      "slug": "docker",
      "summary": "Used to containerize an application in a personal project."
    }
  ]
}
```

The mapper trims insignificant whitespace, uses case-insensitive name comparisons, derives missing slugs, and applies a small explicit alias list for skills. Use the CMS rules to normalize validated dates and URLs. A matching slug locates an existing entity. An independent normalized name comparison detects another candidate and surfaces the ambiguity. A duplicate with no changed values is informational. Conflicting candidates, required field failures, and stale draft versions require correction before applying. Matching is advisory until the owner applies a proposal.

## Persistence and transaction boundary

An import job stores state and timestamps. A source row stores its display filename, private random storage key when retained, extraction outcome, and bounded extracted material while needed for review. Proposal rows retain editable fields, source evidence, intended target ID and draft version, and review status. Retention must remove extracted text as well as original files. A transactional apply verifies eligibility, reloads optimistic versions, writes through the content store, updates proposal and job states, and records an audit event. The apply operation is safe against duplicate submission because terminal jobs cannot apply twice.

The database and originals are both sensitive. Use a dedicated private import subdirectory, random names, file permissions limited to the service account, and attachment-only access through authenticated handlers when downloads are offered. Temporary uploads are disposed after extraction. With original retention off, the Studio still keeps bounded extracted text privately for review and history until source expiry or deletion. Backups containing import material follow backup retention and access controls.

## Resource policy

| Limit | Initial value |
|---|---:|
| Upload per file | 20 MiB, configurable |
| Files in one request | 8 |
| Total request body | Maximum two files at configured size, with bounded form overhead |
| Extracted text per source | 1 MiB |
| Expanded Office entries, combined | 100 MiB |
| Office ZIP entry count | 2,048 |
| Simultaneous extraction jobs | 1 under the current resource budget |
| Structured proposals per source | 100 |
| Structured proposals per job | 200 |
| Serialized proposals and comparison snapshots per job | 12 MiB |
| Job processing deadline | 30 seconds |
| PDF pages and worker deadline | 100 pages, 12 seconds |
| Raster dimensions | 4,096 × 4,096 pixels |

Text formats are limited to 1 MiB before decoding. Office XML parts are limited to 16 MiB each, with a checked central directory, standard ZIP only and no ZIP64 requirement for inputs within the listed limits. Workbooks accept up to 16 worksheets and tables accept 64 columns. The PDF worker has a dedicated soft Go heap target within the container-wide memory limit. PDF text order and font mapping depend on how the source document was generated.

## Optional AI adapter

The optional OpenAI-compatible adapter starts disabled. Configure `AI_ENABLED=true`, `AI_PROVIDER=openai-compatible`, an HTTPS `AI_BASE_URL`, `AI_MODEL`, and `AI_API_KEY` as server-side values, then restart. The selected endpoint must support Chat Completions JSON-object responses. The consent form displays the recipient and an editable text field. A checked approval applies only to that submission. The Studio sends the submitted text and stores it privately with the resulting review history.

Each approved submission makes one request, capped by `AI_REQUEST_TIMEOUT`, `AI_MAX_INPUT_BYTES`, a 128 KiB response limit, one request every ten seconds, and `AI_DAILY_REQUEST_LIMIT` per server process and UTC day. The adapter blocks redirects and private network destinations. It has no tool or database capability. It decodes only the supported versioned proposal shape, and the Studio compares suggestions locally before the owner can apply them as drafts. The review uses submitted text excerpts as context and makes no claim that the provider verified a fact. Manual mapping and structured imports require no provider. [Chat Completions API](https://developers.openai.com/api/reference/resources/chat)

## Acceptance fixtures

- Use a synthetic Harbor project, Docker skill update, unchanged Linux record, and conflicting GitLab names in one job. Verify the review diagnoses each and applies only selected draft changes.
- Test suffix and signature mismatch, malformed Office ZIP metadata, traversal paths, unsupported entries, XML directives, YAML anchors and duplicates, oversized sources, PDFs without text, and imported HTML containing scripts.
- Race the apply action against a normal editor save and confirm the transaction preserves all previously saved drafts. Submit apply twice and confirm one update. Verify no imported change appears publicly before a separate publish action.
- Delete a retained source and verify access is denied. Verify cancellation and interrupted-job recovery. Confirm request logs exclude source contents and any optional provider receives only the payload shown on its consent screen.

The local Go 1.27.4 suite exercised TXT, Markdown, structured JSON, YAML, CSV and XLSX, DOCX extraction, a real PDF parser subprocess, ignored HTML scripts, PNG, JPEG and WebP validation, several malformed inputs, duplicate Docker proposals, private attachment removal and concurrent-edit rollback. Publication remained separate after applying a selected project draft. The provider adapter has controlled-response tests and requires an operator-supplied account for live use.

See the [Phase 9 capability matrix](IMPORT_CAPABILITIES.md) for the independent browser results, parser boundaries and remediation.
