# Development

You need Go 1.27 or newer. Node.js, npm, a C compiler and a separate database are not needed.

```sh
go run ./cmd/fastinvoice serve --demo --data-dir /tmp/fastinvoice-dev
```

Use a separate data folder for development, so that you do not work in your real workspace. Templates and static files are embedded, so restart after changing them.

## Checks

```sh
gofmt -l cmd internal web
go vet ./...
go test ./...
go test -race ./...
```

Tests use temporary folders and free ports. They cover calculations, numbering under concurrent use, payments, credit notes, immutability, migrations, backups and damaged files, permissions, all pages, CSRF and host checks, PDF output, MCP tools and a real MCP process.

There is no automated browser test in the repository. After changing templates or scripts, follow the list in the [frontend guide](FRONTEND.md#checks-in-the-browser).

## Build

```sh
go build -o fastinvoice ./cmd/fastinvoice
scripts/release.sh 0.2.0
```

`scripts/release.sh` builds the downloads and `SHA256SUMS` in `dist/`. It needs a Mac. Mac users get `FastInvoice.app` for both processors, Windows users one program without a console window, and Linux users an archive for AMD64 or ARM64. The Mac app starts the server as a separate process, so that every click opens the browser. Start errors appear in a dialog. The Mac app has only an ad-hoc signature.

The GitHub workflows run the checks on Linux, macOS and Windows and compile all five targets.

To publish a version, update the first section of `CHANGELOG.md`, which becomes the release notes, and push a tag such as `v0.2.0`. The release workflow tests, builds and publishes the archives as a GitHub release. A tag with a hyphen, such as `v0.2.0-beta.1`, becomes a pre-release. Then update the downloads on the website.

## Dependencies

| Module | Purpose |
| --- | --- |
| `modernc.org/sqlite` | SQLite without CGO |
| `github.com/modelcontextprotocol/go-sdk` | Official MCP SDK |
| `github.com/signintech/gopdf` | PDF |
| `github.com/go-fonts/dejavu` | Fonts in PDF files |
| `golang.org/x/image` | WebP logos |

After changing dependencies, run `go mod tidy` and `scripts/licenses.sh`.
