# Changelog

## 0.2.0 – unreleased

### Added

- A Go program with an embedded SQLite database that replaces the browser-only preview
- Server-side clients, products, invoices, quotes, receipts, credit notes, payments with reversal, expenses, dashboard and reports
- Direct PDF download in five templates
- US defaults, structured addresses, DBA name and business identifiers, payment terms and payment methods
- Named tax rates, non-taxable lines, taxable shipping and tax-exempt transactions
- Validated backup and restore, automatic backups, JSON export and import
- A local MCP server with 18 read tools and 5 write tools, off by default
- Commands `serve`, `stop`, `backup`, `mcp`, `version` and `help`
- Sample records through `serve --demo`

### Changed

- Draft documents have no number until they are issued.
- A new workspace is empty.

### Removed

- The browser storage of the preview. Data saved there is not imported.

## 0.1.0

- Static preview of the interface
