# Frontend guide

Pages are HTML from Go templates. Forms and links work as in any website, and vanilla JavaScript modules improve them. There is no build step, and everything is served from the program, so the interface works offline.

| Location | Role |
| --- | --- |
| `web/templates/layout.html` | Sidebar, header, dialogs |
| `web/templates/components.html` | Fields, buttons, tables, tabs |
| `web/templates/paper.html` | Printed document |
| `web/templates/editor-parts.html` | Line item of the editor |
| `web/templates/pages` | One file per type of page |
| `web/static/js/theme.js`, `app.js`, `ui.js` | Theme, navigation, search, forms, dialogs |
| `web/static/js/editor.js`, `records.js` | Document editor, lists |
| `web/static/css/app.css`, `print.css` | Workspace, documents and printing |
| `web/static/vendor/tabler` | Tabler CSS and icons with their licenses |

## Conventions

- Values reach templates escaped. JavaScript inserts only markup that the server rendered or that passed through `esc`.
- The content security policy allows no inline scripts and no other hosts.
- The server calculates every amount. The editor posts its form to `/{kind}/live` and shows the answer.
- Buttons that change data belong to the shared `actions` form. `data-confirm` adds a dialog.
- An address field with `data-country` switches between the US state list and free text.
- A form that fails validation is shown again with the entered values and a message at each field.

The line item editor, search and dialogs need JavaScript. A notice appears without it.

## Checks in the browser

Use the demo workspace at widths of 1440 and 390 pixels, in the light and dark theme:

1. Lists: search, filter, sort, page, and scroll narrow tables sideways.
2. Editor: choose a client and a product; add, copy, move and remove lines; change taxes and terms.
3. Preview every template on A4 and US Letter, download the PDF and print.
4. Setup, settings, backup and restore.
5. Use the keyboard for the sidebar, menus, search and dialogs.
6. Check that the console shows no errors and the network panel no other hosts.
