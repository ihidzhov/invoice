# Security

## Report a vulnerability

If GitHub’s private vulnerability reporting is enabled, use **Security → Report a vulnerability** in this repository. Otherwise, open an issue asking for a private contact and omit the vulnerability details. Include the version and operating system in your private report, with steps that use fictional data. Keep real invoices, database files, backups, and access credentials out of reports.

The current source is the reference for reports. There is no published support window.

## Local access

FastInvoice is designed for one person on a trusted computer. It listens on `127.0.0.1`. Keep it local, including when you use MCP.

| Area | How FastInvoice handles it |
| --- | --- |
| Browser session | A short-lived, one-time connection link establishes a session in the browser. Requests have host, origin, and CSRF checks. |
| User-entered content | Templates escape user input. The content security policy limits browser resources. CSV exports neutralize spreadsheet formulas. |
| Import and restore | FastInvoice checks file size, schema, integrity, and business data before replacing the workspace. |
| Logos | Uploads accept decoded PNG, JPEG, and WebP files up to 400 KB. |
| MCP | Access starts disabled. Separate permissions govern reads and writes, and write confirmation is on by default. Available tools cannot issue documents, record payments, delete records, restore backups, or access the filesystem or shell. |

FastInvoice has no telemetry, update check, or hosted account. The application serves its own assets. Links to external websites open when you follow them. [Architecture](docs/ARCHITECTURE.md)

## Data on your computer

- The SQLite database, backups, and exports are **unencrypted**. Protect your computer account, use disk encryption when available, and keep exported copies in a private location.
- Other programs and administrators with access to your computer account can read the data folder. Its `session.key` is sensitive.
- Browsers share cookies across ports on the same host. Only open local web services you trust in the browser you use for FastInvoice.
- When you enable MCP, the AI client receives the results of its calls and may send them to its provider. [MCP permissions and client setup](docs/MCP.md)
- Build archives are unsigned. Verify their published checksum and obtain them from a source you trust.

Avoid entering Social Security numbers. FastInvoice rejects values in that format in the tax ID fields. Free-text fields such as notes can still hold sensitive information.
