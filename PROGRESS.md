# Progress

## GitLab readiness and login hardening · December 4, 2026

- Updated the GitLab pipeline so an isolated Linux amd64 runner can validate, test, build and scan the image before publishing an immutable reference to Harbor. Production requires a separate protected runner, the reviewed aaPanel deployment entrypoint and an explicitly enabled manual job.
- From the Windows checkout, GitLab resolved to the Linux VM. HTTPS did not connect and HTTP redirected to sign-in. The checkout has no Git remote. Project access, the authorized first push, runner capacity and Harbor robot variables remain pending. The previous build exhausted the VM root filesystem, so the runner needs a capacity check before registration.
- Replaced fixed login windows with a rolling minute. The application allows up to five password attempts per IPv4 address or IPv6 /64 and fifteen site-wide, and returns HTTP 429 with a calculated retry delay. The existing production release retains its original limiter until the new image is released.
- Passed the full Go suite, vet, focused auth and admin race tests, and a Linux amd64 cross-build. Local HTTP tests verified login quota, the retry header, protected sessions and proxy-source handling. The demo database checksum matched the recorded baseline.
- Parsed the GitLab YAML and checked its shell blocks, Compose configuration and backup retention. Deployment artifact fixtures passed for the expected digest and rejected a different registry, mutable tag and multiple rows. The pinned CI image manifests resolved. A GitLab Runner has yet to execute the pipeline.

## Production cutover on aaPanel · December 4, 2026

- Deployed the approved Linux amd64 image through aaPanel Terminal. Production runs `registry.kiettran.site/kietcv/kiettran-site@sha256:2f2fae2fe90abaf5e5ffbf57726980ed51efc7995b59797858e090147af1c855` in the `kiettran-portfolio-aa` container, bound to `127.0.0.1:18082`.
- Backed up the previous webroot and Nginx site configuration under `/srv/kiettran-portfolio/aa-20261204-d81ba9a/backup`. Verified the archive listing and SHA-256 checksums before and after cutover. The previous document root remains at `/www/wwwroot/kiettran.site`.
- Restored the archive from the personal local instance into the dedicated production data mount. Verified the checksum, SQLite integrity, foreign keys, and 54 current published snapshots before cutover and counted all 54 again on production. The transfer omitted the temporary local account and sessions. Verified that the demo database hash matched the pre-deployment hash.
- Added a site-specific Nginx include at `/www/server/panel/vhost/nginx/extension/kiettran.site/portfolio-container.conf`. Validated the effective Nginx configuration before graceful reload. The original vhost, certificate and aaPanel ACME include remain in place. Roll back routing by moving this new include outside the vhost include directory, validating with `/www/server/nginx/sbin/nginx -t` and performing a graceful reload.
- The restart check passed. Origin and external HTTPS checks returned HTTP 200 for the homepage, liveness, readiness, projects, skills, CMS sign-in and stylesheet. HTTP redirected to HTTPS. A signed-out preview redirected to sign-in with a private cache policy. Docker reported the live container healthy.
- Production owner setup remains pending the owner's password entry. The script at `/srv/kiettran-portfolio/aa-20261204-d81ba9a/init-owner.sh` prompts for the password without echo before invoking the standard CLI for `kiet`.

## Owner release candidate · December 4, 2026

- Published 39 pending records in the personal loopback instance. All 54 current records are published, including Kyet Tran's profile and SEO title. The personal database was snapshotted before publication. The synthetic demo database was left intact.
- Added Select all for eligible rows in the active module filter. The control supports keyboard and mixed state, and retains the server's 50-record limit for atomic updates.
- Switched the public default to slate with system, light, and dark settings. Updated the CMS to a matching slate palette that follows the OS. Verified mobile navigation, layout, theme switching, and bulk publication with the browser workflow and accessibility checks.
- Passed the complete Go tests, vet, Linux amd64 cross-build, browser QA and Phase 9 browser workflows, Compose rendering, release-reference validation and backup-retention tests. Confirmed the owner's Linux VM runs Docker Engine 28.1.1 and authenticated access to the private Harbor project `kietcv`.
- Built revision `d81ba9a` from the Dockerfile in an isolated RAM-backed BuildKit instance on the Linux VM after the default builder ran out of space. Cleaned only cache records created by this build. The VM had 371 MiB available on the root filesystem after retaining the release image.
- The isolated Docker container passed liveness, readiness, SQLite integrity, staging owner initialization and restart with a persistent data mount. Verified the effective cgroup limits of 0.5 CPU and 256 MiB RAM. Recorded image size and one idle memory sample in the [performance report](docs/PERFORMANCE.md).
- Pushed the Linux amd64 image to private Harbor and verified that the manifest can be fetched using the requested project member. The verified reference is `registry.kiettran.site/kietcv/kiettran-site@sha256:2f2fae2fe90abaf5e5ffbf57726980ed51efc7995b59797858e090147af1c855`.
- Remaining release checks include CI runner and pull-only robot validation, representative container workload and import measurements, a coordinated restore drill, private transfer of the approved CMS data, owner initialization with a password of at least 15 characters, and independent production preflight and authorization. The image contains application files. The SQLite database and credentials stay on their own data mount.

