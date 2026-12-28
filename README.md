# FastInvoice

FastInvoice is an invoicing application for freelancers and small businesses that runs on your own computer. It is one program with a built-in database. There is no account, no subscription and no cloud service, and it works without an internet connection.

New workspaces use US defaults: US dollars, US Letter paper, MM/DD/YYYY dates, Sales Tax and Net 30. Other currencies, addresses, date formats, tax names and A4 paper are available in the settings.

## What it does

- Invoices, quotes, receipts and credit notes in five templates, with PDF download and browser printing
- Clients, a catalog of products and services, payments and expenses
- Named tax rates, non-taxable lines, taxable shipping and tax-exempt transactions
- A dashboard, reports by period, client, product and tax, and CSV export
- Backups, automatic backups while the program runs, restore, and JSON export
- An optional connection for AI clients through the Model Context Protocol (MCP), turned off by default

## Start

There is no published release yet. With [Go](https://go.dev/dl/) 1.27 or newer installed, run this in the project folder:

```sh
go run ./cmd/fastinvoice
```

Or build a program that you can move anywhere:

```sh
go build -o fastinvoice ./cmd/fastinvoice
./fastinvoice
```

On Windows, use `go build -o fastinvoice.exe ./cmd/fastinvoice`.

Your browser opens the first-run setup at `http://127.0.0.1:8740`. To stop FastInvoice, choose **Quit FastInvoice** in the menu with your business name, or press Ctrl+C in the terminal.

To look around with sample records, run `fastinvoice serve --demo`. The sample workspace has its own data folder and never mixes with your records.

The [installation guide](docs/INSTALLATION.md) covers ready-made programs, updates, data folders and common problems.

## Your data

All records are in one folder on your computer:

| System | Folder |
| --- | --- |
| Windows | `%LOCALAPPDATA%\FastInvoice` |
| macOS | `~/Library/Application Support/FastInvoice` |
| Linux | `~/.local/share/fastinvoice` |

The database is not encrypted. Protect your computer account, and keep a copy of your backups on another device. See [Backup and restore](docs/BACKUP.md).

## Taxes and legal requirements

FastInvoice applies the tax rates you enter. It does not determine rates, nexus or taxability, it does not file returns, and it does not check documents against the invoicing rules of any country. You are responsible for the tax and invoicing requirements that apply to your business.

## Limits

- One business and one person per workspace, on one computer. There is no login, network access or sync.
- One tax per line. Enter combined state and local rates as one rate.
- FastInvoice records payments but does not process them, and it does not send email.
- PDF download supports Latin, Greek and Cyrillic text. For Chinese, Japanese, Korean, Arabic, Hebrew or Indic text and emoji, use **Print** and save as PDF in the browser.
- It is not accounting software: there is no double-entry ledger, payroll, 1099 or e-invoicing.

## Documentation

- [Installation](docs/INSTALLATION.md)
- [Backup and restore](docs/BACKUP.md)
- [AI clients and MCP](docs/MCP.md)
- [Financial calculations](docs/FINANCIAL-CALCULATIONS.md)
- [Architecture](docs/ARCHITECTURE.md), [database](docs/DATABASE.md), [routes](docs/ROUTES.md) and [frontend](docs/FRONTEND.md)
- [Development](docs/DEVELOPMENT.md) and [contributing](CONTRIBUTING.md)
- [Security](SECURITY.md)
- [Future Server Mode](docs/FUTURE-SERVER-MODE.md)
- [Changelog](CHANGELOG.md)

Licenses of the included fonts, styles, icons and libraries are in [web/static/vendor](web/static/vendor).
