# Database

## Schema design

```mermaid
erDiagram
    USERS ||--o{ SESSIONS : authorizes
    RECORDS ||--o{ CONTENT_REVISIONS : retains
    RECORDS ||--o| PUBLISHED_SNAPSHOTS : publishes
    RECORDS ||--o{ RECORD_MEDIA : references
    MEDIA_ASSETS ||--o{ RECORD_MEDIA : protects
    IMPORT_JOBS ||--o{ IMPORT_CHANGES : proposes
```

- `schema_migrations` tracks applied versioned files. Migration transactions update it only after applying SQL successfully.
- `users` is a singleton owner with a salted password verifier. `sessions` holds token digests, CSRF tokens and expiry and references the owner.
- `records` stores typed content with stable IDs, locale, kind, unique kind/locale/slug, ordering, enabled and featured flags, versions, private states and timestamps. Entity-specific fields are defined in a Go catalog and stored as constrained JSON.
- `content_revisions` contains prior record states. Revisions intentionally survive archiving.
- `published_snapshots` holds independently readable immutable payloads replaced transactionally. A public slug is unique within kind and locale. Disabling or unpublishing removes its public entry atomically.
- `media_assets` stores MIME, label, dimensions, size and visibility. The stable random identifier is the storage filename. `record_media` tracks draft, published and historical references. Public serving also requires current published usage.
- `record_links` validates stable relationship targets for skills, project evidence, experience and certifications. Public pages resolve relationships against published snapshots.
- `audit_logs` stores action, entity identifier and timestamp without source documents, secrets, or request bodies.
- Import job and proposal tables keep bounded source evidence and status. See [import system](IMPORT_SYSTEM.md).

## Concurrency and migration

Use a bounded pool with WAL, foreign keys and busy timeout enabled for each connection. Use immediate short write transactions and optimistic records versions. Defer streaming files, parsing and rendering until after database writes complete. Restrict SQLite to a local filesystem on one host.

Run migrations at startup and through the CLI. Use backups before upgrades and forward-compatible migrations where possible. Never substitute a copy of only the main active database file for a consistent snapshot. Quiesce file mutations when capturing both database and media files. Restore to a new location and verify integrity before switching the service.
