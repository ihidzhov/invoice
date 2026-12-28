# Future Server Mode

FastInvoice has Local Mode only. Server Mode, with accounts and access over a network, is **not implemented**. This page records what a future version can build on and what is missing.

## What exists

- Services receive an actor through the context and check a permission for every operation.
- Business tables have an `owner_id`, and queries filter by it.
- HTTP, MCP and the command line are separate from the business rules.
- Records have versions that detect conflicting edits.

## What is missing

- User accounts, sign-in, password recovery and roles
- TLS, sessions per user, rate limits and an audit of access
- Tests that prove the separation between owners
- Remote MCP with OAuth
- Backups and restore per owner; today a restore replaces the whole database
- A decision on whether SQLite suits the expected load

## Do not expose Local Mode

The program listens only on this computer and trusts its single user. Do not publish it through a reverse proxy, a tunnel or port forwarding. It rejects unknown host names, but that is no replacement for the missing parts above.
