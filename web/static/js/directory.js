import { update } from '../../mock/store.js';
import { balance, calculate, clientName, major, minor, posted, status, today } from './domain.js';
import { transition } from './editor.js';
import { $, badge, clientOptions, confirm, currencyOptions, date, detailGrid, empty, esc, field, heading, icon, link, money, option, panel, recordsTable, url } from './ui.js';

const configs = {
  clients: { title: 'Clients', single: 'client', description: 'Manage billing contacts, client activity and open balances.' },
  products: { title: 'Products & services', single: 'catalog item', description: 'Keep commonly billed products and services ready for invoice line items.' },
  payments: { title: 'Payments', single: 'payment', description: 'Record money received and match it to an issued invoice.' },
  expenses: { title: 'Expenses', single: 'expense', description: 'Track business spending by vendor and category.' }
};
const expenseCategories = ['Software', 'Office', 'Travel', 'Contractors', 'Marketing', 'Other'];
const client = (db, id) => db.clients.find(row => row.id === id);
const invoice = (db, id) => db.invoices.find(row => row.id === id);
const fmt = (value, currency) => esc(money(major(value, currency), currency));
const control = (name, label, choices) => `<select name="${name}" class="form-select" aria-label="${esc(label)}">${option(choices)}</select>`;
const textCol = (label, key) => ({ label, key, value: row => row[key] || '—' });
const dateCol = (label, key) => ({ ...textCol(label, key), render: row => esc(date(row[key])) });
const amountCol = (label, key, minorUnits = true) => ({ label, key, numeric: true,
  value: row => minorUnits ? major(row[key], row.currency) : Number(row[key]),
  render: row => minorUnits ? fmt(row[key], row.currency) : esc(money(Number(row[key]), row.currency)) });
const statusCol = { label: 'Status', key: 'status', value: row => row.archived ? 'Archived' : 'Active',
  render: row => badge(row.archived ? 'archived' : 'active') };
