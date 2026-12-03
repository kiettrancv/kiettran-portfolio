# Local performance report

Measured December 3, 2026 at 14:30 (UTC+7) on Windows 11 with an Intel Core i7-14650HX. The host reported 24 logical processors. The application used Go 1.27.4, the pinned SQLite driver, default development settings, and a separate database containing synthetic portfolio entries. The server listened on loopback. The warm HTTP sample used four clients and alternated the homepage and the registry case study.

| Metric | Local observation | Target |
|---|---:|---:|
| Idle server working set | 19.3 MiB | ≤40 MiB |
| Warm public-workload working set after 240 requests | 30.6 MiB | ≤80 MiB |
| Lifetime working-set peak after owner login and 0.96 MiB TXT import | 72.9 MiB | ≤192 MiB |
| Warm public response p50 / p95 | 1.63 ms / 4.50 ms | p95 ≤100 ms |
| Warm workload CPU | 484 ms CPU across 133 ms wall time | 0.5 CPU container limit |
| TXT upload and extraction to review redirect | 21.1 ms wall / 46.9 ms CPU | Bounded by parser and request timeouts |
| Homepage transfer | 154.4 KiB | ≤500 KiB |
| Homepage JavaScript, gzipped | 752 bytes | ≤50 KiB |
| Lighthouse Performance | 100 | ≥95 |
| Lighthouse Accessibility | 100 | ≥95 |
| Lighthouse SEO | 100 | ≥95 |
| Lighthouse Best Practices | 100 | — |
| Lighthouse LCP | 1.66 s | ≤2.5 s |
| Lighthouse CLS | 0.0022 | ≤0.1 |
| Lighthouse Total Blocking Time | 0 ms | — |

The CPU observation represents a short, unthrottled burst on the Windows host. It averaged 3.65 core-equivalents over the burst, or about 2.02 ms of CPU per response. The 0.5 CPU and 256 MiB memory limits are configured in Compose and checked by the GitLab Docker job. Container runtime enforcement has yet to be measured on the intended deployment engine. The TXT sample covers one common import, and the memory peak includes login and Argon2id. Large photo and Office workloads require their own profiles on staging.

Lighthouse 13.7.0 used Edge 158, a clean profile and its default mobile emulation. INP requires interaction sampling or field data and remains unmeasured. The stripped Linux amd64 server, CLI and archive binaries measured 18,284,704, 11,702,432 and 2,400,416 bytes respectively. The Linux Docker engine was unavailable on the local host, so the production image size remains unmeasured. Build, smoke, enforced resource limits and image-size capture are wired into the GitLab jobs.

## Reproduce

Build `portfolio` and `portfolio-cli` at the repository root, using the `.exe` extension on Windows. Run `pnpm install --frozen-lockfile` and `pnpm run audit` from `tests/browser`. The scripts use an isolated fixture database. On Linux, install the Playwright Chromium browser first. See [testing](TESTING.md) for flags and Windows binary overrides. [Raw measurements](qa/metrics.json)
