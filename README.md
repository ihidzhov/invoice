# FastInvoice

FastInvoice is a local-first invoicing application for independent professionals and small businesses. This repository contains the Phase 1 Local Mode frontend preview.

## Run locally

From the repository root, run:

```sh
python3 -m http.server 8000 --bind 127.0.0.1 --directory web
```

Open [http://127.0.0.1:8000](http://127.0.0.1:8000) in a recent browser. The preview loads fictional records by default. Choose **Set up business** on the dashboard or open [First-run setup](http://127.0.0.1:8000/setup.html) to enter your details and optionally start with an empty workspace.

Everything needed to run the interface is served locally, including the official Tabler CSS and icons. Changes, preferences and recent backup snapshots are stored in browser local storage. Export a JSON copy through **Backup & restore** to keep a portable copy. Changing hostname, port or browser profile opens a separate workspace. Use **Print / Save PDF** in a document preview to create a PDF through the browser.

## Frontend integration

- [Frontend architecture and verification](docs/FRONTEND.md)
- [Pages and route mapping](docs/ROUTES.md)
- [Data models and calculation rules](docs/DATA-MODELS.md)
- [Go backend handoff](docs/BACKEND-HANDOFF.md)
- [Phase 1 checklist](docs/CHECKLIST.md)

The preview simulates MCP connection states and saves a preference for automatic backups. A running MCP endpoint, scheduled backup jobs, production storage and server-side validation are Phase 2 work. Vendor assets and their upstream licenses are in [web/static/vendor/tabler](web/static/vendor/tabler).