## Phase 10 · December 4, 2026

- Reviewed the Windows checkout, the production Dockerfile, Compose, operations scripts, and the GitLab/Harbor release flow. Git Bash syntax checks passed for the four operations scripts. The application baseline remains `6361275` and its prior history is preserved.
- Added a [Phase 10 runbook](docs/PHASE_10.md) with a separate Kyet Tran owner database, masked PowerShell password setup, the four environment procedures, and an isolated Linux acceptance checklist. The earlier Alex Morgan preview is a published demo fixture.
- Remaining staging blockers include private GitLab project setup and approved first push, access to the Linux VM or isolated TLS Docker Runner, the actual Linux image build and architecture check, container hardening and cgroup limits, idle/workload RAM and image-size measurements, and owner, import, restart, and isolated restore verification on Docker.
- Remaining release blockers include private Harbor publication and verified pull-only access using separate robot accounts, owner sign-off on personal content, and an independently approved production preflight for TLS, Nginx and the deployment host. Production rollout stays pending.
- The Linux VM or Runner is the path for staging. Phase 10 did not execute the remote push, initialize an owner, modify virtualization or production, or collect Docker benchmarks. The Phase 9 native measurements and Compose rendering remain historical evidence.

## Phase 9 · December 3, 2026

- Captured the prior implementation as a local baseline commit and performed the independent source, browser and operations audit. The currently configured Git author was used for local commits.
- Fixed public template failure, media visibility, import conflict and extraction behavior, homepage over-hydration and ordering, mobile navigation, backup shell syntax, archive bounds and deployment configuration preflight.
- Passed the complete Go and race suites, vet, module verification, source vulnerability scan, browser CMS workflow and restart, all nine import formats, accessibility checks, Compose rendering, Bash syntax and retention checks, and an isolated native backup and restore.
- Started the loopback demo on port 18181 with synthetic data. The owner must initialize access separately using the stdin procedure in the release report.
- Decision **CONDITIONAL GO for isolated staging**. Docker Desktop's Linux backend reported that Virtual Machine Platform is disabled. Actual container measurements, registry permissions, TLS and reverse-proxy checks remain open.

[Audit](docs/AUDIT.md) · [Screenshots](docs/qa/phase9/README.md) · [Import matrix](docs/IMPORT_CAPABILITIES.md) · [Performance](docs/PERFORMANCE.md) · [Staging checklist](docs/STAGING.md)

## Phase 8 release candidate baseline · December 3, 2026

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

## Earlier verification and remaining work

- Docker CLI 29.9.2 and Compose 5.6.1 are installed. Docker Desktop’s Linux engine did not expose its API. Container runtime limits, image size and the actual GitLab and VPS rollout remain unverified.
- The owner must review the personal drafts, confirm availability and contact settings, and upload the intended public résumé and any approved supporting assets.
- Git author identity was missing at the time of the Phase 8 handoff. Phase 9 verified the configuration and captured the baseline and audit work locally.
- Optional TOTP, OCR, legacy binary Office formats and a contact form are deferred. See the [release report](docs/RELEASE.md) for the complete handoff.

## Continue on staging

Run the GitLab quality and container gates on a configured runner. Record the immutable Harbor digest and container image size, inspect the enforced limits, and verify readiness against test data and restored media. Follow the existing-host preflight and obtain the owner's release authorization before invoking the production deploy job.
