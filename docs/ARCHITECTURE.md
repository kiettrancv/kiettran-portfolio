# Architecture

A modular Go monolith uses `net/http`, templates and embedded static assets. Nginx terminates TLS. SQLite and files live on one local volume. Background work is bounded and owned by the request or application lifecycle.

```mermaid
flowchart LR
  Browser --> Nginx --> HTTP[Go server]
  HTTP --> Public[Public snapshot renderer]
  HTTP --> Admin[Session-protected CMS]
  Admin --> Import[Bounded import review]
  Public --> Store[SQLite]
  Admin --> Store
  Import --> Store
  Public --> Media[Authorized file reads]
  Admin --> Media
  CLI --> Store
```

Public routes are portfolio pages and project or note detail pages. Health is limited to generic status. Draft previews and source documents use authenticated admin routes. The CMS uses a compact sidebar and shared create/edit/publish operations, with dedicated media and import workflows.

A typed record catalog carries field definitions. Drafts, revisions, and published copies share the same validated representation. Public reads never combine a published copy with mutable draft metadata. Stable IDs support relationships, revisions and slug changes. Public templates convert Markdown through a restricted renderer. Public caches revalidate against response validators. Private routes are no-store.

Repository layouts group foundation under internal/config and internal/database, CMS persistence under internal/content, public rendering under internal/public, administration under internal/admin, and parsing under internal/importer. CLI uses the same configuration and repositories. Local commands and container workflows are documented separately.

## Stack review

- [Go downloads](https://go.dev/dl/) and [release policy](https://go.dev/doc/devel/release) identify Go 1.27.4 as stable at review.
- [Go net/http](https://pkg.go.dev/net/http), [html/template](https://pkg.go.dev/html/template) and [database/sql](https://pkg.go.dev/database/sql) provide HTTP, contextual escaping and bounded database pools.
- [SQLite WAL](https://www.sqlite.org/wal.html) supports concurrent reads on local storage. [VACUUM INTO](https://www.sqlite.org/lang_vacuum.html#vacuuminto) creates a consistent snapshot.
- [modernc SQLite](https://pkg.go.dev/modernc.org/sqlite) is the candidate CGO-free driver, BSD-3-Clause with bundled upstream SQLite under its upstream terms.
- [Go Argon2](https://pkg.go.dev/golang.org/x/crypto/argon2) provides Argon2id and [Goldmark](https://github.com/yuin/goldmark) supplies CommonMark rendering. Their licenses are BSD-3-Clause and MIT.
- [HTMX 2.0.11](https://github.com/bigskysoftware/htmx/tree/v2.0.11) is 0BSD and is limited to progressively enhanced editing. Public rendering does not load it.
- [Prism 1.30.0](https://github.com/PrismJS/prism/releases/tag/v1.30.0) is MIT and adds a small, self-hosted syntax highlighter only to pages with code. The checked-in bundle combines fixed upstream components for common infrastructure languages.

Redistribution notices for the linked Go modules and packaged browser assets are included in [THIRD_PARTY_NOTICES.txt](../THIRD_PARTY_NOTICES.txt). The final image copies the same notices into `/app`.
