# Data models

Identifiers are opaque strings. Calendar dates use `YYYY-MM-DD`. Browser demo timestamps use ISO 8601. Monetary records carry their currency code.

| Model | Main fields |
| --- | --- |
| Business profile | `name`, `email`, `phone`, `website`, `address`, `returnAddress`, `taxId`, `logo` |
| Client | `id`, `type`, `name`, `company`, `email`, `phone`, `website`, `billingAddress`, `shippingAddress`, `country`, `taxId`, `vat`, `currency`, `terms`, `notes`, `archived` |
| Catalog item | `id`, `name`, `sku`, `description`, `type`, `unit`, `price`, `currency`, `tax`, `archived` |
| Sales document | `id`, `number`, `state`, `clientId`, `client`, `business`, `date`, `due`, `terms`, `po`, `currency`, `template`, `paper`, `documentAccent`, `taxMode`, `shipping`, `notes`, `conditions`, `instructions`, `bank`, `items` |
| Line item | `productId`, `productName`, `description`, `quantity`, `unit`, `price`, `discount`, `tax` |
| Payment | `id`, `invoiceId`, `clientId`, `amount`, `currency`, `date`, `method`, `reference`, `notes` |
| Receipt | Sales document fields plus `paymentId`, `invoiceId`, `amount` and `method`. The linked payment determines currency, amount and date. |
| Credit note | Sales document fields plus `invoiceId`. Quantities, prices, shipping and rates describe the amount of the adjustment. |
| Expense | `id`, `category`, `vendor`, `date`, `amount`, `tax`, `currency`, `notes` |
| Settings | Business profile, locale and formatting preferences, document and tax defaults, `sequences`, payment methods, backup preference, and MCP permission preferences. |

The browser form uses `item_{index}_{field}` for repeating line inputs, with zero-based indexes. The association to a client is held in `clientId`. `clientSearch` is the autocomplete display field. `intent` is `draft` or `issue`. Document prefix and next number fields use `prefix_{type}` and `next_{type}`, where the type is a collection key. File inputs are `logo` and `workspace`.

## Money

Form prices and shipping are major units. The calculator rounds each quantity × unit price to currency minor units, rounds the percentage discount, then rounds tax on the discounted line. Exclusive tax adds to the line total. Inclusive tax is extracted at rate ÷ (100 + rate). Shipping is untaxed in the preview. Posted expenses, receipts and payments store minor units. Expense tax is included in the stated amount. Tax reports cover sales tax from issued sales documents and credit notes.

Balance is the issued invoice total less recorded payments and issued credits, floored at zero. Credits can be issued against paid invoices, but the preview does not record bank refunds. Credit amounts cannot exceed the remaining invoice amount available to credit. Payments cannot exceed the open balance. Status is derived in this order for issued or sent invoices: paid when settled, overdue when a balance remains after the due date, partially paid, then issued or sent. Draft and void are document states.

Sales reports use issue dates and subtract issued credits. Cash activity uses payment and expense dates. Outstanding and overdue reports select by invoice issue date and show current balances. Aggregations, including CSV exports and client outstanding balances, retain a currency per amount. Currency conversion is outside the preview.

## Workspace snapshots

The mock envelope is `version: 1` with `settings` and arrays for clients, products, invoices, quotes, receipts, credits, payments, expenses and backups. Seed counts are 25 clients, 50 invoices, 20 products and services, 15 quotes, 30 payments and 20 expenses, plus linked receipts and credit notes. Exported snapshots omit backup history. Restore replaces the browser workspace after validation and confirmation.
