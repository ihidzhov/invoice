# Changelog

## 0.2.0

Download the version for your computer from the [FastInvoice website](https://fastinvoicepdf.com/software/#download), which also has installation instructions. The programs are not signed yet, so Windows and macOS can show a warning the first time.

### Added

- Start with a click: a Mac app for Apple silicon and Intel, and a Windows program without a console window
- A Go program with an embedded SQLite database that replaces the browser-only preview
- Server-side clients, products, invoices, quotes, receipts, credit notes, payments with reversal, expenses, dashboard and reports
- Direct PDF download in five templates
- US defaults, structured addresses, DBA name and business identifiers, payment terms and payment methods
- Named tax rates, non-taxable lines, taxable shipping and tax-exempt transactions
- Validated backup and restore, automatic backups, JSON export and import
- A local MCP server with 18 read tools and 5 write tools, off by default
- A ChatGPT plugin ZIP to download under **AI & MCP → ChatGPT Desktop**. It is experimental: its import and use in ChatGPT have not been verified, and it depends on your ChatGPT account
- Commands `serve`, `stop`, `backup`, `mcp`, `version` and `help`
- Sample records through `serve --demo`

### Changed

- Draft documents have no number until they are issued.
- A new workspace is empty.

### Removed

- The browser-only storage used by the static preview. The current build creates a new SQLite workspace and does not import preview data.

## Earlier development preview (0.1.0)

- Static preview of the interface
