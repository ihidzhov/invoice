# Backend handoff

The preview is an HTTP-served multi-page frontend. Replace the browser persistence adapter with Go handlers and render initial screens through `html/template`. Navigation and record links are ordinary URLs. Keep JavaScript for editing line items, inline calculations, autocomplete, UI disclosure and the live preview.

## Templates and data flow

Split the common HTML shell into a base template, sidebar, topbar, page header and main block. Share partials for status badges, input fields and validation errors, record table controls, empty states and document parties, lines, totals and notes. Pass a page-specific view model containing its current filters, action permissions, formatted server totals and related records. Keep client and business snapshots attached to issued documents.

Render validation errors beside the corresponding inputs and preserve submitted values. Provide explicit states for 404, invalid input, storage failure, and concurrent modification. The current toast pattern can display one-time messages after successful redirects.

## Operations

- Implement record creation, updates, archive or restore, filtering, sorting and pagination.
- Reserve document numbers and validate transitions in a database transaction. Require current record state or a version token for changes, including quote conversion, issuing, voiding, deleting and recording payments.
- Calculate totals on the server from decimal input. Use a deliberate rounding policy shared with previews. Enforce currency matches and credit and payment limits atomically. Preserve allocated numbers and all issued document snapshots.
- Keep payment recording separate from sending or moving money. Add an audit trail recording each transition. Implement explicit refund handling if required.
- Provide transactionally consistent imports and backups, storage management, scheduling, and restore validation by format version.
- Build the authoritative MCP registration and activity log in Phase 2. Verify supported transport and permissions per client. Configuration in this frontend is illustrative and produces no connections. Enforce write confirmation on the server.
- Render financial reports and filtered exports from the same authoritative queries. Apply export escaping and return UTF-8 CSV with a currency column or fixed report currency.
- Keep regular GET routes usable when client-side scripts are unavailable after server integration. Use request forgery protection for write operations. Treat imported files, logos, notes and manual names as untrusted data.

## Preserving the interface

Retain the vendor CSS and MIT notices. Reuse the CSS classes and theme tokens in `app.css`. Keep printable content in an isolated document container so the same markup is used for preview and print. The browser PDF workflow is usable today. Server-generated PDFs can be added later with independent layout checks on A4 and US Letter.

`web/mock/store.js` and `seed.js` implement preview persistence and fictional fixtures. The static server has no application API and cannot schedule backups, serve MCP, or coordinate browser tabs transactionally. Keep any fixture data opt-in for production. The code displays English interface copy and supports selectable number and date formats.
