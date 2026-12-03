# Repository instructions

Read PLAN.md and PROGRESS.md before changing a feature. Use the documented phases and update the progress log with checks actually run. Keep source changes scoped to this Go and SQLite application.

The public site reads only published snapshots. Seed personal content into drafts for owner approval. Never invent credentials, professional outcomes, project metrics, contact details, or owner approval. Use synthetic fixtures for QA.

Keep one server process and one SQLite database. Use parameterized SQL and versioned migrations. Run each migration in a transaction and preserve the upgrade path. Preserve explicit authorization on previews, CMS routes, and private media. Render imported data as untrusted input and require review before applying drafts.

Run relevant tests after changes. Keep the worktree free of live configuration, documents, generated databases, and credentials. Make local phase commits when Git access and identity are available. Production actions and remote pushes require owner authorization.
