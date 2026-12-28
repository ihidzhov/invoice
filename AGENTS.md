# Project instructions

Не се съгласявай автоматично с мен. Ако променяш предишната си препоръка, обясни конкретно кой нов факт или пропуснато ограничение налага промяната.

FastInvoice is a local invoicing application: one Go program with SQLite, Go templates and vanilla JavaScript. Read [the architecture](docs/ARCHITECTURE.md) before changing the structure.

- Keep the frontend buildless and offline-capable. Use conventional HTML forms, vanilla JavaScript and locally vendored Tabler assets. See [the frontend guide](docs/FRONTEND.md).
- Keep business rules in `internal/core`; HTTP, MCP and the command line only call it. Every service method checks a permission.
- Use exact integers for money. The rules are in [Financial calculations](docs/FINANCIAL-CALCULATIONS.md).
- Never change a released migration, and never change issued documents.
- Keep US defaults in settings, not in business logic. Do not add automatic tax rates or claims of tax compliance.
- MCP must not gain tools that finalize, pay, delete, restore, or access files, SQL or a shell.
- Only Local Mode is in scope. Do not add accounts, network access or sync.
- No CGO, Node.js, telemetry or external requests.

Before committing, run `gofmt -l cmd internal web`, `go vet ./...` and `go test ./...`. Use a separate `--data-dir` for manual tests. Do not push, tag or publish without explicit permission.
