# Test and acceptance plan

## Local and CI gates

Run formatting checks, `go vet ./...`, `go test ./...`, and `go test -race ./...` on a supported runner. Run configuration validation and apply the full migration sequence to a new temporary database twice. Populate a fixture under the previous schema for each future migration that changes behavior. Run Go vulnerability analysis, a dependency/license review, secret scanning, and image scanning. Separate verified results from pending runs in the release report. [Go vulnerability analysis](https://go.dev/doc/security/vuln/)

| Layer | Acceptance coverage |
| --- | --- |
| Unit | Configuration, validation, slug normalization, entity matching and deduplication, import mapping, password handling, safe Markdown rendering, and archive limits. |
| HTTP and database integration | Startup, authentication and logout, rate limits, CSRF, CRUD, ordering, duplicate, preview authorization, publication isolation, stale edit rejection, revision restore, media permissions, all-or-nothing import application, backups, and restart recovery. |
| Defensive regression | Verify validation errors on malformed inputs, untrusted Markdown and filenames, invalid types and size, unsafe paths and archives, unauthorized object access, and instructions embedded in synthetic imported data. Verify logs and responses keep submitted secrets and private documents private. |
| Browser workflow | Browse the homepage and case study, download a published resume, log in, create and preview a draft, publish it, verify the public page, update a skill, import a supported fixture, review and apply proposals, publish selected changes, restore an earlier revision, log out, and check that protected pages require authentication. |
| Restore drill | Back up a fixture containing both published and private assets. Restore into a fresh location and check database integrity, file hashes, public rendering, private permissions, and persistence after restart. |

Use synthetic owner, document, media, and import fixtures. Validate import behavior with AI disabled. Any provider test uses a controlled mock and verifies consent and payload redaction before transmission.

## Visual review and accessibility

Capture the staged site at widths of 375, 390, 768, 1024, 1440, and 1920 CSS pixels. Cover light and dark themes, navigation, project listing and detail, admin dashboard, import review, error and empty states, and long text. Check keyboard order, visible focus, skip navigation, touch targets, accessible form errors, dialog behavior, contrast, and reduced motion. Record the browser build, viewport, theme, and evidence path. Combine keyboard checks with an automated accessibility pass. [WCAG 2.2](https://www.w3.org/TR/WCAG22/)

## Release measurements

Warm the app and record the execution environment, build revision, dependency pins, CPU/memory limits, data fixture, concurrency, and sample count. Measure container image bytes, homepage transfer and gzipped JS bytes, idle RSS/CPU, RSS/CPU under sustained public traffic, peak import RSS, and public response p95. Audit mobile-mode Lighthouse Performance, Accessibility and SEO, and report LCP and CLS. Obtain INP from a representative interaction workload or field data before claiming it meets the target.

| Metric | Target |
| --- | ---: |
| Idle RSS | ≤ 40 MiB |
| Normal RSS | ≤ 80 MiB |
| Import peak RSS | ≤ 192 MiB |
| Container caps | 256 MiB and 0.5 CPU |
| Image size | ≤ 50 MiB |
| Homepage JS and transfer | ≤ 50 KiB gzip and ≤ 500 KiB |
| Warm public p95 | ≤ 100 ms |
| Lighthouse Performance, Accessibility, SEO | ≥ 95 each |
| LCP, INP, CLS | ≤ 2.5 s, ≤ 200 ms, ≤ 0.1 |

Phase 0 defines these gates. A release report must identify the runs performed, missing evidence, and any blockers for each failed criterion.
## Reproduce the local checks

```sh
go mod verify
go vet -mod=readonly ./...
go test -mod=readonly ./...
go test -race -mod=readonly ./...
go build -mod=readonly -trimpath -o portfolio ./cmd/server
go build -mod=readonly -trimpath -o portfolio-cli ./cmd/cli
cd tests/browser
pnpm install --frozen-lockfile
pnpm exec playwright install chromium --with-deps
pnpm test
pnpm run audit
```

On Windows, build `portfolio.exe` and `portfolio-cli.exe` at the repository root. The test harness uses installed Microsoft Edge. Use `PORTFOLIO_SERVER_BIN` and `PORTFOLIO_CLI_BIN` for other binary paths, `PLAYWRIGHT_CHROME_PATH` for another browser, and `PORTFOLIO_TEST_PORT` if the default loopback port is occupied. The race detector requires a supported MinGW-w64 compiler on Windows. On Linux, use an available CGO compiler.

The browser commands create and remove a temporary example database. Screenshot and audit output goes to `.work/qa` unless `PORTFOLIO_QA_DIR` is set. See the [visual QA captures](qa/README.md) and [performance report](PERFORMANCE.md) for the observed results.

The independent audit adds `node tests/browser/phase9.mjs` and `node tests/browser/phase9-import.mjs` from the repository root. They cover the full CMS workflow and restart, and actual extraction and review of all nine document formats. GitLab runs both scripts after the general browser suite. The [staging checklist](STAGING.md) describes the native measurement and restore harness.
