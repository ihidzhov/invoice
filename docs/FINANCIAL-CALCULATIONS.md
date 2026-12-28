# Financial calculations

## Numbers

Quantities, prices, percentages and shipping are decimals with up to six decimal places, stored as integers multiplied by 1,000,000. Amounts are integers in the smallest unit of the currency, such as cents. Japanese yen has no smaller unit. Floating-point numbers are never used for money.

Rounding is to the nearest unit, with halves away from zero: 0.825 becomes 0.83.

## Order

For every line:

1. **Gross** = quantity × unit price, rounded
2. **Discount** = a percentage of gross, rounded, or a fixed amount that cannot exceed gross
3. **Tax** on gross less discount, rounded
4. **Line total**

Then the lines are added, followed by shipping and its tax. Because each line is rounded first, the printed lines always add up to the printed total. A calculation that rounds tax once per document can differ by a few cents.

With **exclusive** tax, tax is added to the price. With **inclusive** tax, prices already contain tax, and it is extracted: 120.00 with 20% contains 20.00.

### Example

| Line | Calculation | Tax 8.25% | Total |
| --- | --- | --- | --- |
| Consulting | 2 × 100.00 = 200.00 | 16.50 | 216.50 |
| Travel, non-taxable | 1 × 50.00 = 50.00 | | 50.00 |
| Shipping | 10.00 | 0.83 | 10.83 |
| **Total** | 260.00 | **17.33** | **277.33** |

## Taxes

- Rates have a name and a percentage that you enter. FastInvoice has no predefined rates and no lookup by state or ZIP Code.
- Each line has one tax or is non-taxable. Enter combined state, county and city rates as one rate.
- Shipping is non-taxable or uses one of your rates. The default is in **Settings → Taxes**.
- A **tax-exempt transaction** has no tax on any line or on shipping. Clients can be exempt by default, and their certificate number is printed.
- Documents show one row for every combination of name and rate.
- A rate of 0% is printed in the line but adds no summary row.

FastInvoice does not decide what is taxable. You are responsible for the tax requirements that apply to your business.

## Balance and status

Balance = total − payments − issued credit notes. Reversed payments do not count. A payment cannot exceed the balance, and credit notes together cannot exceed the invoice total.

A credit note uses the currency, tax mode and exemption of its invoice.

| Status | Condition |
| --- | --- |
| Paid | The balance is zero |
| Overdue | The due date is before today |
| Partially paid | Some payment was received |
| Sent, Issued | Otherwise |

The first matching row applies. Today is the date in the business timezone.

## Numbers of documents

A draft has no number. The number is assigned in the same transaction that issues the document, so failed attempts leave no gap. Voided documents keep their number, and it is never used again. If you change the next number to one that exists, FastInvoice continues with the next free one.

## Reports

Every report covers one currency. Amounts in different currencies are never added.

- **Sales, clients, products and taxes** use issued invoices less issued credit notes, by issue date. Drafts and voided invoices are excluded. The tax report therefore shows invoiced tax, not collected tax.
- **Payments, revenue and net cash** use the payment date.
- **Expenses** use the expense date.
