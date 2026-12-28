import { addDays, balance, calculate, clientName, major, paid, posted, status, today } from './domain.js';
import { $, action, badge, csv, currencyOptions, date, empty, esc, heading, icon, link, money, option, panel, url } from './ui.js';

const invoiceLink = doc => `<a class="record-link" href="${url('invoices', { id: doc.id })}">${esc(doc.number)}</a>`;
const nameFor = (db, id) => clientName(db.clients.find(client => client.id === id));
const sum = (rows, get = row => row.amount) => rows.reduce((total, row) => total + get(row), 0);
const format = (amount, currency) => money(major(amount, currency), currency);
const invoiceValue = doc => calculate(doc).total;
const currencyField = current => `<select class="form-select currency-select" name="currency" aria-label="Currency">${currencyOptions(current)}</select>`;
function table(headers, rows, label) {
  return rows.length ? `<div class="table-responsive" tabindex="0" role="region" aria-label="${esc(label)}"><table class="table table-vcenter"><thead><tr>
    ${headers.map((header, index) => `<th scope="col" ${index === headers.length - 1 ? 'class="text-end"' : ''}>${esc(header)}</th>`).join('')}</tr></thead>
    <tbody>${rows.map(row => '<tr>' + row.map((cell, index) => `<td ${index === row.length - 1 ? 'class="text-end numeric"' : ''}>${cell}</td>`).join('') + '</tr>').join('')}</tbody></table></div>` :
    empty('No activity in this period', 'Choose another period or currency.');
}
const inRange = (row, from, to) => (!from || row.date >= from) && (!to || row.date <= to);
function aggregate(rows, label, amount) {
  const values = new Map();
  rows.forEach(row => {
    const key = label(row);
    values.set(key, (values.get(key) || 0) + amount(row));
  });
  return [...values].sort((a, b) => b[1] - a[1]);
}
const dateRange = (from, to) => `<label class="date-filter"><span>From</span><input class="form-control" type="date" name="from" value="${from}"></label>
  <label class="date-filter"><span>To</span><input class="form-control" type="date" name="to" value="${to}"></label>`;
function months(to, count) {
  const date = new Date(to + 'T12:00:00Z');
  return Array.from({ length: count }, (_, index) => new Date(Date.UTC(date.getUTCFullYear(), date.getUTCMonth() - count + index + 1, 1)));
}
function trend(months, first, second, currency) {
  const peak = Math.max(100, ...first, ...second);
  const magnitude = 10 ** Math.floor(Math.log10(peak));
  const top = Math.ceil(peak / magnitude) * magnitude;
  const compact = matchMedia('(max-width: 520px)').matches;
  const w = compact ? 410 : 684, h = compact ? 188 : 228;
  const left = compact ? 48 : 64, right = 18, floor = h - 33, ceil = 16;
  const labels = months.map(month => month.toLocaleDateString('en', { month: 'short', timeZone: 'UTC' }));
  const x = index => left + (w - left - right) * (index + .5) / labels.length;
  const y = value => floor - (floor - ceil) * value / top;
  const coordinates = values => values.map((value, index) => x(index) + ',' + y(value)).join(' ');
  const path = values => 'M' + coordinates(values).replaceAll(' ', ' L');
  const short = new Intl.NumberFormat('en', { notation: 'compact', maximumFractionDigits: 1 });
  return `<figure class="trend mb-0"><svg viewBox="0 0 ${w} ${h}" role="img" aria-labelledby="trend-title trend-desc">
    <title id="trend-title">Monthly payments and expenses</title><desc id="trend-desc">${labels.map((label, index) =>
      esc(label + ': ' + format(first[index], currency) + ' payments and ' + format(second[index], currency) + ' expenses.')).join(' ')}</desc>
    ${Array.from({ length: 5 }, (_, i) => { const value = top * i / 4; return `<line x1="${left}" y1="${y(value)}" x2="${w - right}" y2="${y(value)}" class="chart-grid"/><text x="${left - 10}" y="${y(value) + 4}" text-anchor="end">${short.format(major(value, currency))}</text>`; }).join('')}
    <path d="${path(first)} L${x(labels.length - 1)},${floor} L${x(0)},${floor} Z" class="chart-area"/>
    <path d="${path(first)}" class="chart-line"/><path d="${path(second)}" class="chart-line chart-expense"/>
    ${labels.length === 1 ? `<rect x="${x(0) - 24}" y="${y(first[0])}" width="20" height="${floor - y(first[0])}" rx="2" fill="var(--fi-primary)"/>
      <rect x="${x(0) + 4}" y="${y(second[0])}" width="20" height="${floor - y(second[0])}" rx="2" fill="#8c75cc"/>` : ''}
    ${first.map((value, i) => labels.length === 1 ? '' : `<circle cx="${x(i)}" cy="${y(value)}" r="3.6" class="chart-point"><title>${labels[i]} · ${esc(format(value, currency))}</title></circle>`).join('')}
    ${labels.map((label, index) => `<text x="${x(index)}" y="${h - 10}" text-anchor="middle">${label}</text>`).join('')}</svg>
    <figcaption class="chart-legend"><span><i></i>Payments received</span><span><i></i>Expenses</span></figcaption></figure>`;
}
const metric = (label, amount, hint, glyph, theme) => `<section class="card metric"><div class="metric-heading"><h2>${esc(label)}</h2>
  <span class="metric-icon ${theme}">${icon(glyph)}</span></div><strong class="metric-value">${esc(amount)}</strong><small>${esc(hint)}</small></section>`;
