# Contributing to FastInvoice

Try the report or proposal in a [demo workspace](docs/INSTALLATION.md#start-with-sample-records) first. Use fictional records in issues, screenshots, and tests. For a vulnerability, follow the private reporting instructions in [SECURITY.md](SECURITY.md).

## Start with the problem

- For a bug, describe what you did, what you expected, and what happened. Include the FastInvoice version, operating system, and browser if relevant.
- For a feature, describe the invoicing task you want to complete and how you handle it today. Open an issue before a substantial change so the scope can be discussed.

FastInvoice focuses on invoicing for a single local workspace. Accounting ledgers, payroll, tax filing, automatic tax rates, payment processing, telemetry, and features that depend on a cloud service are outside the current scope.

## Make a focused change

Follow the [development guide](docs/DEVELOPMENT.md) to build, test, and launch the app.

- Keep business rules in `internal/core`, exact money arithmetic in `internal/money`, and permission checks on service methods.
- Add a new migration when the schema changes. Preserve historical snapshots and amounts on issued documents.
- Use HTML forms, vanilla JavaScript, and vendored Tabler styles. Keep the frontend buildless and offline-capable.
- Explain new dependencies. Update relevant documentation and cover defects or changed business rules with a focused test.
- For UI changes, show the result and note the viewport and theme you checked.

Before opening a pull request, run:

```sh
gofmt -l cmd internal web
go vet ./...
go test -race ./...
```

Use focused commits with descriptive messages such as `fix: reject overpayment`. Keep databases, backups, logs with secrets, and real customer records out of Git.
