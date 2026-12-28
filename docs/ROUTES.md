# Routes

All routes need a connected browser, except static files, `/session` and the signed control requests. Page forms use POST and normally redirect after a successful change. Browser POST requests require a CSRF token. CLI control requests use a separate signed request.

`{documents}` is `invoices`, `quotes`, `credit-notes`, or `receipts`. `{drafts}` excludes receipts. `{records}` is `clients`, `products`, `payments`, or `expenses`. `{editable}` excludes payments.

| Area | Routes |
| --- | --- |
| Dashboard and search | `GET /`, `GET /search?q=` |
| Documents | `GET /{documents}`, `/{documents}/new`, `/{documents}/{id}`, `/{documents}/export.csv`, `/{drafts}/{id}/edit` |
| Document output | `GET /{documents}/{id}/preview`, `/print`, `/pdf`, each with optional `template` and `paper` |
| Save a document | `POST /{documents}`, `POST /{drafts}/{id}` |
| Calculate without saving | `POST /{drafts}/live` |
| Change the state | `POST /{drafts}/{id}/{action}`: `issue`, `send`, `accept`, `reject`, `void`, `delete`, `duplicate`, `convert` |
| Credit note lines | `GET /credit-notes/lines?invoice=` |
| Records | `GET /{records}`, `/{records}/new`, `/{records}/{id}`, `/{records}/export.csv`, `/{editable}/{id}/edit` and `POST /{records}`, `POST /{editable}/{id}` |
| Archive | `POST /clients/{id}/archive`, `/restore`; the same for products |
| Reverse a payment | `POST /payments/{id}/reverse` |
| Reports | `GET /reports`, `GET /reports.csv` |
| Settings | `GET` and `POST /settings/{section}`, `GET /settings/appearance/preview`, `POST /theme` |
| Setup | `GET` and `POST /setup` |
| Backup | `GET /backup`, `POST /backups`, `GET /backups/{id}/download`, `GET /data/export`, `POST /backup/inspect`, `/backup/restore`, `/backup/schedule` |
| MCP | `GET` and `POST /settings/mcp`, `GET /settings/mcp/chatgpt-plugin.zip`, `POST /settings/mcp/requests/{id}/approve` or `/reject` |
| Logos | `POST /logos`, `GET /assets/{id}` |
| Session | `GET /session?token=`, `POST /quit` |
| Second start and `stop` | `POST /-/control/launch`, `POST /-/control/stop`, signed with the session key |

Receipts are created from a payment and cannot be edited. Payments cannot be edited; reverse them instead.

Addresses of the former static preview, such as `/invoices.html`, redirect to the new pages.
