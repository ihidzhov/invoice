# Installation

FastInvoice is a single program. There is nothing else to install and no administrator rights are needed.

## Get the program

There is no published release yet. Until then, build it with [Go](https://go.dev/dl/) 1.27 or newer as described in the [README](../README.md), or ask someone to build the release archives with `scripts/release.sh`. Each archive contains the program and this guide:

| Computer | Archive ends with |
| --- | --- |
| Windows, 64-bit Intel or AMD | `windows-amd64.zip` |
| Mac with Apple silicon | `darwin-arm64.tar.gz` |
| Mac with an Intel processor | `darwin-amd64.tar.gz` |
| Linux, 64-bit Intel or AMD | `linux-amd64.tar.gz` |
| Linux, 64-bit ARM | `linux-arm64.tar.gz` |

`SHA256SUMS` lists the checksum of every archive, so you can check that a download is complete.

## Start it

1. Unpack the archive.
2. Move the program to a folder where it can stay, such as Documents or Applications.
3. Start it:
   - **Windows:** double-click `fastinvoice.exe`. A console window opens and stays open while FastInvoice runs.
   - **macOS:** double-click `fastinvoice`. Terminal opens and stays open while FastInvoice runs.
   - **Linux:** open a terminal in the folder and run `./fastinvoice`.
4. Your browser opens the setup. Enter your business details and choose **Open workspace**.

The programs are not signed by a registered publisher, so the system may warn you the first time. Continue only if you trust where the file came from.

- **Windows:** choose **More info**, then **Run anyway**.
- **macOS:** close the warning, open **System Settings → Privacy & Security**, and choose **Open Anyway**.

## Stop it

Choose **Quit FastInvoice** in the menu with your business name. You can also press Ctrl+C in its window or run `fastinvoice stop`. Closing the browser tab does not stop it.

Starting FastInvoice while it is already running opens the running one again.

## Update

1. Create a backup in **Backup & restore** and download it.
2. Quit FastInvoice.
3. Replace the program file with the new one and start it.

Your data is separate from the program. If a new version needs to change the database, it first saves a copy named `before-upgrade-…` in the `backups` folder. An older version cannot open data from a newer one.

## Remove

Delete the program. Your records stay in the data folder until you delete that folder too.

## Commands

| Command | Result |
| --- | --- |
| `fastinvoice` or `fastinvoice serve` | Start and open the browser |
| `fastinvoice serve --no-browser` | Start and print the link |
| `fastinvoice serve --port 9000` | Use exactly this port |
| `fastinvoice serve --demo` | Use a separate workspace with sample records |
| `fastinvoice stop` | Stop the running program |
| `fastinvoice backup [file.zip]` | Write a backup, to the backup folder if you give no file name |
| `fastinvoice mcp` | Serve an AI client; see [MCP](MCP.md) |
| `fastinvoice version`, `fastinvoice help` | Show the version or the help |

Every command accepts `--data-dir path`. The environment variable `FASTINVOICE_DATA_DIR` does the same.

## Common problems

**The browser did not open.** Run `fastinvoice serve --no-browser` and open the printed link. A link works once, within 15 minutes.

**The page says the workspace is locked.** This browser is not connected yet. Start FastInvoice again; it opens a link that connects the browser.

**The address is not 8740.** Another program uses that port, so FastInvoice took the next free one, up to 8749. With `--port` it reports the conflict instead.

**The data folder is not writable.** Check the permissions of the folder, or choose another one with `--data-dir`.

**The data folder is on a network drive or in a synchronized folder.** Move it to a local disk. SQLite cannot protect a database there, and it may be damaged. Copy backups to such places instead.
