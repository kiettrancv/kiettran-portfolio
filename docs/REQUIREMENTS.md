# Requirements

## Public portfolio

Deliver site shell and routes for home, about, project index and detail, experience, skills, education, certifications, résumé, contact, optional notes and note detail, privacy, robots, sitemap, liveness and readiness. Provide accessible navigation, editorial project presentation, print-friendly résumé, approved PDF downloads, direct contact controls and SEO metadata. Use explicit professional, homelab, training, project and learning contexts. Seed personal material for review and show no private source data.

## Administration

Provide a single-owner authenticated CMS with real draft and publication counts. Offer profile, experience, education, skills and categories, projects, certifications, résumé, notes, media, pages and sections, navigation, appearance, import history, revisions, SEO, settings, security and backup status. Content operations include ordering, search, filtering, duplicate, revision restore and confirmed archive. Records use typed field schemas with Markdown, date, relationship and media controls. Site customization uses approved values and form inputs.

## Publication and import

Use optimistic version checks, immutable revision history, authenticated preview and atomic publication. Retain referenced assets historically and check current publication at download time. Ingest local text, structured data, supported documents and images through bounded processing. Compare proposed changes and retain evidence, show conflicts, apply only selected edits as drafts and require publication separately. External AI is optional, disabled by default and requires an explicit, per-request filtered-data approval flow when supported.

## Non-functional criteria

- Target WCAG 2.2 AA across six viewport widths from 375 to 1920 CSS pixels.
- Provide an HTML-first experience with light and dark themes and reduced motion support.
- Go logs structured request metadata, enforces timeouts and supports graceful shutdown.
- One non-root app container, 0.5 CPU and 256 MiB limits, no database service, loopback Nginx upstream.
- Measure idle ≤40 MiB, normal ≤80 MiB, import ≤192 MiB, image ≤50 MiB, initial transfer ≤500 KiB and warm p95 ≤100 ms. Audit Lighthouse targets of at least 95 for performance, accessibility and SEO and capture LCP, CLS and interaction timing when measurable.
- Verify backups through an isolated restoration and record CI and security check results.
