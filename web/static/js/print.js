import { calculate, clientName, major, paid, credited, templates } from './domain.js';
import { date, esc, money } from './ui.js';

const formatted = (amount, currency) => esc(money(major(amount, currency), currency));
export function summaryRows(db, doc, type, totals = calculate(doc)) {
  const rows = [
    ['Subtotal', totals.subtotal],
    ...(totals.discount ? [['Discounts', -totals.discount]] : []),
    ...Object.entries(totals.taxes).map(([rate, amount]) => ['Tax ' + rate + '%' + (doc.taxMode === 'inclusive' ? ' included' : ''), amount]),
    ...(totals.shipping ? [['Shipping', totals.shipping]] : []),
    ['Total', totals.total, 'sum-total']
  ];
  if (type === 'invoices') {
    const received = paid(db, doc), adjusted = credited(db, doc);
    rows.push(['Amount paid', received]);
    if (adjusted) rows.push(['Credits applied', adjusted]);
    if (doc.state !== 'void') rows.push(['Balance due', Math.max(0, totals.total - received - adjusted), 'sum-balance']);
  }
  return rows;
}
export function summaryMarkup(db, doc, type, totals) {
  return `<dl class="document-summary">${summaryRows(db, doc, type, totals).map(([label, amount, css]) =>
    `<div class="${css || ''}"><dt>${esc(label)}</dt><dd>${formatted(amount, doc.currency)}</dd></div>`).join('')}</dl>`;
}
export const safeLogo = value => /^data:image\/(png|jpeg|webp);base64,[A-Za-z0-9+/=]+$/.test(value || '') ? value : '';
const party = (name, values) => `<b>${esc(name)}</b>${values.filter(Boolean).map(value => '<span>' + esc(value) + '</span>').join('')}`;
function splitDescription(value) {
  const chunks = [];
  let remaining = value;
  let limit = 430;
  while (remaining.length > limit) {
    const whitespace = remaining.slice(0, limit + 1).search(/\s+\S*$/);
    const boundary = whitespace > limit * .6 ? whitespace : limit;
    chunks.push(remaining.slice(0, boundary));
    remaining = remaining.slice(boundary).trimStart();
    limit = 560;
  }
  chunks.push(remaining);
  return chunks;
}
const note = (label, value) => value ? `<div class="paper-note"><h3>${esc(label)}</h3><div>${esc(value)}</div></div>` : '';
export function paper(db, doc, type) {
  const headings = { invoices: 'Invoice', quotes: 'Quote', receipts: 'Receipt', credits: 'Credit note' };
  const business = doc.business || db.settings.business;
  const client = doc.client || db.clients.find(row => row.id === doc.clientId);
  const payment = type === 'receipts' ? db.payments.find(row => row.id === doc.paymentId) : null;
  const total = calculate(doc);
  const currency = doc.currency;
  const invoice = db.invoices.find(row => row.id === doc.invoiceId);
  const theme = templates.find(value => value === doc.template)?.toLowerCase() || 'modern';
  const logo = safeLogo(business.logo);
  const accent = /^#[0-9a-f]{6}$/i.test(doc.documentAccent) ? doc.documentAccent : '#174d9b';
  return `<article class="paper template-${theme} ${doc.paper === 'Letter' ? 'paper-letter' : ''}" style="--document-accent:${accent}">
    <header class="paper-header"><div class="paper-brand">${logo ? '<img src="' + esc(logo) + '" alt="Company logo">' : ''}<span>${esc(business.name || 'My business')}</span></div>
      <div class="paper-title"><div class="paper-heading">${headings[type]}</div><div>${esc(doc.number || 'Draft')}${doc.number && doc.state === 'draft' ? ' · Draft' : ''}${doc.state === 'void' ? ' · Void' : ''}</div></div></header>
    <div class="paper-parties">
      <section><h3>From</h3>${party(business.name, [business.address, business.email, business.phone, business.website, business.taxId ? 'Tax ID: ' + business.taxId : ''])}</section>
      <section><h3>${type === 'receipts' ? 'Received from' : 'Bill to'}</h3>${party(clientName(client), [client?.billingAddress, client?.country, client?.email,
        client?.taxId ? 'Tax ID: ' + client.taxId : '', client?.vat ? 'VAT: ' + client.vat : ''])}</section>
      <dl class="paper-meta"><div><dt>${type === 'receipts' ? 'Received' : 'Date'}</dt><dd>${esc(date(doc.date))}</dd></div>
        ${['invoices', 'quotes'].includes(type) ? '<div><dt>' + (type === 'quotes' ? 'Valid until' : 'Due date') + '</dt><dd>' + esc(date(doc.due)) + '</dd></div>' : ''}
        ${invoice ? '<div><dt>Invoice</dt><dd>' + esc(invoice.number) + '</dd></div>' : ''}
        ${doc.po ? '<div><dt>PO number</dt><dd>' + esc(doc.po) + '</dd></div>' : ''}
        <div><dt>Currency</dt><dd>${esc(currency)}</dd></div></dl>
    </div>
    ${type === 'receipts' ? '' : `<table class="paper-items"><thead><tr><th scope="col">Description</th><th scope="col">Qty</th><th scope="col">Price</th><th scope="col">Disc.</th><th scope="col">Tax</th><th scope="col">Amount</th></tr></thead><tbody>
      ${doc.items.map((item, index) => {
        const description = String(item.description || '').replace(/\r/g, '').split('\n');
        const product = item.productName || '';
        const chunks = description.flatMap(splitDescription);
        return `<tr><td>${product && product !== description[0] ? '<b>' + esc(product) + '</b><br>' : ''}${esc(chunks[0])}</td><td>${esc(item.quantity)} ${esc(item.unit)}</td>
          <td>${esc(money(Number(item.price), currency))}</td><td>${item.discount ? esc(item.discount) + '%' : '—'}</td>
          <td>${esc(item.tax || 0)}%</td><td>${formatted(total.lines[index].total, currency)}</td></tr>` +
          chunks.slice(1).map(text => `<tr class="paper-continuation"><td colspan="6">${esc(text)}</td></tr>`).join('');
      }).join('')}</tbody></table>`}
    <footer class="paper-closing">
      ${type === 'receipts' ? `<dl class="document-summary receipt-summary"><div><dt>Payment method</dt><dd>${esc(doc.method || payment?.method || '')}</dd></div>
        ${payment?.reference ? '<div><dt>Reference</dt><dd>' + esc(payment.reference) + '</dd></div>' : ''}
        <div class="sum-balance"><dt>Amount received</dt><dd>${formatted(doc.amount, currency)}</dd></div></dl>` :
        summaryMarkup(db, doc, type, total)}
      <div class="paper-notes">${note('Notes', doc.notes)}${note('Terms and conditions', doc.conditions)}
        ${type !== 'receipts' && type !== 'credits' ? note('Payment instructions', doc.instructions) + note('Bank details', doc.bank) : ''}</div>
    </footer>
  </article>`;
}
export function setPrintSize(size) {
  let style = document.getElementById('print-size');
  if (!style) { style = document.createElement('style'); style.id = 'print-size'; document.head.append(style); }
  style.textContent = '@page { size: ' + (size === 'Letter' ? 'letter' : 'A4') + '; }';
}
