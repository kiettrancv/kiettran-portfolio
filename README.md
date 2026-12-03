# KietTran Portfolio CMS

A server-rendered engineering portfolio and single-owner content management system for kiettran.site. The architecture uses one Go application, SQLite, local media storage and the existing Nginx reverse proxy.

## Run locally

Use Go 1.27.4 or let a compatible Go installation download the pinned toolchain. The first run creates the SQLite database and applies migrations. Public pages read only published records.

```bash
go run ./cmd/cli migrate
go run ./cmd/cli seed
go run ./cmd/server
```

Open [the local portfolio](http://localhost:8080/) or [the admin login](http://localhost:8080/admin/login). To initialize or rotate the owner, provide one newline-terminated password through standard input.

```bash
IFS= read -rs portfolio_password
printf '%s\n' "$portfolio_password" | go run ./cmd/cli owner set kiet
unset portfolio_password
```

In PowerShell 7, use the following equivalent.

```powershell
$portfolioPassword = Read-Host -MaskInput 'Owner password'
$portfolioPassword | go run ./cmd/cli owner set kiet
Remove-Variable portfolioPassword
```

To see a populated demonstration, set `DATA_DIR` to a separate, empty local directory and run `go run ./cmd/cli seed --demo` before starting the app with the same environment. The demo uses fictional content. A demo database cannot start in production mode.

In the CMS, verify the seeded drafts, publish approved records, and upload a résumé PDF through Media. Approve the PDF for published use, choose it in a résumé record, set the record as current, then publish. Use Import Studio for local document extraction, review, and draft application.

## Guides

- [Implementation plan](PLAN.md)
- [Design system](DESIGN.md)
- [Requirements](docs/REQUIREMENTS.md)
- [Current status](PROGRESS.md)
- [Content imports](docs/IMPORT_SYSTEM.md)
- [Testing](docs/TESTING.md)
- [Visual QA](docs/qa/README.md)
- [Performance measurements](docs/PERFORMANCE.md)
- [Phase 9 audit](docs/AUDIT.md)
- [Import capability matrix](docs/IMPORT_CAPABILITIES.md)
- [Staging verification checklist](docs/STAGING.md)
- [Engineering release report](docs/RELEASE.md)
- [Deployment](docs/DEPLOYMENT.md)
- [Operations runbook](docs/RUNBOOK.md)

Supplied personal details will be seeded as editable drafts and require owner review before publication. Production deployment requires explicit owner authorization.