const activeFilter = control('activity', 'Activity filter', [['active', 'Active'], ['archived', 'Archived'], ['all', 'All records']]);
const isActive = (row, value) => value === 'all' || Boolean(row.archived) === (value === 'archived');
const linkTo = (type, id, label) => `<a class="record-link" href="${url(type, { id })}">${esc(label)}</a>`;
const dates = '<label class="inline-date">From <input name="from" type="date" class="form-control"></label><label class="inline-date">To <input name="to" type="date" class="form-control"></label>';
const withinDate = (row, controls) => (!controls.from || row.date >= controls.from) && (!controls.to || row.date <= controls.to);
function newLabel(type) { return type === 'payments' ? 'Record payment' : 'New ' + configs[type].single; }
function listing(main, db, type) {
  const info = configs[type];
  main.innerHTML = heading(info.title, info.description, link(newLabel(type), url(type, { view: 'new' }), 'primary', 'plus')) + '<div id="directory-list"></div>';
  const listColumns = {
    clients: [
      { label: 'Client', key: 'company', value: clientName, render: row => linkTo(type, row.id, clientName(row)) },
      textCol('Contact', 'name'), textCol('Email', 'email'), textCol('Country', 'country'), textCol('Currency', 'currency'), statusCol
    ],
    products: [
      { ...textCol('Item', 'name'), render: row => linkTo(type, row.id, row.name) }, textCol('SKU', 'sku'), textCol('Type', 'type'),
      textCol('Unit', 'unit'), amountCol('Unit price', 'price', false), textCol('Currency', 'currency'), statusCol
    ],
    payments: [
      { label: 'Reference', key: 'reference', value: row => row.reference || row.id, render: row => linkTo(type, row.id, row.reference || row.id) },
      { label: 'Invoice', key: 'invoice', value: row => invoice(db, row.invoiceId)?.number || '—',
        render: row => linkTo('invoices', row.invoiceId, invoice(db, row.invoiceId)?.number || 'Invoice') },
      { label: 'Client', key: 'client', value: row => clientName(client(db, row.clientId)) },
      dateCol('Received', 'date'), textCol('Method', 'method'), amountCol('Amount', 'amount'), textCol('Currency', 'currency')
    ],
    expenses: [
      { ...textCol('Vendor', 'vendor'), render: row => linkTo(type, row.id, row.vendor) }, textCol('Category', 'category'),
      dateCol('Date', 'date'), amountCol('Amount', 'amount'), amountCol('Tax included', 'tax'), textCol('Currency', 'currency')
    ]
  };
  const filterSets = {
    clients: { extras: activeFilter + control('kind', 'Client type', [['', 'All types'], ['company', 'Companies'], ['individual', 'Individuals']]),
      filter: (row, values) => isActive(row, values.activity) && (!values.kind || row.type === values.kind), sort: 'company', direction: 'asc' },
    products: { extras: activeFilter + control('kind', 'Catalog type', [['', 'All types'], ['product', 'Products'], ['service', 'Services']]),
      filter: (row, values) => isActive(row, values.activity) && (!values.kind || row.type === values.kind), sort: 'name', direction: 'asc' },
    payments: { extras: control('method', 'Method filter', [['', 'All methods'], ...new Set(db.payments.map(row => row.method))]) +
      '<select class="form-select" name="client" aria-label="Client filter"><option value="">All clients</option>' + clientOptions(db, '') + '</select>' + dates,
      filter: (row, values) => withinDate(row, values) && (!values.method || row.method === values.method) && (!values.client || row.clientId === values.client), sort: 'date' },
    expenses: { extras: control('category', 'Category filter', [['', 'All categories'], ...expenseCategories]) + dates,
      filter: (row, values) => withinDate(row, values) && (!values.category || row.category === values.category), sort: 'date' }
  };
  const columns = listColumns[type];
  recordsTable($('#directory-list'), { label: info.title, rows: db[type], columns, csvName: type, ...filterSets[type],
    search: row => columns.map(col => col.value(row)).join(' '), description: 'Add a record to start tracking it here.' });
}
const required = { required: true };
const select = (name, label, value, choices, isRequired = false) => field(name, label, value, { options: option(choices, value), required: isRequired });
const number = (name, label, value, attrs = {}) => field(name, label, value, { type: 'number', required: true, attrs: { min: 0, step: 'any', ...attrs } });
const currencyField = (value) => field('currency', 'Currency', value, { options: currencyOptions(value) });
const noteFields = (row, name = 'notes', label = 'Notes') => field(name, label, row[name], { type: 'textarea', wide: true });

