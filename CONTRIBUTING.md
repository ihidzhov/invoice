# Contributing

Open an issue before a large change, so that we can agree on the scope. The [development guide](docs/DEVELOPMENT.md) explains how to run and test the program.

## Scope

FastInvoice is a small local invoicing application. These are out of scope: accounting ledgers, payroll, tax filing, automatic tax rates, payment processing, telemetry, and features that need a cloud service.

## Changes

- Keep business rules in `internal/core` and calculations in `internal/money`.
- Use exact integers for money, never floating point.
- Add a new migration instead of changing an old one.
- Use plain HTML forms, vanilla JavaScript and the vendored Tabler styles. Do not add a frontend build step or load files from other hosts.
- Add a dependency only when it clearly saves work, and explain why.
- Add a test for every fixed defect and every business rule.
- Update the documentation with the behavior.

## Before you submit

Run `gofmt -l cmd internal web`, `go vet ./...` and `go test -race ./...`. Use short commit messages such as `fix: reject overpayment`.

Never commit databases, backups, credentials or real customer data.
