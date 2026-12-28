<div align="center">
  <img src="web/static/images/fastinvoice.svg" alt="FastInvoice logo" width="72" height="72">
  <h1>FastInvoice</h1>
  <p><strong>Professional invoices. Your data stays yours.</strong></p>
  <p>Free, local-first invoicing for freelancers and small businesses. Create PDFs, track what you’re owed, and keep your business records on your own computer.</p>
  <p>
    <a href="docs/INSTALLATION.md"><img src="https://img.shields.io/badge/Go-1.27%2B-007d9c?logo=go&amp;logoColor=white" alt="Go 1.27 or newer"></a>
    <a href="docs/DATABASE.md"><img src="https://img.shields.io/badge/Storage-SQLite-2563ad?logo=sqlite&amp;logoColor=white" alt="SQLite storage"></a>
    <a href="#privacy-and-data-ownership"><img src="https://img.shields.io/badge/Mode-Local%20first-176b58" alt="Local-first mode"></a>
    <a href="docs/MCP.md"><img src="https://img.shields.io/badge/MCP-Optional-5553a5" alt="Optional MCP"></a>
  </p>
  <p>
    <a href="#get-started">Get started</a> ·
    <a href="docs/SCREENSHOTS.md">Screenshots</a> ·
    <a href="#mcp-integration">MCP integration</a> ·
    <a href="docs/README.md">Documentation</a> ·
    <a href="https://fastinvoicepdf.com">Website</a>
  </p>
</div>

[![FastInvoice dashboard showing paid and outstanding invoices, expenses, and a revenue chart](docs/assets/screenshots/dashboard.webp)](docs/SCREENSHOTS.md)

*The running desktop demo, shown with fictional business records. [See the complete gallery](docs/SCREENSHOTS.md).*

## What you can do

| | |
| --- | --- |
| **Create polished PDFs** | Issue invoices, convert accepted quotes into invoices, and create receipts or credit notes. Choose from five document templates, add your logo, and download a PDF or print on US Letter or A4. Share the downloaded PDF using your own email or messaging app. |
| **Keep track of what you’re owed** | Record full or partial payments, see overdue invoices and upcoming due dates, and reverse a payment if you entered it incorrectly. |
| **Reuse your business details** | Save clients, products, services, payment terms, and tax rates. Set discounts, choose which lines and shipping are taxable, and record exemptions. |
| **See how business is going** | Review cash flow, expenses, and sales by period, client, or product. Filter reports by currency and export CSV for your spreadsheet. |
| **Keep a copy of your workspace** | Download a ZIP backup, schedule backups while FastInvoice is running, or export business records as JSON. Restore a backup when you move to another computer. |

FastInvoice runs as a single Go executable with a built-in SQLite database. It opens in your browser and works offline once built, with no account, subscription, or separate database server.

## Get started

**Download.** Get FastInvoice for Windows, macOS or Linux from the [website](https://fastinvoicepdf.com/software/#download) or [GitHub Releases](https://github.com/ihidzhov/invoice/releases).

**Build from source.** Install [Go 1.27 or newer](https://go.dev/dl/) and run these commands from the repository root:

```sh
go build -o fastinvoice ./cmd/fastinvoice
./fastinvoice serve --demo
```

On Windows (PowerShell):

```powershell
go build -o fastinvoice.exe ./cmd/fastinvoice
.\fastinvoice.exe serve --demo
```

The demo opens in your browser with a separate workspace of sample invoices, clients, and payments. To start your own workspace, quit the demo using the business menu or Ctrl+C, then run `./fastinvoice` (Windows: `.\fastinvoice.exe`) and follow first-run setup.

The application normally starts at port `8740` on your computer. If your browser didn’t open, run `./fastinvoice serve --no-browser` and open the one-time link it prints. See the [installation guide](docs/INSTALLATION.md) for all CLI options, default data folders, and troubleshooting.

## MCP integration

Connect a compatible AI client to `fastinvoice mcp` over standard input and output to ask about overdue invoices, look up a client, or prepare a draft. MCP is off by default. In **AI & MCP**, you can allow reads, enable writes separately, and review proposed changes before approving them. Issuing documents, recording payments, and restoring backups stay in FastInvoice.

The [MCP guide](docs/MCP.md) covers setup for Claude Desktop, Claude Code, and ChatGPT Desktop, plus the tool list and permissions.

## Privacy and data ownership

Your business records are stored in `fastinvoice.db` in your [local data folder](docs/INSTALLATION.md#where-your-data-lives). FastInvoice has no telemetry or hosted account and listens on your computer’s loopback interface. The demo has its own data folder. An AI client you connect can receive the records you authorize and may send them to its provider.

Database files, backups, and exports are unencrypted. Keep a backup on a separate device and protect copies as you would your invoices. [Backup and restore](docs/BACKUP.md) · [Security model](SECURITY.md)

## Technology stack

**Go** for the application and CLI, **SQLite** for local storage, and **Go templates, Tabler, and vanilla JavaScript** for the browser interface. The executable embeds static assets and fonts for PDF generation, with no frontend build step or external runtime assets. [Architecture](docs/ARCHITECTURE.md) · [Development](docs/DEVELOPMENT.md)

## Documentation

| I want to… | Read |
| --- | --- |
| Install, update, or troubleshoot FastInvoice | [Installation](docs/INSTALLATION.md) |
| Browse the application | [Screenshot gallery](docs/SCREENSHOTS.md) |
| Back up or move my business records | [Backup and restore](docs/BACKUP.md) |
| Connect an AI client | [MCP](docs/MCP.md) |
| Understand taxes, rounding, balances, and reports | [Financial calculations](docs/FINANCIAL-CALCULATIONS.md) |
| Develop or contribute | [Documentation index](docs/README.md) · [Contributing](CONTRIBUTING.md) |

## Roadmap

The current application supports one business and one person per local workspace. Multi-user network access is documented as a [possible future Server Mode](docs/FUTURE-SERVER-MODE.md), with no release date. See the [changelog](CHANGELOG.md) for the changes in the current build.

## FAQ

### Can I use a different currency or paper size?

Yes. New workspaces default to USD, US Letter, U.S. date formatting, and Net 30. Settings let you change currencies, paper, addresses, date formats, and tax labels. Reports show one currency at a time.

### Does FastInvoice collect payments, email invoices, or file taxes?

FastInvoice records payments you receive and downloads PDFs for you to share. It applies the rates you enter. Payment processing, outgoing email, automatic tax determination, filing, and a double-entry accounting ledger are outside the current application.

### Which languages work in downloaded PDFs?

The built-in PDF renderer supports Latin, Greek, and Cyrillic. For scripts such as Chinese, Japanese, Korean, Arabic, Hebrew, and Indic scripts, or for emoji, use **Print / Save PDF** in a browser with the appropriate fonts.

### Can I access a workspace from two computers?

The current application is single-user and local. Use a [backup](docs/BACKUP.md) to move a workspace. Restore replaces the destination workspace.

## Contributing

Start with the [contribution guide](CONTRIBUTING.md) and [development setup](docs/DEVELOPMENT.md). For vulnerability reports, use the process in [SECURITY.md](SECURITY.md).

## License

FastInvoice is available under the [MIT License](LICENSE). Bundled dependencies and assets retain their own licenses. See the [third-party notices](web/static/vendor/LICENSE-third-party) and [Tabler asset notices](web/static/vendor/tabler/README.md).
