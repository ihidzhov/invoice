# Route mapping

Static preview URLs are regular links. The Go column proposes canonical handler routes. A typical state-changing action can use a form POST followed by a redirect.

| Area | Static preview | Proposed Go routes |
| --- | --- | --- |
| Dashboard | `index.html` | `GET /` |
| Invoices | `invoices.html` | `GET /invoices`, `GET /invoices/{id}`, `GET /invoices/new`, `GET /invoices/{id}/edit` |
| Quotes | `quotes.html` | Same pattern under `/quotes` |
| Receipts | `receipts.html` | List, detail, new and preview under `/receipts` |
| Credit notes | `credits.html` | List, detail, new, draft edit and preview under `/credit-notes` |
| Clients | `clients.html` | List, detail, new and edit under `/clients` |
| Products and services | `products.html` | List, detail, new and edit under `/products` |
| Payments | `payments.html` | List, detail and new under `/payments` |
| Expenses | `expenses.html` | List, detail, new and edit under `/expenses` |
| Reports | `reports.html` | `GET /reports`, `GET /reports.csv` |
| Settings | `settings.html?section=business` | `GET /settings/{section}` and `POST /settings/{section}` |
| Backup | `backup.html` | `GET /backup`, `POST /backups`, `GET /backups/{id}/download`, `POST /backups/restore`, `GET /data/export`, `POST /data/import` |
| MCP | `mcp.html` | `GET /settings/mcp`, `POST /settings/mcp`, a read-only activity route |
| Setup | `setup.html` | `GET /setup`, `POST /setup` |

Preview records use `?id=...` for detail and `&view=edit|preview|print` for operations that display a page. New forms use `?view=new`. Optional prefills are `client` for invoices, `invoice` for payments and credit notes, and `payment` for receipts. Client detail tab names are `overview`, `invoices`, `quotes`, `payments`, `balances`, and `activity`.

Use `q`, `client`, `state`, `from`, `to`, `currency`, `sort`, `direction` and `page` where applicable. Client and catalog lists add `activity` and `kind`. Expenses add `category`, payments add `method`, and reports select a `report`. The current table controls run in the browser.

Suggested write endpoints are `POST /{resource}` for creation, `POST /{resource}/{id}` for edits and `POST /{resource}/{id}/{action}` for state transitions. Use dedicated preview and print GET routes sharing document markup. Scope exports to the selected rows or the full filtered result, and include currency in monetary exports.
