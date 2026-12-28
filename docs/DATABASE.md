# Database

The workspace is one SQLite file, `fastinvoice.db`, in WAL mode with full synchronization, foreign keys and strict tables. While FastInvoice runs, recent changes may be in the `-wal` file, so do not copy the database by hand. Use a [backup](BACKUP.md).

## Conventions

- Columns that end in `_micro` hold decimals multiplied by 1,000,000.
- Amounts are integers in the smallest unit of the currency.
- Dates are `YYYY-MM-DD` text; timestamps are RFC 3339 in UTC.
- IDs are random text.
- Business tables have an `owner_id`. Local Mode has exactly one owner.

## Tables

| Tables | Content |
| --- | --- |
| `owners`, `business_profiles`, `settings`, `assets` | Business, preferences, logos |
| `tax_rates`, `payment_methods`, `document_sequences` | Lists and numbering |
| `clients`, `client_addresses`, `catalog_items` | Clients, products and services |
| `quotes`, `invoices`, `credit_notes` and their `_items` | Documents |
| `payments`, `receipts` | Received money |
| `expenses`, `expense_categories` | Costs |
| `activity` | History of changes |
| `mcp_permissions`, `mcp_requests` | AI access and pending changes |
| `backups`, `schema_migrations` | Backup history, schema version |

`business_json` and `client_json` hold the details that were printed on an issued document. Paid, overdue and other derived states are calculated, not stored.

## Protection

Triggers refuse changes to issued documents and their lines, and changes to payment amounts. Constraints check states, amounts and references. `core.Verify` recalculates every document and runs before each restore.

## Migrations

Files in `internal/database/migrations` are named `0003_short_name.sql` and applied in order. All pending migrations run in one transaction, so a failure leaves the old schema. An existing database is first copied to `backups/before-upgrade-…`.

- Never change a migration that has been released. Add a new one.
- Existing documents must keep their amounts and appearance. Triggers block updates of issued rows, so new columns need a suitable default.
- Test the upgrade from the previous version with data. `TestUpgradeFromVersion1` is an example.

| Version | Change |
| --- | --- |
| 1 | Initial schema |
| 2 | Structured addresses, DBA and business identifiers, named taxes, taxable shipping, tax exemption |

Upgrading from version 1 puts the old free-text address into address line 1 and keeps the former defaults A4, date style and the label Tax.
