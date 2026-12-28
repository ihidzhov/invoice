# Installation

## Windows

1. [Download FastInvoice for Windows](https://fastinvoicepdf.com/software/#download).
2. Open the downloaded file. FastInvoice opens in your browser.

## Mac

1. [Download FastInvoice for Mac](https://fastinvoicepdf.com/software/#download). The same download works on Apple silicon and Intel, with macOS 13 or newer.
2. Open the ZIP file if your browser has not already done so, and move **FastInvoice** to **Applications**.
3. Open **FastInvoice**. It opens in your browser.

## Linux

1. [Download FastInvoice for Linux](https://fastinvoicepdf.com/software/#download) and extract the archive.
2. Run `fastinvoice` from the extracted folder in a terminal. It opens in your browser.

## The first time

The programs are not signed yet, so Windows or macOS shows a warning when you open a downloaded copy for the first time. If you downloaded it from the website above:

- **Windows:** choose **More info**, then **Run anyway**.
- **Mac:** close the message, open **System Settings → Privacy & Security**, scroll down and choose **Open Anyway** next to FastInvoice.

To open FastInvoice again later, open the same file or app. To close it, open the menu with your business name and choose **Quit FastInvoice**. Closing the browser tab leaves it running.

---

The rest of this page is for advanced use.

## Build from source

Build it from the repository root with [Go 1.27 or newer](https://go.dev/dl/).

```sh
go build -o fastinvoice ./cmd/fastinvoice
./fastinvoice
```

On Windows (PowerShell):

```powershell
go build -o fastinvoice.exe ./cmd/fastinvoice
.\fastinvoice.exe
```

FastInvoice opens a one-time connection link in your browser. On the first run, enter your business details and choose **Open workspace**. The first-run defaults are USD, US Letter, U.S. date formatting, the label Sales Tax, and Net 30. You can change them in **Settings**.

## Start with sample records

```sh
./fastinvoice serve --demo
```

On Windows, run `.\fastinvoice.exe serve --demo`. FastInvoice creates the sample data in a `demo` subdirectory of the selected data folder. The same demo workspace is reused at its next start. To try the app without an automatic browser launch, use `./fastinvoice serve --demo --no-browser` and open the printed link. [Screenshot gallery](SCREENSHOTS.md)

## Release files

Each [GitHub release](https://github.com/ihidzhov/invoice/releases) has `SHA256SUMS` with the checksum of every file. The program inside the Mac app is `FastInvoice.app/Contents/MacOS/fastinvoice`; use this path for the commands below. The Windows program has no console window, so it does not print text in PowerShell.

## Where your data lives

FastInvoice keeps the SQLite database `fastinvoice.db` and a `backups` folder under the selected data directory.

| System | Default data directory |
| --- | --- |
| Windows | `%LOCALAPPDATA%\FastInvoice`. If that variable is unset, FastInvoice uses `AppData\Local\FastInvoice` under your home folder. |
| macOS | `~/Library/Application Support/FastInvoice` |
| Linux | `$XDG_DATA_HOME/fastinvoice` if `XDG_DATA_HOME` is an absolute path, otherwise `~/.local/share/fastinvoice` |

All commands accept `--data-dir PATH`. You can also set `FASTINVOICE_DATA_DIR`. The command-line flag takes precedence. The terminal prints the data directory when the server starts. Closing the browser tab leaves the application and any scheduled backups running.

## Commands

Examples below use `fastinvoice` as the executable name. Use `./fastinvoice` on macOS and Linux or `.\fastinvoice.exe` in PowerShell if it is in your current folder.

| Command | Result |
| --- | --- |
| `fastinvoice` or `fastinvoice serve` | Start and open the browser. Starting again connects to the running instance for that data directory. |
| `fastinvoice serve --no-browser` | Start and print the connection link. |
| `fastinvoice serve --port 9000` | Listen on exactly that port, on `127.0.0.1`. |
| `fastinvoice serve --demo` | Start a separate workspace with sample records. |
| `fastinvoice stop` | Stop the running application for the selected data directory. |
| `fastinvoice backup [file.zip]` | Create a backup. With no file name, the backup goes to the workspace’s backup folder. |
| `fastinvoice mcp` | Serve a local AI client over standard input and output. See [MCP](MCP.md). |
| `fastinvoice version` or `fastinvoice help` | Display build information or command help. |

To quit from the application, open the business menu and choose **Quit FastInvoice**. Ctrl+C in the terminal that started it also stops it.

## Update or remove

Before updating, create and download a [backup](BACKUP.md). Quit FastInvoice, replace the executable, and start it again. If a database migration is needed, FastInvoice first saves a copy named `before-upgrade-…` in the backup directory. An older build cannot open a newer database schema.

Removing the executable leaves your records in the data directory. Keep a backup before deleting that directory.

## Troubleshooting

| What you see | What to do |
| --- | --- |
| The browser did not open | Run `fastinvoice serve --no-browser` and open the printed link within 15 minutes. |
| The workspace says it is locked | Start FastInvoice again to get a new connection link. Links can be used once. |
| The address uses a port other than 8740 | FastInvoice tries ports 8740 through 8749. An explicit `--port` reports a conflict instead of choosing another port. |
| The data folder is not writable | Check folder permissions or choose a writable local folder with `--data-dir`. |
| The database is on a network drive or in a folder synchronized across devices | Use a local disk for the active database. Copy backup files to the shared location instead. [SQLite write-ahead logging](https://sqlite.org/wal.html) |