function fields(db, type, row, params) {
  if (type === 'clients') return [
    select('type', 'Client type', row.type || 'company', [['company', 'Company'], ['individual', 'Individual']]),
    field('name', 'Contact name', row.name, required), field('company', 'Company name', row.company),
    field('email', 'Email', row.email, { type: 'email' }), field('phone', 'Phone', row.phone, { type: 'tel' }),
    field('website', 'Website', row.website, { type: 'url' }), field('country', 'Country', row.country),
    field('taxId', 'Tax identification number', row.taxId), field('vat', 'VAT number', row.vat),
    currencyField(row.currency || db.settings.currency), number('terms', 'Payment terms (days)', row.terms ?? db.settings.terms, { max: 365, step: 1 }),
    noteFields(row, 'billingAddress', 'Billing address'), noteFields(row, 'shippingAddress', 'Shipping address'), noteFields(row)
  ].join('');
  if (type === 'products') return [
    field('name', 'Name', row.name, required), field('sku', 'SKU', row.sku), select('type', 'Type', row.type || 'service', [['service', 'Service'], ['product', 'Product']]),
    field('unit', 'Unit', row.unit || 'item', required), number('price', 'Price', row.price ?? 0), currencyField(row.currency || db.settings.currency),
    number('tax', 'Default tax rate (%)', row.tax ?? 0, { max: 100 }), noteFields(row, 'description', 'Description')
  ].join('');
  if (type === 'expenses') {
    const currency = row.currency || db.settings.currency;
    return [
      field('vendor', 'Vendor', row.vendor, required), select('category', 'Category', row.category || 'Software', expenseCategories),
      field('date', 'Expense date', row.date || today(), { type: 'date', required: true }), currencyField(currency),
      number('amount', 'Total amount', major(row.amount || 0, currency), { min: .001 }),
      number('tax', 'Tax included in total', major(row.tax || 0, currency)), noteFields(row)
    ].join('');
  }
  return [
    select('invoiceId', 'Linked invoice', params.get('invoice') || '', [['', 'Choose an open invoice'], ...db.invoices
      .filter(doc => posted(doc) && balance(db, doc) > 0).sort((a, b) => b.date.localeCompare(a.date)).map(doc =>
        [doc.id, doc.number + ' · ' + clientName(doc.client) + ' · ' + doc.currency + ' ' + major(balance(db, doc), doc.currency)])], true),
    number('amount', 'Amount received', '', { min: .001 }),
    select('method', 'Payment method', db.settings.methods[0], db.settings.methods, true),
    field('date', 'Payment date', today(), { type: 'date', required: true, attrs: { max: today() } }),
    field('reference', 'Payment reference', ''), noteFields(row),
    '<p class="form-hint span-full" id="payment-hint">The amount can be lower than the outstanding balance.</p>'
  ].join('');
}
function form(main, db, type, params, existing) {
  const info = configs[type];
  const title = existing ? 'Edit ' + info.single : newLabel(type);
  const target = existing ? url(type, { id: existing.id }) : url(type);
  main.innerHTML = heading(title, info.description, link('Cancel', target)) +
    `<form class="directory-form" id="record-form">${panel(type === 'payments' ? 'Payment details' : 'Record details',
      '<div class="card-body"><div class="form-grid">' + fields(db, type, existing || {}, params) + '</div>' +
      '<p class="alert alert-danger mt-3 mb-0" id="form-error" hidden role="alert"></p></div>')}
      <div class="form-footer">${link('Cancel', target)}<button type="submit" class="btn btn-primary">${type === 'payments' ? 'Record payment' : 'Save ' + info.single}</button></div></form>`;
  const formEl = $('#record-form');
  let dirty = false;
  formEl.oninput = () => { dirty = true; };
  window.addEventListener('beforeunload', event => { if (dirty) { event.preventDefault(); event.returnValue = ''; } });
  if (type === 'payments') {
    const invoiceInput = $('[name=invoiceId]', formEl);
    const amountInput = $('[name=amount]', formEl);
    const dateInput = $('[name=date]', formEl);
    function hint() {
      const row = invoice(db, invoiceInput.value);
      amountInput.value = '';
      if (row) {
        const outstanding = major(balance(db, row), row.currency);
        amountInput.max = outstanding;
        amountInput.value = outstanding;
        dateInput.min = row.date;
        $('#payment-hint').textContent = 'Available to pay: ' + row.currency + ' ' + money(outstanding, row.currency) + '.';
      } else {
        amountInput.removeAttribute('max'); dateInput.removeAttribute('min');
        $('#payment-hint').textContent = 'Choose an invoice to see its current balance.';
      }
    }
    invoiceInput.onchange = hint;
    hint();
  }
  formEl.onsubmit = event => {
    event.preventDefault();
    const values = Object.fromEntries([...new FormData(formEl)].map(([key, value]) => [key, String(value).trim()]));
    try {
      const id = update(current => {
        const prior = current[type].find(row => row.id === existing?.id);
        if (existing && !prior) throw new Error('The record was removed. Return to the list and try again.');
        const incoming = { ...prior, ...values, id: prior?.id || crypto.randomUUID(), updatedAt: new Date().toISOString() };
        incoming.createdAt ||= incoming.updatedAt;
        if (type === 'clients') {
          if (!incoming.name || (incoming.type === 'company' && !incoming.company)) throw new Error('Enter the contact name and company name for a company client.');
          if (incoming.type === 'individual') incoming.company = '';
          incoming.terms = Number(incoming.terms);
          incoming.archived = Boolean(prior?.archived);
        }
        if (type === 'products') {
          if (!incoming.name || !incoming.unit) throw new Error('Enter the name and unit.');
          if (incoming.sku && current.products.some(row => row.id !== incoming.id && row.sku.toLowerCase() === incoming.sku.toLowerCase())) throw new Error('This SKU is already in use.');
          incoming.price = Number(incoming.price); incoming.tax = Number(incoming.tax); incoming.archived = Boolean(prior?.archived);
        }
        if (type === 'expenses') {
          incoming.amount = minor(incoming.amount, incoming.currency);
          incoming.tax = minor(incoming.tax, incoming.currency);
          if (!incoming.vendor || incoming.amount <= 0 || incoming.tax > incoming.amount) throw new Error('Enter a vendor, a positive expense amount and tax within that amount.');
        }
        if (type === 'payments') {
          const linked = invoice(current, incoming.invoiceId);
          if (!linked || !posted(linked)) throw new Error('Choose a currently issued invoice.');
          incoming.clientId = linked.clientId;
          incoming.currency = linked.currency;
          incoming.amount = minor(incoming.amount, incoming.currency);
          if (incoming.amount <= 0 || incoming.amount > balance(current, linked)) throw new Error('Enter a positive amount at or below the current invoice balance.');
          if (incoming.date < linked.date || incoming.date > today()) throw new Error('Choose a payment date between the invoice date and today.');
        }
        if (prior) current[type][current[type].indexOf(prior)] = incoming;
        else current[type].push(incoming);
        return incoming.id;
      });
      dirty = false;
      transition(type, id, (type === 'payments' ? 'Payment recorded' : 'Record saved') + ' in this browser.');
    } catch (error) { const status = $('#form-error'); status.textContent = error.message; status.hidden = false; }
  };
}
function linkedList(rows, render, title) {
  return rows.length ? '<ul class="plain-list client-list">' + rows.map(row => '<li>' + render(row) + '</li>').join('') + '</ul>' :
    empty('No ' + title.toLowerCase() + ' yet', 'New records for this client will appear here.');
}
function clientDetail(db, row, view) {
  const tabs = { overview: 'Overview', invoices: 'Invoices', quotes: 'Quotes', payments: 'Payments', balances: 'Outstanding balances', activity: 'Activity history' };
  const active = tabs[view] ? view : 'overview';
  const clientRows = name => db[name].filter(item => item.clientId === row.id);
  const invoices = clientRows('invoices');
  const open = invoices.filter(doc => posted(doc) && balance(db, doc));
  const totals = Object.entries(Object.groupBy(open, doc => doc.currency));
  const summary = totals.map(([currency, rows]) => [currency, fmt(rows.reduce((acc, doc) => acc + balance(db, doc), 0), currency)]);
  const docs = (type, items) => linkedList(items, doc => linkTo(type, doc.id, doc.number) + '<span>' + esc(date(doc.date)) +
    '</span><strong>' + fmt(type === 'invoices' && active === 'balances' ? balance(db, doc) : calculate(doc).total, doc.currency) + '</strong>', tabs[type]);
  let body;
  switch (active) {
    case 'invoices': body = docs('invoices', invoices); break;
    case 'quotes': body = docs('quotes', clientRows('quotes')); break;
    case 'payments': body = linkedList(clientRows('payments'), payment => linkTo('payments', payment.id, payment.reference || payment.id) +
      '<span>' + esc(date(payment.date)) + '</span><strong>' + fmt(payment.amount, payment.currency) + '</strong>', 'payments'); break;
    case 'balances': body = (summary.length ? detailGrid(summary) : '') + docs('invoices', open); break;
    case 'activity': {
      const activity = ['invoices', 'quotes', 'payments', 'receipts', 'credits'].flatMap(type => clientRows(type).map(record =>
        ({ record, type, stamp: (record.updatedAt || record.date).slice(0, 10) }))).sort((a, b) => b.stamp.localeCompare(a.stamp));
      body = linkedList(activity, ({ record, type, stamp }) => linkTo(type, record.id, record.number || record.reference || record.id) +
        '<span>' + esc(date(stamp)) + '</span><strong>' + esc(record.state || 'Recorded') + '</strong>', 'activity');
      break;
    }
    default: body = detailGrid([['Contact', esc(row.name)], ['Type', esc(row.type)], ['Email', esc(row.email)], ['Phone', esc(row.phone)],
      ['Website', esc(row.website)], ['Country', esc(row.country)], ['Billing address', esc(row.billingAddress)], ['Shipping address', esc(row.shippingAddress)],
      ['Tax identification', esc(row.taxId)], ['VAT number', esc(row.vat)], ['Default currency', esc(row.currency)],
      ['Payment terms', esc(row.terms + ' days')], ['Notes', esc(row.notes)], ...summary.map(([currency, value]) => ['Outstanding · ' + currency, value])]);
  }
  const nav = '<nav class="section-tabs" aria-label="Client sections">' + Object.entries(tabs).map(([key, label]) =>
    `<a href="${url('clients', { id: row.id, view: key })}" ${key === active ? 'aria-current="page"' : ''}>${esc(label)}</a>`).join('') + '</nav>';
  return nav + panel(tabs[active], body, badge(row.archived ? 'archived' : 'active'));
}
function details(main, db, type, row, params) {
  const info = configs[type];
  const label = { clients: clientName(row), products: row.name, payments: row.reference || 'Payment details', expenses: row.vendor }[type];
  const back = `<a class="back-link" href="${url(type)}">${icon('arrow-left')}${esc(info.title)}</a>`;
  const archived = ['clients', 'products'].includes(type);
  const receipt = type === 'payments' && db.receipts.find(doc => doc.paymentId === row.id);
  let actions = type === 'payments' ? link(receipt ? 'View receipt' : 'Create receipt',
    receipt ? url('receipts', { id: receipt.id }) : url('receipts', { view: 'new', payment: row.id }), 'primary') :
    link('Edit ' + info.single, url(type, { id: row.id, view: 'edit' }), 'primary');
  if (archived) actions += `<button class="btn btn-outline-secondary" type="button" id="archive-record">${row.archived ? 'Restore' : 'Archive'}</button>`;
  if (type === 'clients' && !row.archived) actions += link('New invoice', url('invoices', { view: 'new', client: row.id }), 'outline-secondary', 'plus');
  main.innerHTML = heading(label, '', actions, back);
  if (type === 'clients') main.insertAdjacentHTML('beforeend', clientDetail(db, row, params.get('view')));
  else {
    const values = type === 'products' ? [['SKU', esc(row.sku)], ['Type', esc(row.type)], ['Unit', esc(row.unit)],
      ['Price', esc(money(row.price, row.currency))], ['Currency', esc(row.currency)], ['Default tax', esc(row.tax + '%')], ['Description', esc(row.description)]] :
      type === 'payments' ? [['Amount received', fmt(row.amount, row.currency)], ['Currency', esc(row.currency)], ['Payment date', esc(date(row.date))],
        ['Method', esc(row.method)], ['Reference', esc(row.reference)], ['Client', linkTo('clients', row.clientId, clientName(client(db, row.clientId)))],
        ['Invoice', linkTo('invoices', row.invoiceId, invoice(db, row.invoiceId)?.number || row.invoiceId)], ['Notes', esc(row.notes)]] :
        [['Category', esc(row.category)], ['Expense date', esc(date(row.date))], ['Amount', fmt(row.amount, row.currency)],
          ['Tax included', fmt(row.tax, row.currency)], ['Currency', esc(row.currency)], ['Notes', esc(row.notes)]];
    main.insertAdjacentHTML('beforeend', panel('Details', detailGrid(values), archived ? badge(row.archived ? 'archived' : 'active') : ''));
  }
  $('#archive-record')?.addEventListener('click', () => {
    const label = row.archived ? 'Restore' : 'Archive';
    confirm(label + ' ' + info.single + '?', row.archived ? 'The record will be available for new documents.' :
      'This hides the record from active lists and new documents. Existing documents retain their details.', label, () => {
      update(current => {
        const record = current[type].find(item => item.id === row.id);
        if (!record) throw new Error('This record no longer exists.');
        record.archived = !row.archived;
        record.updatedAt = new Date().toISOString();
      });
      transition(type, row.id, row.archived ? 'Record restored.' : 'Record archived.');
    });
  });
}
export function directory(main, db, type, params) {
  const id = params.get('id'), view = params.get('view');
  const row = db[type].find(item => item.id === id);
  if (view === 'new') form(main, db, type, params);
  else if (!id) listing(main, db, type);
  else if (!row) main.innerHTML = heading('Record unavailable', 'This record could not be found.', link('Back to list', url(type)));
  else if (view === 'edit' && type !== 'payments') form(main, db, type, params, row);
  else details(main, db, type, row, params);
}
