import { update } from '../../mock/store.js';
import { addDays, balance, calculate, clientName, credited, major, newDoc, nextNumber, paid, posted, status, today, types } from './domain.js';
import { assertDocument, editor, transition } from './editor.js';
import { paper, setPrintSize, summaryMarkup } from './print.js';
import { $, action, badge, clientOptions, confirm, date, detailGrid, empty, esc, heading, icon, link, money, option, panel, recordsTable, statusLabel, url } from './ui.js';

const titles = { invoices: 'Invoices', quotes: 'Quotes', receipts: 'Receipts', credits: 'Credit notes' };
const descriptions = { invoices: 'Manage issued invoices, track balances and follow up on payments.',
  quotes: 'Prepare estimates, track client decisions and convert accepted quotes to invoices.',
  receipts: 'View receipts for payments you have recorded.', credits: 'Track adjustments to amounts on issued invoices.' };
const named = (db, doc) => clientName(doc.client || db.clients.find(row => row.id === doc.clientId));
const amount = (doc, val) => money(major(val, doc.currency), doc.currency);
const formatAmount = (row, value) => esc(amount(row, value(row)));
const listFilters = (db, type) => {
  const states = type === 'invoices' ? ['draft', 'issued', 'sent', 'partial', 'paid', 'overdue', 'void'] :
    type === 'quotes' ? ['draft', 'issued', 'accepted', 'rejected', 'converted'] : ['draft', 'issued'];
  return `<select name="state" class="form-select" aria-label="Status filter">${option([['', 'All statuses'], ...states.map(key => [key, statusLabel(key)])])}</select>
    <select name="client" class="form-select" aria-label="Client filter"><option value="">All clients</option>${clientOptions(db, '')}</select>
    <label class="inline-date"><span>From</span><input name="from" type="date" class="form-control"></label>
    <label class="inline-date"><span>To</span><input name="to" type="date" class="form-control"></label>`;
};
const anchor = (type, doc) => `<a class="record-link" href="${url(type, { id: doc.id })}">${esc(doc.number)}</a>`;
function actionsMenu(type, doc) {
  const items = [['View details', { id: doc.id }], ['Preview', { id: doc.id, view: 'preview' }]];
  if (doc.state === 'draft') items.push(['Edit draft', { id: doc.id, view: 'edit' }]);
  return `<details class="nav-menu row-menu"><summary class="icon-btn" aria-label="Actions for ${esc(doc.number)}">${icon('dots')}</summary>
    <div class="menu-items">${items.map(([label, params]) => '<a href="' + url(type, params) + '">' + label + '</a>').join('')}</div></details>`;
}
function list(main, db, type) {
  main.innerHTML = heading(titles[type], descriptions[type],
    link('New ' + types[type].toLowerCase(), url(type, { view: 'new' }), 'primary', 'plus')) + '<div id="documents-list"></div>';
  const total = row => type === 'receipts' ? row.amount : calculate(row).total;
  const moneyCol = (label, key, get) => ({ label, key, numeric: true, value: row => major(get(row), row.currency),
    render: row => formatAmount(row, get), csv: row => major(get(row), row.currency) });
  const columns = [
    { label: 'Number', key: 'number', value: row => row.number, render: row => anchor(type, row) },
    { label: 'Client', key: 'client', value: row => named(db, row) },
    { label: type === 'receipts' ? 'Payment date' : 'Issued', key: 'date', value: row => row.date, render: row => esc(date(row.date)) }
  ];
  if (type === 'invoices' || type === 'quotes') columns.push({ label: type === 'quotes' ? 'Expires' : 'Due date', key: 'due',
    value: row => row.due, render: row => esc(date(row.due)) });
  if (type === 'credits' || type === 'receipts') columns.push({ label: 'Original invoice', key: 'invoice',
    value: row => db.invoices.find(doc => doc.id === row.invoiceId)?.number || '—' });
  columns.push(moneyCol(type === 'receipts' ? 'Received' : 'Total', 'total', total));
  if (type === 'invoices') columns.push(moneyCol('Paid', 'paid', row => paid(db, row)), moneyCol('Balance', 'balance', row => balance(db, row)));
  columns.push({ label: 'Currency', csv: row => row.currency, render: row => `<span class="text-secondary small">${esc(row.currency)}</span>` },
    { label: 'Status', key: 'status', value: row => statusLabel(status(db, row, type)), render: row => badge(status(db, row, type)) },
    { label: 'Actions', render: row => actionsMenu(type, row) });
  const target = $('#documents-list');
  recordsTable(target, { label: titles[type], rows: db[type], columns, sort: 'date', selectable: type === 'invoices',
    csvName: type, extras: listFilters(db, type), placeholder: 'Search number or client…',
    search: row => row.number + ' ' + named(db, row) + ' ' + (row.po || ''),
    filter: (row, controls) => (!controls.state || status(db, row, type) === controls.state) && (!controls.client || row.clientId === controls.client)
      && (!controls.from || row.date >= controls.from) && (!controls.to || row.date <= controls.to),
    description: 'Create a document to start tracking it here.' });
  // Put the row menu outside the scroll container while open, so the final row can show all actions.
  target.addEventListener('toggle', event => {
    const details = event.target;
    if (!details.matches?.('.row-menu') || !details.open) return;
    const rect = $('summary', details).getBoundingClientRect();
    const menu = $('.menu-items', details);
    const top = rect.bottom + 5;
    menu.style.top = (top + menu.offsetHeight > innerHeight ? rect.top - menu.offsetHeight - 5 : top) + 'px';
    menu.style.left = Math.max(10, rect.right - menu.offsetWidth) + 'px';
  }, true);
  window.addEventListener('scroll', () => target.querySelectorAll('.row-menu[open]').forEach(menu => { menu.open = false; }), true);
}
function details(main, db, type, doc) {
  const isDraft = doc.state === 'draft';
  const isInvoice = type === 'invoices';
  const isQuote = type === 'quotes';
  const isReceipt = type === 'receipts';
  const isCredit = type === 'credits';
  const preview = url(type, { id: doc.id, view: 'preview' });
  const print = url(type, { id: doc.id, view: 'print' });
  const invoice = db.invoices.find(row => row.id === doc.invoiceId);
  const relatedPayments = isInvoice ? db.payments.filter(row => row.invoiceId === doc.id) : [];
  const relatedCredits = isInvoice ? db.credits.filter(row => row.invoiceId === doc.id) : [];
  const clientHref = url('clients', { id: doc.clientId });
  let actions = link('Preview', preview, 'outline-secondary', 'file-description') +
    link('Print', print, 'outline-secondary', 'printer');
  if (isDraft) actions += link('Edit draft', url(type, { id: doc.id, view: 'edit' }), 'primary');
  else if (isInvoice && posted(doc) && balance(db, doc) > 0) actions += link('Record payment', url('payments', { view: 'new', invoice: doc.id }), 'primary', 'plus');
  const businessActions = [];
  if (isDraft) businessActions.push(action('Issue document', 'issue-doc', 'primary'), action('Delete draft', 'delete-doc', 'outline-danger'));
  if (!isReceipt && !isCredit) businessActions.push(action('Duplicate', 'duplicate-doc'));
  if (isInvoice && posted(doc)) {
    if (doc.state === 'issued') businessActions.push(action('Mark as sent', 'sent-doc'));
    if (calculate(doc).total > credited(db, doc)) businessActions.push(link('Create credit note', url('credits', { view: 'new', invoice: doc.id })));
    if (!relatedPayments.length && !relatedCredits.some(row => posted(row))) businessActions.push(action('Void invoice', 'void-doc', 'outline-danger'));
  }
  if (isQuote && doc.state === 'issued') businessActions.push(action('Accept', 'accept-doc', 'primary'), action('Reject', 'reject-doc', 'outline-danger'));
  if (isQuote && doc.state === 'accepted') businessActions.push(action('Convert to invoice', 'convert-doc', 'primary'));
  if (doc.convertedId) businessActions.push(link('Open converted invoice', url('invoices', { id: doc.convertedId })));
  if (isReceipt) businessActions.push(link('Linked payment', url('payments', { id: doc.paymentId })));
  main.innerHTML = heading(doc.number, types[type] + ' · ' + named(db, doc), actions,
    `<a class="back-link" href="${url(type)}">${icon('arrow-left')}${titles[type]}</a>`) +
    `<div class="document-detail-layout"><div class="stack">
    ${panel('Overview', detailGrid([['Client', '<a href="' + clientHref + '">' + esc(named(db, doc)) + '</a>'],
      ['Issue date', esc(date(doc.date))], ...(!isCredit && !isReceipt ? [[isQuote ? 'Expiration date' : 'Due date', esc(date(doc.due))]] : []),
      ['Currency', esc(doc.currency)], ['Template', esc(doc.template)], ['Purchase order', esc(doc.po)],
      ...(invoice ? [['Original invoice', anchor('invoices', invoice)]] : []), ...(doc.notes ? [['Notes', esc(doc.notes)]] : [])]),
      badge(status(db, doc, type)))}
    ${isReceipt ? '' : panel('Line items', '<div class="table-responsive" tabindex="0" role="region" aria-label="Line items"><table class="table table-vcenter"><thead><tr><th>Description</th><th>Quantity</th><th>Tax</th><th class="text-end">Amount</th></tr></thead><tbody>' +
      doc.items.map((row, index) => '<tr><td class="wrap-cell">' + esc(row.description) + '</td><td>' + esc(row.quantity + ' ' + row.unit) +
        '</td><td>' + esc(row.tax) + '%</td><td class="text-end numeric">' + esc(amount(doc, calculate(doc).lines[index].total)) + '</td></tr>').join('') + '</tbody></table></div>')}
    ${isInvoice ? panel('Payments and credits', relatedPayments.length || relatedCredits.length ?
      '<div class="card-body linked-records">' + relatedPayments.map(row => '<a href="' + url('payments', { id: row.id }) + '">' + esc(date(row.date)) + ' · ' + esc(row.method) +
        ' · ' + esc(amount(doc, row.amount)) + '</a>').join('') +
      relatedCredits.map(row => '<a href="' + url('credits', { id: row.id }) + '">' + esc(row.number) + ' · ' + esc(amount(doc, calculate(row).total)) + '</a>').join('') + '</div>' :
      empty('No payments or credits yet', 'Recorded adjustments appear here.')) : ''}</div>
    <div class="stack">${panel(isReceipt ? 'Amount received' : 'Totals', '<div class="card-body">' + (isReceipt ?
      '<strong class="metric-value">' + esc(amount(doc, doc.amount)) + '</strong>' : summaryMarkup(db, doc, type)) + '</div>')}
    ${panel('Document actions', '<div class="card-body document-action-list">' + link('Download PDF', print, 'outline-secondary', 'download') +
      businessActions.join('') + '<p class="form-hint mb-0">For a PDF, choose Save as PDF in the browser print dialog.</p></div>')}</div></div>`;
  function change(id, newState, label, check, destructive = false) {
    $(id)?.addEventListener('click', () => confirm(label + '?', label === 'Mark as sent' ?
      'Record that you already sent this invoice. This action only changes its status.' :
      'This changes the document in your local workspace.', label, () => {
      update(current => {
        const row = current[type].find(item => item.id === doc.id);
        if (!row || row.state !== doc.state) throw new Error('The document has changed. Reload this page and try again.');
        if (check) check(current, row);
        row.state = newState;
        row.updatedAt = new Date().toISOString();
      });
      transition(type, doc.id, 'Document status updated.');
    }, destructive));
  }
  change('#issue-doc', 'issued', 'Issue document', (current, row) => {
    assertDocument(current, type, row);
    if (calculate(row).total <= 0) throw new Error('The document total must be positive.');
    row.client = current.clients.find(client => client.id === row.clientId);
  });
  change('#sent-doc', 'sent', 'Mark as sent');
  change('#accept-doc', 'accepted', 'Accept quote');
  change('#reject-doc', 'rejected', 'Reject quote', null, true);
  change('#void-doc', 'void', 'Void invoice', (current, row) => {
    if (current.payments.some(item => item.invoiceId === row.id) || current.credits.some(item => item.invoiceId === row.id && posted(item))) {
      throw new Error('An invoice with payments or issued credit notes cannot be voided.');
    }
  }, true);
  $('#delete-doc')?.addEventListener('click', () => confirm('Delete this draft?', 'This removes the draft from this browser.', 'Delete draft', () => {
    update(current => {
      if (current[type].find(row => row.id === doc.id)?.state !== 'draft') throw new Error('Only drafts can be deleted.');
      current[type] = current[type].filter(row => row.id !== doc.id);
    });
    transition(type, '', 'Draft deleted.');
  }, true));
  function copyTo(destination, convert) {
    const noun = types[destination].toLowerCase();
    confirm(convert ? 'Convert quote to invoice?' : 'Duplicate ' + noun + '?', 'A new editable draft will open with its own number.', convert ? 'Convert quote' : 'Duplicate', () => {
      const id = update(current => {
        const source = current[type].find(row => row.id === doc.id);
        if (!source || (convert && source.state !== 'accepted')) throw new Error('This source document is unavailable.');
        const baseline = newDoc(current, destination);
        const duplicate = { ...baseline, clientId: source.clientId, client: source.client, currency: source.currency,
          items: structuredClone(source.items), shipping: source.shipping, po: source.po, notes: source.notes, template: source.template,
          paper: source.paper, taxMode: source.taxMode, conditions: source.conditions, instructions: source.instructions,
          bank: source.bank, terms: source.terms, due: addDays(today(), source.terms), number: nextNumber(current, destination),
          id: crypto.randomUUID(), documentAccent: current.settings.documentAccent };
        current[destination].push(duplicate);
        if (convert) { source.state = 'converted'; source.convertedId = duplicate.id; source.updatedAt = new Date().toISOString(); }
        return duplicate.id;
      });
      sessionStorage.setItem('fastinvoice.message', 'Draft created from ' + doc.number + '.');
      location.href = url(destination, { id, view: 'edit' });
    });
  }
  $('#duplicate-doc')?.addEventListener('click', () => copyTo(type, false));
  $('#convert-doc')?.addEventListener('click', () => copyTo('invoices', true));
}
function preview(main, db, type, doc, printView) {
  main.classList.add('document-preview-page');
  const back = url(type, { id: doc.id });
  main.innerHTML = heading(doc.number + ' preview', 'Review the document before printing or saving a PDF.',
    link('Back to details', back) + action('Print / Save PDF', 'print-document', 'primary', 'printer')) +
    `<div class="print-toolbar card card-body"><label class="date-filter">Template<select class="form-select" name="template">${option(['Classic', 'Modern', 'Minimal', 'Corporate', 'Compact'], doc.template)}</select></label>
    <label class="date-filter">Paper size<select class="form-select" name="paper">${option([['A4', 'A4'], ['Letter', 'US Letter']], doc.paper)}</select></label>
    <small class="text-secondary">Preview settings apply to this print session.</small></div><div class="print-sheet"></div>`;
  const toolbar = $('.print-toolbar', main);
  const sheet = $('.print-sheet', main);
  function render() {
    const options = { ...doc, template: $('[name=template]', toolbar).value, paper: $('[name=paper]', toolbar).value };
    sheet.innerHTML = paper(db, options, type);
    setPrintSize(options.paper);
  }
  toolbar.onchange = render;
  $('#print-document').onclick = () => window.print();
  render();
  if (printView) requestAnimationFrame(() => { $('#print-document').focus(); window.print(); });
}
export function documents(main, db, type, params) {
  const id = params.get('id');
  const view = params.get('view');
  const doc = db[type].find(row => row.id === id);
  if (view === 'new') editor(main, db, type, params);
  else if (!id) list(main, db, type);
  else if (!doc) main.innerHTML = heading('Document unavailable', 'This document could not be found.', link('Back to ' + titles[type].toLowerCase(), url(type)));
  else if (view === 'edit' && doc.state === 'draft') editor(main, db, type, params, doc);
  else if (view === 'preview' || view === 'print') preview(main, db, type, doc, view === 'print');
  else details(main, db, type, doc);
}
