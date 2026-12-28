# Security

## Report a problem

Please report vulnerabilities privately through **Security → Report a vulnerability** in the GitHub repository, if it is available there. Otherwise, open an issue that asks for a private contact and leaves out the details. Do not attach real invoices, databases or backups.

## What is protected

FastInvoice is made for one person on a computer they trust.

| Threat | Protection |
| --- | --- |
| Other devices on the network | The program listens on `127.0.0.1` only |
| Websites that you visit | One-time connection link, `SameSite=Strict` cookie, CSRF tokens, and checks of origin and host name against DNS rebinding |
| Harmful text in records | Escaped templates, a strict content security policy, and neutralized formulas in CSV files |
| Harmful backup files | Size limits, no paths from archives, an exact schema check and full validation before anything changes |
| Harmful logos | Only decoded PNG, JPEG and WebP images up to 400 KB |
| AI clients | Off by default, separate permissions for each kind of access, approval of changes, and no tools for finalizing, payments, deletion, files, SQL or commands |

FastInvoice makes no requests to the internet. It has no telemetry and no update check. Links to websites open only when you click them. Logs contain no session tokens, form contents or MCP arguments.

## What is not protected

- **The database, backups and exports are not encrypted.** Use disk encryption and a password for your computer.
- Other programs and administrators under your computer account can read the data folder. It also contains `session.key`, which gives access to the workspace.
- Browsers share cookies between all ports of `127.0.0.1`. Another local web server that you open in the same browser can receive the FastInvoice cookie. Do not run local servers that you do not trust.
- An AI client may send what it reads to its provider.
- Release programs are not signed. Compare the checksum and get them only from a source you trust.

Do not enter Social Security Numbers. FastInvoice refuses values in that format in the tax ID fields, but it cannot recognize them in notes or other text.

## Supported versions

Only the latest version receives fixes.
