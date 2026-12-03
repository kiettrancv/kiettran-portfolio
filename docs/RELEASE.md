# Engineering release report

## Phase 9 decision

**CONDITIONAL GO for isolated staging.** Independent verification found and fixed release-blocking template, shell and configuration-preflight defects. The Go and race suites, actual CMS and import browser workflows, native recovery and Compose rendering passed. The Linux container, registry permissions and reverse proxy still require the staging checklist. Production remains pending.

See the [independent audit](AUDIT.md), [Phase 9 screenshots](qa/phase9/README.md), [format capability matrix](IMPORT_CAPABILITIES.md), [performance measurements](PERFORMANCE.md) and [staging checklist](STAGING.md).

## Running local preview

The loopback server uses the synthetic dataset in `.work/phase9-preview`. Project details and public pages require no credentials. Admin dashboard and Import Studio redirect to sign-in until an owner session exists.

| View | URL |
| --- | --- |
| Homepage | [Open homepage](http://127.0.0.1:18181/) |
| Projects | [Open projects](http://127.0.0.1:18181/projects) |
| Project detail | [Open synthetic registry case study](http://127.0.0.1:18181/projects/registry-lab) |
| Admin login | [Open login](http://127.0.0.1:18181/admin/login) |
| Admin dashboard | [Open dashboard](http://127.0.0.1:18181/admin/dashboard) |
| Content Import Studio | [Open Import Studio](http://127.0.0.1:18181/admin/imports) |

To use this preview as its local owner, run the following in PowerShell 7 from the repository root. Use a unique password of at least 15 characters. The CLI receives it on stdin, and the preview can then authenticate without restarting.

```powershell
$env:DATA_DIR = (Resolve-Path '.work/phase9-preview').Path
$env:DATABASE_PATH = Join-Path $env:DATA_DIR 'portfolio.db'
$portfolioPassword = Read-Host -MaskInput 'Local owner password'
$portfolioPassword | go run ./cmd/cli owner set kiet
Remove-Variable portfolioPassword
```

For another isolated local run, the [README](../README.md) provides migration, seed, owner initialization and server commands. Any explicit database or media path overrides must point at the same isolated dataset. The published demo seed is accepted in development mode. The real owner seed creates drafts.

## Release candidate overview

The local release candidate includes the public portfolio, authenticated CMS, Content Import Studio and deployment and recovery tooling. The supplied owner information is available as editable drafts. Browser screenshots and performance measurements use a separate synthetic portfolio.

## Architecture and versions

One Go 1.27.4 process serves HTML templates, embedded assets and authenticated CMS routes. SQLite runs in WAL mode on a local volume through modernc.org/sqlite 1.64.0. Drafts, revision records and public snapshots have separate persistence. The database and media library use the same published references to authorize file retrieval.

| Component | Selected version | Purpose |
|---|---|---|
| Go | 1.27.4 | HTTP, templates, CLI, jobs and storage |
| modernc.org/sqlite | 1.64.0 | SQLite without CGO |
| Go x/crypto | 0.59.0 | Argon2id credentials |
| Goldmark and bluemonday | 1.8.7 and 1.0.27 | Markdown and restricted HTML |
| go.yaml.in/yaml/v4 | 4.0.0 | Structured YAML ingestion |
| ledongthuc/pdf | e8918f005efa | Bounded subprocess text extraction |
| Go x/image and x/net | 0.48.0 and 0.63.0 | WebP and HTML processing |
| HTMX and Prism | 2.0.11 and 1.30.0 | Admin Markdown preview and article code highlighting |
| Playwright, axe-core, Lighthouse | 1.65.2, 4.14.1, 13.7.0 | Development-only browser and performance verification |

See [architecture](ARCHITECTURE.md), [database design](DATABASE.md) and [design](../DESIGN.md) for upstream sources, asset licensing and tradeoffs.

## Implemented

- Responsive portfolio routes, configurable navigation and homepage sections, project case studies, experience, evidence-linked skills, education, certifications, résumé, direct contact and optional notes.
- Owner authentication and session revocation, searchable and reorderable content records, Markdown preview, media management, published snapshots, revision restoration, and transactional bulk publication.
- Local TXT, Markdown, JSON, YAML, CSV, DOCX, XLSX, text PDF, HTML and supported image intake with private review, duplicate detection, field mapping, draft-only application and retained-source controls. Optional OpenAI-compatible assistance requires explicit per-request consent and remains disabled by default.
- Multi-stage Dockerfile, Compose constraints, Nginx integration example, GitLab validation and protected Harbor release flow, health checks, operator commands, backup retention and isolated restore tooling.

## Phase 8 verification baseline

- Formatting, Go tests with race detection, go vet, Go module verification, and source-level govulncheck passed. The scanner found zero known reachable vulnerabilities in the checked Go source. Windows race checks used a workspace-local, hash-verified LLVM-MinGW 20261202 compiler. [Compiler release](https://github.com/mstorsjo/llvm-mingw/releases/tag/20261202)
- Playwright exercised the public project and PDF, owner sign-in, draft editing, Markdown preview, public publication, skill edit, structured import review and draft application, revision restoration, signed-out access denial, and responsive UI. Representative axe checks passed.
- The isolated restore drill recovered the SQLite snapshot, media and retained private files. File hashes matched and SQLite integrity and foreign keys verified.
- The Linux binaries cross-built successfully. Docker Compose parsed locally. The Docker engine, full GitLab pipeline, container scans, and VPS behavior require staging verification.
- Local Lighthouse scored 100 for Performance, Accessibility, Best Practices and SEO. Idle memory was 19.3 MiB, warm p95 was 4.50 ms, and homepage transfer was 154.4 KiB. See the [performance report](PERFORMANCE.md) and [visual QA](qa/README.md) for the measurements and capture conditions.

## Operations

Use the existing VPS, registry, reverse proxy and certificate once a staging run passes. Configure GitLab with protected production variables and a pull-only identity on the host. Preview and publish only owner-approved profile, résumé and project evidence.

| Operation | Command or guide |
|---|---|
| Start the local server | `go run ./cmd/server` |
| Initialize or rotate the owner | Pipe one password line into `go run ./cmd/cli owner set kiet`. See [local setup](../README.md). |
| Load owner drafts | `go run ./cmd/cli seed` |
| Deploy an approved Harbor digest | `sudo bash /srv/kiettran/scripts/deploy.sh "$PUBLISHED_IMAGE"` |
| Create a coordinated backup | `sudo bash /srv/kiettran/scripts/backup.sh` |
| Restore to an isolated directory | `sudo bash /srv/kiettran/scripts/restore.sh /srv/kiettran/backups/portfolio-TIMESTAMP-ID.tar.gz` |
| Roll back a compatible release | `sudo bash /srv/kiettran/scripts/deploy.sh --rollback` |

Complete the [deployment checklist](DEPLOYMENT.md) and follow the [runbook](RUNBOOK.md) for production data restoration and schema compatibility. Secrets stay in restricted environment values and operator-managed storage.

## Remaining release gates

- Authorize and execute the protected production deployment after a real Docker build, stage smoke checks, resource-limit inspection, and validation of Harbor and the proxy on the target host.
- Verify personal details and attach a real résumé PDF, approved images, credential links and project evidence in the CMS.
- This checkout has a configured Git author. The prior implementation and Phase 9 audit were organized into local commits. No remote is configured.
- Collect production INP and measure representative heavy imports under enforced resource limits. Test any external AI endpoint using expressly approved input before accepting its output for publication.

Optional TOTP, OCR, legacy binary Office formats, a contact form, arbitrary custom page layouts and full multilingual public navigation are deferred. The data model supports future locale-specific content, and Vietnamese glyph coverage is available in the shipped fonts. Existing servers, registry and DNS remain under the owner's control.
