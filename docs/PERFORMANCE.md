# Performance and resource report

## December 4 Linux container smoke test

Built the release Dockerfile at revision `d81ba9a` for Linux amd64 on the owner's VM. Docker Engine 28.1.1 ran the image with a fresh isolated data mount, a read-only root filesystem, and networking disabled.

| Measurement | Observed value |
| --- | ---: |
| Image size reported by Docker Engine | 35,102,616 bytes |
| Artifact size reported by Harbor | 14,999,233 bytes |
| Idle container memory reported by Docker stats | 9.09 MiB |
| CPU quota / period reported by cgroup v1 | 50,000 / 100,000 microseconds |
| Memory limit reported by cgroup v1 | 268,435,456 bytes |

Liveness, readiness, SQLite verification and restart with the same data mount passed. The kernel reported unavailable swap-limit accounting. The idle value is one sample. Workload and peak memory measurements remain to be run with representative staging content. [Staging runtime checklist](STAGING.md)

## Phase 9 native runtime

Measured December 3, 2026 at 15:04 (UTC+7) on Windows 11 build 26200, an Intel Core i7-14650HX and 24 reported logical processors. The server, CLI and archive helper used stripped, CGO-free Go 1.27.4 builds and a synthetic loopback fixture. The server used `GOMEMLIMIT=192MiB`. Process RSS refers to the Windows working set sampled after each workload. Peak working set is cumulative across the server's run. CPU is sampled process time, with no native CPU quota. Backup stages use separate, quiesced processes.

| Workload | Work received | Working set afterward | Process CPU / elapsed | Public p95 |
| --- | --- | ---: | ---: | ---: |
| Idle | No requests | 19.32 MiB | 0.00 ms / 2,015 ms | — |
| Normal browsing | 100 warm requests, one client | 27.73 MiB | 187.50 ms / 251 ms | 4.37 ms |
| Concurrent browsing | 240 warm requests, four clients | 30.62 MiB | 453.13 ms / 204 ms | 5.72 ms |
| Administrator operations | Owner login and content mutation | 63.13 MiB | 93.75 ms / 131 ms | — |
| Image upload | 419,191-byte PNG | 70.15 MiB | 78.13 ms / 103 ms | — |
| Document intake | 1,044,000-byte retained TXT | 79.91 MiB | 31.25 ms / 32 ms | — |
| Backup snapshot | Quiesced fixture SQLite snapshot | 18.32 MiB peak | 31.25 ms / 76 ms | — |
| Backup packing | SQLite, private source and media | 8.13 MiB peak | 15.63 ms / 248 ms | — |

The comparable native run was below the original 40 MiB idle, 80 MiB normal and 192 MiB import targets. The highest observed server working set was 79.91 MiB. The warm p95 remained below 100 ms. An earlier unstripped trial measured 70.2 MiB idle, above target, and reached 117 MiB after image upload and 128.9 MiB after TXT intake. The stripped rerun matches the intended executable build flags. This comparison does not establish behavior under a 0.5 CPU quota or at maximum parser and media sizes. [Raw Phase 9 runtime evidence](qa/phase9/native-runtime-audit.json)

The homepage large-catalog benchmark used 120 published projects with approximately 86 KiB bodies and the final four marked featured. On the same native host, the median of three 12-request runs went from 43.10 to 14.49 ms per request and from 41.76 to 1.61 MiB allocated per request. These are in-process handler measurements with `httptest`, separate from RSS or the browser and HTTP results. Full collection routes still need staging measurement at large content volumes. [Benchmark](../internal/public/selection_test.go)

Phase 9 Lighthouse 13.7.0 in Edge 158 used default mobile emulation and a fresh profile. The synthetic homepage scored 100 for performance, accessibility, SEO and best practices. It transferred 155.2 KiB, including 752 bytes of gzipped JavaScript. LCP was 1.65 s, CLS was 0.0022, and total blocking time was 0 ms. Those lab results met the homepage targets. Field INP remains unmeasured. [Phase 9 Lighthouse measurements](qa/phase9/lighthouse-metrics.json)

The Docker desktop-linux API returned HTTP 500. Backend diagnostics report `WslVirtualMachinePlatformNotEnabled` and `Virtual Machine Platform not enabled / No virtualization available`. Compose rendered and the Windows run ended before container startup. The stripped static Linux amd64 server, CLI and archive binaries measured 18,329,760, 11,710,624 and 2,408,608 bytes. ELF inspection found no program interpreter or dynamic library requirements. [Staging runtime checklist](STAGING.md)

## Phase 8 baseline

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

The CPU observation represents a short, unthrottled burst on the Windows host. It averaged 3.65 core-equivalents over the burst, or about 2.02 ms of CPU per response. The TXT sample covers one common import, and the memory peak includes login and Argon2id. Large photo and Office workloads require their own profiles on staging.

Lighthouse 13.7.0 used Edge 158, a clean profile and its default mobile emulation. INP requires interaction sampling or field data and remains unmeasured. The stripped Linux amd64 server, CLI and archive binaries measured 18,284,704, 11,702,432 and 2,400,416 bytes respectively. Build, smoke, enforced resource limits and image-size capture are wired into the GitLab jobs.

## Reproduce

Build `portfolio` and `portfolio-cli` at the repository root, using the `.exe` extension on Windows. Run `pnpm install --frozen-lockfile` and `pnpm run audit` from `tests/browser`. The scripts use an isolated fixture database. On Linux, install the Playwright Chromium browser first. See [testing](TESTING.md) for flags and Windows binary overrides. [Raw measurements](qa/metrics.json)
