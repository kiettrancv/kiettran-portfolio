# Implementation plan

| Phase | Deliverables | Exit checks |
|---|---|---|
| 0. Planning | Requirements, design research, data model, security and operations design | Required documents exist, references and technical sources recorded |
| 1. Foundation | Go configuration, versioned migrations, server, health, routing, auth primitives | Build, config validation, fresh and repeat migration, liveness and readiness |
| 2. Portfolio | Public routes, editorial home, projects, résumé, optional notes, SEO | Public content resolves from snapshots, unpublished content returns 404 |
| 3. CMS | Sessions and owner CLI, dashboard, content editing, media, preview, publication, revisions | Authenticated editing to publication and restore, CSRF and private media tests |
| 4. Import Studio | Bounded parsers, manual mapping, structured proposals, review and apply | Local import reaches drafts transactionally, public data remains stable |
| 5. Refinement | Responsive design, themes, keyboard use, images | Screenshots at specified widths and reduced-motion check |
| 6. Production engineering | Container, CI/CD, examples for Nginx and Harbor, backups | Compile Linux artifact, validate Compose, exercise backup and restore |
| 7. QA | Integration, browser workflows, visual, accessibility, security, performance | Record actual results and compare targets |
| 8. Release prep | Release documentation, deployment gates, limitations and rollback | Owner verification queue documented, mandatory gaps named |

Phase exit reviews precede integration of subsequent phases. Parallel work on independent modules may proceed after design and interface decisions are recorded. Production remains an owner-authorized follow-up. Preserve the repository if a verification dependency cannot be obtained.

## Release criteria

- The owner can manage, preview, publish, unpublish and restore portfolio sections through authenticated forms.
- Public pages fetch approved data only, including linked media and résumé attachments.
- Imports support TXT, Markdown, JSON, YAML, CSV, DOCX, XLSX, text PDF and HTML with documented bounds and draft-only application.
- Browser workflows cover public discovery and the edit–import–publish–restore cycle.
- Target cold-page transfer is 500 KiB, gzip public JavaScript 50 KiB, local warm p95 100 ms, idle RSS 40 MiB and container image 50 MiB.
- Release artifacts document validation, recovery, privacy, and any deferred options or unverified environment-specific checks.