function dueList(db, due, currency) {
  return due.length ? '<ul class="plain-list due-list">' + due.map(doc => {
    const remaining = Math.round((Date.parse(doc.due) - Date.parse(today())) / 86400000);
    return `<li><span class="due-icon">${icon('calendar')}</span><div>${invoiceLink(doc)}<small>${esc(nameFor(db, doc.clientId))}</small></div>
      <div class="text-end"><strong>${esc(format(balance(db, doc), currency))}</strong><small>${remaining === 0 ? 'Due today' : remaining === 1 ? 'Due tomorrow' : date(doc.due)}</small></div></li>`;
  }).join('') + '</ul>' : empty('No upcoming due dates', 'Open invoices due within 30 days appear here.');
}
export function dashboard(main, db) {
  const controls = `<div class="dashboard-controls"><label class="range-control">${icon('calendar')}<select class="form-select" name="range" aria-label="Date range">
    ${option([['6', 'Last 6 months'], ['3', 'Last 3 months'], ['1', 'This month'], ['custom', 'Custom range']], 6)}</select></label>
    ${currencyField(db.settings.currency)}${link('New invoice', url('invoices', { view: 'new' }), 'primary', 'plus')}</div>`;
  main.innerHTML = heading('Dashboard', 'Track invoices, payments and business cash flow.', controls) +
    `<div class="dashboard-custom card card-body mb-3" hidden>${dateRange(addDays(today(), -30), today())}</div><div id="dashboard-data" class="stack"></div>`;
  const header = $('.dashboard-controls', main);
  const custom = $('.dashboard-custom', main);
  const target = $('#dashboard-data');
  function render() {
    const range = $('[name=range]', header).value;
    const currency = $('[name=currency]', header).value;
    custom.hidden = range !== 'custom';
    const to = range === 'custom' ? $('[name=to]', custom).value || today() : today();
    const periods = months(to, range === 'custom' ? 6 : Math.max(Number(range), 1));
    const from = range === 'custom' ? $('[name=from]', custom).value : periods[0].toISOString().slice(0, 10);
    if (from && from > to) { target.innerHTML = '<div class="alert alert-warning">The start date must be on or before the end date.</div>'; return; }
    const activity = rows => rows.filter(row => row.currency === currency && inRange(row, from, to));
    const invoices = activity(db.invoices);
    const open = invoices.filter(doc => posted(doc) && balance(db, doc) > 0);
    const settled = invoices.filter(doc => status(db, doc) === 'paid' && paid(db, doc) > 0);
    const overdue = open.filter(doc => doc.due < today());
    const expenses = activity(db.expenses);
    const payments = activity(db.payments);
    const upcoming = open.filter(doc => doc.due >= today() && doc.due <= addDays(today(), 30)).sort((a, b) => a.due.localeCompare(b.due)).slice(0, 5);
    const groups = periods.map(month => month.toISOString().slice(0, 7));
    if (range === 'custom' && from) {
      const start = new Date(from + 'T12:00:00Z');
      const end = new Date(to + 'T12:00:00Z');
      const count = (end.getUTCFullYear() - start.getUTCFullYear()) * 12 + end.getUTCMonth() - start.getUTCMonth() + 1;
      periods.splice(0, periods.length, ...months(to, Math.min(12, count)));
      groups.splice(0, groups.length, ...periods.map(month => month.toISOString().slice(0, 7)));
    }
    const paymentsSeries = groups.map(month => sum(payments.filter(row => row.date.startsWith(month))));
    const expensesSeries = groups.map(month => sum(expenses.filter(row => row.date.startsWith(month))));
    const recent = invoices.slice().sort((a, b) => b.date.localeCompare(a.date)).slice(0, 7);
    const top = aggregate(payments, row => nameFor(db, row.clientId), row => row.amount).slice(0, 5);
    target.innerHTML = `<div class="metric-grid">
      ${metric('Paid invoices', format(sum(settled, doc => paid(db, doc)), currency), settled.length + ' fully settled with payments', 'circle-check', 'green')}
      ${metric('Outstanding', format(sum(open, doc => balance(db, doc)), currency), open.length + ' open invoices', 'clock', 'blue')}
      ${metric('Overdue', format(sum(overdue, doc => balance(db, doc)), currency), overdue.length + ' past their due date', 'file-invoice', 'red')}
      ${metric('Expenses', format(sum(expenses), currency), expenses.length + ' recorded expenses', 'wallet', 'amber')}
    </div><div class="dashboard-grid">
      ${panel('Revenue overview', trend(periods, paymentsSeries, expensesSeries, currency), link('View reports', 'reports.html'), 'Cash activity · ' + currency +
        (range === 'custom' && periods.length === 12 ? ' · Last 12 months of selection' : ''))}
      <div class="stack">${panel('Upcoming due dates', dueList(db, upcoming, currency), '', 'Open balances due in the next 30 days')}
      ${panel('Quick actions', '<div class="dashboard-shortcuts">' + link('Record payment', url('payments', { view: 'new' }), 'outline-secondary', 'credit-card') +
        link('Add client', url('clients', { view: 'new' }), 'outline-secondary', 'users') + '</div>')}</div>
    </div><div class="dashboard-grid">
      ${panel('Recent invoices', table(['Invoice', 'Client', 'Issued', 'Status', 'Total'], recent.map(doc =>
        [invoiceLink(doc), esc(nameFor(db, doc.clientId)), esc(date(doc.date)), badge(status(db, doc)), esc(format(invoiceValue(doc), currency))]), 'Recent invoices'),
        link('View invoices', 'invoices.html'))}
      <div class="stack">${panel('Recent payments', table(['Invoice', 'Date', 'Received'], payments.slice().sort((a, b) => b.date.localeCompare(a.date)).slice(0, 4)
        .map(row => [invoiceLink(db.invoices.find(doc => doc.id === row.invoiceId)), esc(date(row.date)), esc(format(row.amount, currency))]), 'Recent payments'))}
      ${panel('Top clients', table(['Client', 'Received'], top.map(([label, amount]) => [esc(label), esc(format(amount, currency))]), 'Top clients'))}</div>
    </div>${db.settings.setup ? '' : '<div class="workspace-note">' + icon('building') + ' <span>Using sample records. Set up your own business when you are ready.</span>' + link('Set up business', 'setup.html') + '</div>'}`;
  }
  header.onchange = custom.onchange = render;
  matchMedia('(max-width: 520px)').addEventListener('change', render);
  render();
}

