# Progress

## Release candidate · December 3, 2026

| Phase | Status |
|---|---|
| 0. Planning and design | The repository and local tools were inspected. All required planning documents were created before application code. The design review covered the six references and the linked Astapov portfolio in desktop and mobile views. |
| 1. Foundation | Go 1.27.4, SQLite WAL, migrations, configuration, HTTP security and observability are implemented. Fresh and repeated migrations, liveness and readiness passed. |
| 2. Public portfolio | Required routes, responsive layouts, case studies, résumé, optional notes and SEO are implemented against published snapshots. |
| 3. Admin CMS | Owner sessions, CSRF, dashboard, content CRUD and archive, media, live Markdown preview, publication, bulk actions and revision restore passed local verification. |
| 4. Import Studio | Local parsers, manual and structured workflows, retention, matching, comparison, draft-only apply and consent-gated optional AI are implemented. Format and transaction tests passed. |
| 5. Design refinement | Captured six homepage widths, light and dark views, case study, 404, expanded mobile navigation, long content, dashboard, editor and import comparison. |
| 6. Production engineering | Docker, Compose, GitLab, Harbor, Nginx, backup, restore and timer files are present. Linux cross-build, Compose validation and native isolated restore passed. |
| 7. Quality assurance | Go tests, race detection, vet, dependency integrity, govulncheck, real browser workflows, axe checks and Lighthouse passed locally. The [performance report](docs/PERFORMANCE.md) contains measured RAM, CPU, latency and page metrics. |
| 8. Release preparation | Local release handoff and [deployment steps](docs/DEPLOYMENT.md) are ready. Container verification and protected deployment remain staging gates. |

## Verification and remaining work

- Docker CLI 29.9.2 and Compose 5.6.1 are installed. Docker Desktop’s Linux engine did not expose its API. Container runtime limits, image size and the actual GitLab and VPS rollout remain unverified.
- The owner must review the personal drafts, confirm availability and contact settings, and upload the intended public résumé and any approved supporting assets.
- The checkout has no configured Git author identity. Local phase commits are pending.
- Optional TOTP, OCR, legacy binary Office formats and a contact form are deferred. See the [release report](docs/RELEASE.md) for the complete handoff.

## Continue on staging

Run the GitLab quality and container gates on a configured runner. Record the immutable Harbor digest and container image size, inspect the enforced limits, and verify readiness against test data and restored media. Follow the existing-host preflight and obtain the owner's release authorization before invoking the production deploy job.
