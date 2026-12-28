# Frontend guide

## Running the preview

Serve `web/` with `python3 -m http.server 8000 --bind 127.0.0.1 --directory web`. A static HTTP origin is needed for ES modules and browser storage. The UI runs without internet access as long as that local server is reachable.

## Code layout

| Location | Role |
| --- | --- |
| `web/*.html` | Independent HTML entry points with a shared shell structure. Navigation performs full page loads. |
| `web/static/js/main.js` | Sidebar, header, quick create, global search, theme and module initialization. |
| `web/static/js/ui.js` | Shared panel, form field, status badge, table, notification and dialog helpers. |
| `web/static/js/domain.js` | Financial calculations, currency amounts, dates and numbering. |
| `web/static/js/documents.js` and `editor.js` | Sales lists, actions, editor and preview. |
| `web/static/js/print.js` and `web/static/css/print.css` | Document markup, print treatment and the five layouts. |
| `web/static/js/directory.js` | Client, catalog, payment and expense pages. |
| `web/static/js/insights.js` | Dashboard and reports. |
| `web/static/js/settings.js` and `system.js` | Settings, setup, backups and the MCP integration preview. |
| `web/mock/` | Deterministic fictional seed records and the local storage adapter. |
| `web/static/vendor/tabler` | Tabler CSS 1.8.6, selected Tabler Icons 3.62.0 and upstream MIT license texts. |

The browser preview uses a system font stack and native controls for date selection, autocomplete, modal dialogs, file selection and printing. CSS handles theme tokens, responsive layout and printer-friendly documents.

## Verification

Start at the dashboard. Use an isolated browser profile so that a test run starts with clean demo data. Check narrow tables by scrolling the table region. Check the keyboard path through sidebar, search, form controls and dialogs.

For print verification, open an invoice preview, switch through Classic, Modern, Minimal, Corporate and Compact, and print each on A4 and US Letter. Use a fixture with enough rows for multiple pages and include a long description, discounts, multiple tax rates and payment details. The print stylesheet repeats table headers and hides the application shell.

To verify internet independence, block external requests in browser automation while leaving the localhost server reachable. About and MCP include explicit documentation links for users who choose to open them.

The Phase 1 pass used an isolated Chromium profile at 1440, 1280, 768 and 390 CSS pixels. It exercised 14 entry pages and five additional views at each width, then captured light and dark screenshots and checked page overflow. The browser tests covered invoice calculations, draft saves, issuance, partial payments, quotes, credit notes, receipt creation, archive, setup, preview, report selection, downloads and a confirmed JSON restore. External HTTPS requests were blocked during the responsive pass.

Ten PDF files were generated from a 42-line fixture with a logo, mixed tax rates, discounts and a long description. PDFKit verified the A4 and US Letter page dimensions and the presence of the final item and payment notes. Rasterized pages were inspected for each template.

## Design references

Use Tabler's form labels and controls, responsive table wrappers, navigation vocabulary and semantic color conventions. The workspace layout groups resources by task. Monetary values use aligned tabular figures and are always tied to a single currency. [Tabler form examples](https://preview.tabler.io/form-elements.html) · [Tabler table examples](https://preview.tabler.io/tables.html) · [Tabler navigation examples](https://preview.tabler.io/navigation.html)