const reportNames = {
  sales: 'Sales by period', clients: 'Sales by client', products: 'Sales by product', payments: 'Payments received',
  outstanding: 'Outstanding invoices', overdue: 'Overdue invoices', expenses: 'Expenses by category',
  tax: 'Tax summary', income: 'Income and expenses'
};
function reportData(db, type, currency, from, to) {
  const active = rows => rows.filter(row => row.currency === currency && inRange(row, from, to));
  const invoices = active(db.invoices).filter(posted);
  const credits = active(db.credits).filter(posted);
  const payments = active(db.payments);
  const expenses = active(db.expenses);
  const docs = [...invoices.map(doc => [doc, 1]), ...credits.map(doc => [doc, -1])];
  if (type === 'outstanding' || type === 'overdue') {
    const due = invoices.filter(doc => balance(db, doc) && (type !== 'overdue' || doc.due < today()));
    return { headers: ['Invoice', 'Client', 'Due date', 'Balance'], rows: due.map(doc => [doc.number, nameFor(db, doc.clientId), doc.due, balance(db, doc)]), total: sum(due, doc => balance(db, doc)) };
  }
  if (type === 'payments') return { headers: ['Reference', 'Client', 'Date', 'Received'], rows: payments.map(row =>
    [row.reference || row.id, nameFor(db, row.clientId), row.date, row.amount]), total: sum(payments) };
  if (type === 'expenses') return { headers: ['Category', 'Expenses'], rows: aggregate(expenses, row => row.category, row => row.amount), total: sum(expenses) };
  if (type === 'income') {
    const entries = [...payments.map(row => ({ ...row, income: row.amount, spent: 0 })), ...expenses.map(row => ({ ...row, income: 0, spent: row.amount }))];
    const groups = Object.groupBy(entries, row => row.date.slice(0, 7));
    return { headers: ['Month', 'Payments', 'Expenses', 'Net cash'], rows: Object.keys(groups).sort().map(key => {
      const income = sum(groups[key], row => row.income), spent = sum(groups[key], row => row.spent);
      return [key, income, spent, income - spent];
    }), amounts: [1, 2, 3], total: sum(payments) - sum(expenses) };
  }
  if (type === 'tax' || type === 'products') {
    const lines = docs.flatMap(([doc, sign]) => calculate(doc).lines.map((value, index) => ({
      ...value, sign, label: db.products.find(product => product.id === doc.items[index].productId)?.name || doc.items[index].description
    })));
    if (type === 'tax') {
      const rows = aggregate(lines, line => line.rate + '%', line => line.sign * line.tax);
      return { headers: ['Rate', 'Sales tax'], rows, total: sum(rows, row => row[1]) };
    }
    const rows = aggregate(lines, line => line.label, line => line.sign * line.taxable);
    return { headers: ['Product or service', 'Net sales before tax'], rows, total: sum(rows, row => row[1]) };
  }
  const rows = aggregate(docs, ([doc]) => type === 'clients' ? nameFor(db, doc.clientId) : doc.date.slice(0, 7),
    ([doc, sign]) => sign * invoiceValue(doc));
  if (type === 'sales') rows.sort((a, b) => a[0].localeCompare(b[0]));
  return { headers: [type === 'clients' ? 'Client' : 'Month', 'Net invoiced total'], rows, total: sum(rows, row => row[1]) };
}
function bars(rows, currency) {
  const visible = rows.slice(0, 8);
  const max = Math.max(1, ...visible.map(row => Math.abs(row.at(-1))));
  return visible.length ? `<div class="report-bars">${visible.map(row => {
    const value = row.at(-1);
    return `<div><span>${esc(row[0])}</span><meter min="0" max="${max}" value="${Math.abs(value)}" aria-label="${esc(row[0] + ' ' + format(value, currency))}"></meter><strong>${esc(format(value, currency))}</strong></div>`;
  }).join('')}</div>` : '';
}
export function reports(main, db) {
  const controls = `<div class="page-actions">${action('Export CSV', 'report-csv', 'outline-secondary', 'download')}${action('Print report', 'report-print', 'primary', 'printer')}</div>`;
  main.classList.add('report-page');
  main.innerHTML = heading('Reports', 'Review sales, cash flow, outstanding balances and tax by currency.', controls) +
    `<div class="card card-body report-controls mb-3"><label class="date-filter"><span>Report</span><select name="report" class="form-select">${option(Object.entries(reportNames), 'sales')}</select></label>
    ${dateRange(months(today(), 6)[0].toISOString().slice(0, 10), today())}<label class="date-filter"><span>Currency</span>${currencyField(db.settings.currency)}</label></div><div id="report-result"></div>`;
  const filter = $('.report-controls', main), result = $('#report-result');
  let current;
  function render() {
    const pick = name => $('[name=' + name + ']', filter).value;
    const key = pick('report'), from = pick('from'), to = pick('to'), currency = pick('currency');
    if (from && to && from > to) { current = null; result.innerHTML = '<p class="alert alert-warning">Choose a start date before the end date.</p>'; }
    else {
      const data = reportData(db, key, currency, from, to);
      const amounts = data.amounts || [data.headers.length - 1];
      current = { ...data, amounts, currency, key };
      result.innerHTML = `<div class="stack">${panel(reportNames[key], '<div class="report-total"><span>Total · ' + esc(currency) + '</span><strong>' +
        esc(format(data.total, currency)) + '</strong></div>' + (['sales', 'clients', 'products', 'expenses', 'tax', 'income'].includes(key) ? bars(data.rows, currency) : ''),
        '', (date(from) + ' – ' + date(to)))}
        ${panel('Report breakdown', table(data.headers, data.rows.map(row => row.map((value, index) =>
          esc(amounts.includes(index) ? format(value, currency) : value))), 'Report breakdown'))}</div>`;
    }
    $('#report-csv').disabled = $('#report-print').disabled = !current;
  }
  filter.onchange = render;
  $('#report-csv').onclick = () => csv(current.key + '-' + current.currency, current.headers,
    current.rows.map(row => row.map((value, index) => current.amounts.includes(index) ? major(value, current.currency) : value)));
  $('#report-print').onclick = () => window.print();
  render();
}
