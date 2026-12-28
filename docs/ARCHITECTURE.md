# Architecture

FastInvoice is one Go program with embedded templates, styles, scripts and migrations. It has no build step for the frontend and needs no CGO.

```text
browser ── internal/httpui ──┐
AI client ─ internal/mcpserver ─┼─ internal/core ── SQLite
terminal ── internal/app ────┘        │
                                internal/auth
```

| Package | Responsibility |
| --- | --- |
| `cmd/fastinvoice` | Command line |
| `internal/app` | Start, port selection, single instance, shutdown, scheduled backups |
| `internal/config` | Data folder, version |
| `internal/httpui` | Routes, sessions, forms, pages, CSV |
| `internal/mcpserver` | MCP tools and approval of changes |
| `internal/core` | Business rules, validation, transactions, reports |
| `internal/auth` | Actor and permission policy |
| `internal/money` | Exact decimals and document totals |
| `internal/document` | Content of a printed page, shared by the preview and PDF |
| `internal/pdf` | PDF generation with embedded fonts |
| `internal/format` | Dates and money for display |
| `internal/backup` | Backup, validation, restore, export |
| `internal/database` | Connection and migrations |
| `internal/demo` | Sample records for `serve --demo` |
| `web` | Embedded templates and static files |

## Rules

- **`core` owns business operations.** The web interface, MCP, and the command line call shared services. Backup and restore use a dedicated manager to validate and replace workspace data.
- **Every service method asks `auth.Authorize`.** The context carries an actor with an owner and a channel. MCP actors cannot finalize documents, record payments or change settings, whatever a tool might try.
- **Totals are calculated on the server.** The live preview in the editor uses the same code as the saved document.
- **Issued documents are frozen.** They keep a copy of the business and client details. Database triggers refuse later changes.
- **Edits carry a version.** Saving an outdated form is refused instead of overwriting newer data.

## Start and stop

The program opens the data folder, applies migrations and listens on `127.0.0.1:8740`, or on the next free port up to 8749. `instance.json` holds the port of the running program. A second start sends it an authenticated request and opens its link instead of starting twice. Shutdown waits up to ten seconds for requests that are in progress.

The MCP process is separate and opens the same database. SQLite in WAL mode coordinates both.

## Sessions

The browser is connected by a link with a random token that works once. It then holds a `SameSite=Strict`, `HttpOnly` cookie. See [Security](../SECURITY.md).
