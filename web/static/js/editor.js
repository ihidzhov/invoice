import { update } from '../../mock/store.js';
import { addDays, blankItem, calculate, clientName, major, newDoc, nextNumber, posted, today, types } from './domain.js';
import { paper, safeLogo, summaryMarkup } from './print.js';
import { $, $$, action, confirm, currencyOptions, dialog, esc, field, heading, icon, link, option, panel, templateOptions, url } from './ui.js';

export function transition(page, id, message) {
  sessionStorage.setItem('fastinvoice.message', message);
  location.href = id ? url(page, { id }) : url(page);
}
function creditLimit(db, original, editing = '') {
  return calculate(original).total - db.credits.filter(doc => doc.invoiceId === original.id && doc.id !== editing && posted(doc))
    .reduce((sum, doc) => sum + calculate(doc).total, 0);
}
export function assertCredit(db, doc) {
  const original = db.invoices.find(invoice => invoice.id === doc.invoiceId);
  if (!original || !posted(original) || original.currency !== doc.currency || original.clientId !== doc.clientId) {
    throw new Error('Choose an issued original invoice in the same currency.');
  }
  if (calculate(doc).total > creditLimit(db, original, doc.id)) throw new Error('The adjustment exceeds the amount available to credit.');
}
export function assertDocument(db, type, doc) {
  if (type !== 'receipts' && !db.clients.some(client => client.id === doc.clientId)) throw new Error('Select a client from the suggestions.');
  if (type !== 'receipts' && (!doc.items.length || doc.items.some(item => !item.description.trim()))) throw new Error('Enter a description for every line item.');
  if ((type === 'invoices' || type === 'quotes') && doc.due < doc.date) throw new Error('The due or expiration date must be on or after the document date.');
  if (doc.number && db[type].some(row => row.number.toLowerCase() === doc.number.toLowerCase() && row.id !== doc.id)) throw new Error('This document number is already in use.');
  if (type === 'credits') assertCredit(db, doc);
}
function safeImage(file) {
  if (!['image/png', 'image/jpeg', 'image/webp'].includes(file.type) || file.size > 400000) {
    throw new Error('Choose a PNG, JPEG or WebP logo up to 400 KB.');
  }
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(reader.result);
    reader.onerror = () => reject(new Error('The logo could not be read.'));
    reader.readAsDataURL(file);
  });
}
export { safeImage };
function createClientModal(db, choose) {
  dialog('Create client', '<div class="form-grid">' + field('name', 'Contact name', '', { required: true }) +
    field('company', 'Company name') + field('email', 'Email', '', { type: 'email' }) +
    field('currency', 'Currency', db.settings.currency, { options: currencyOptions(db.settings.currency) }) +
    field('billingAddress', 'Billing address', '', { type: 'textarea', wide: true }) + '</div>', 'Create client', data => {
    const row = { ...Object.fromEntries(data), id: crypto.randomUUID(), type: data.get('company') ? 'company' : 'individual',
      terms: Number(db.settings.terms), archived: false };
    if (!row.name.trim()) throw new Error('Enter the client name.');
    update(current => current.clients.push(row));
    db.clients.push(row);
    choose(row);
  });
}
function receiptEditor(main, db, params) {
  const available = db.payments.filter(payment => !db.receipts.some(doc => doc.paymentId === payment.id));
  main.innerHTML = heading('New receipt', 'Create a receipt for a recorded payment.', link('Cancel', 'receipts.html')) +
    `<form id="receipt-form" class="stack">${panel('Payment and receipt details', '<div class="card-body form-grid">' +
      field('paymentId', 'Linked payment', '', { required: true, options: option([['', 'Choose a payment'], ...available.map(row => {
        const invoice = db.invoices.find(doc => doc.id === row.invoiceId);
        return [row.id, (invoice?.number || 'Payment') + ' · ' + row.date + ' · ' + row.currency + ' ' + major(row.amount, row.currency)];
      })], params.get('payment') || '') }) +
      field('template', 'Document template', db.settings.template, { options: templateOptions(db.settings.template) }) +
      field('paper', 'Paper size', db.settings.paper, { options: option(['A4', 'Letter'], db.settings.paper) }) +
      field('notes', 'Notes', '', { type: 'textarea', wide: true }) + '</div>')}
      ${available.length ? '' : '<div class="alert alert-info">All recorded payments have a receipt. <a href="payments.html?view=new">Record a payment</a> to create another.</div>'}
      <p class="alert alert-danger" id="editor-error" role="alert" hidden></p>
      <div class="form-footer"><button class="btn btn-primary" type="submit" ${available.length ? '' : 'disabled'}>Create receipt</button></div></form>`;
  let dirty = false;
  window.addEventListener('beforeunload', event => { if (dirty) { event.preventDefault(); event.returnValue = ''; } });
  $('#receipt-form').oninput = () => { dirty = true; };
  $('#receipt-form').onsubmit = event => {
    event.preventDefault();
    const values = Object.fromEntries(new FormData(event.currentTarget));
    try {
      const id = update(current => {
        const payment = current.payments.find(row => row.id === values.paymentId);
        const invoice = current.invoices.find(row => row.id === payment?.invoiceId);
        if (!payment || !invoice || current.receipts.some(doc => doc.paymentId === payment.id)) throw new Error('This payment is unavailable for a new receipt.');
        const incoming = newDoc(current, 'receipts', { ...values, id: crypto.randomUUID(), number: nextNumber(current, 'receipts'),
          state: 'issued', date: payment.date, currency: payment.currency, clientId: invoice.clientId, client: invoice.client,
          business: invoice.business, amount: payment.amount, method: payment.method, invoiceId: invoice.id, items: [],
          documentAccent: current.settings.documentAccent });
        current.receipts.push(incoming);
        return incoming.id;
      });
      dirty = false;
      transition('receipts', id, 'Receipt created in this browser.');
    } catch (error) { const status = $('#editor-error'); status.textContent = error.message; status.hidden = false; }
  };
}
const itemField = (index, key, label, value, attrs, type = 'number') =>
  field('item_' + index + '_' + key, label, value, { type, attrs: { 'data-item': key, ...attrs } });

export function editor(main, db, type, params, existing) {
  if (type === 'receipts') return receiptEditor(main, db, params);
  const isCredit = type === 'credits';
  const isQuote = type === 'quotes';
  const originalId = existing?.invoiceId || params.get('invoice');
  const originals = db.invoices.filter(doc => posted(doc) && creditLimit(db, doc, existing?.id) > 0);
  const original = originals.find(doc => doc.id === originalId);
  const starter = original ? { clientId: original.clientId, shipping: original.shipping, currency: original.currency, items: original.items,
    invoiceId: original.id, business: original.business, client: original.client, taxMode: original.taxMode } : {};
  const doc = structuredClone(existing || newDoc(db, type, { clientId: params.get('client') || '', documentAccent: db.settings.documentAccent, ...starter }));
  let dirty = false;
  const target = existing ? url(type, { id: existing.id }) : url(type);
  const typeName = types[type].toLowerCase();
  const business = doc.business;
  main.innerHTML = heading((existing ? 'Edit ' : 'New ') + typeName, isCredit ? 'Choose the original invoice and adjust its quantities or amounts.' :
    'Enter client details, add line items and review the document before issuing.', link('Cancel', target)) +
    `<form id="document-editor" class="editor-layout">
      <div class="stack">
        ${isCredit ? panel('Original invoice', '<div class="card-body form-grid">' + field('invoiceId', 'Invoice to credit', '', { required: true,
          options: option([['', 'Choose an issued invoice'], ...originals.map(row => [row.id, row.number + ' · ' + clientName(row.client)])], doc.invoiceId) }) +
          '<div class="field"><label class="form-label">Adjustment</label><div class="d-flex gap-2 flex-wrap">' +
          action('Use full invoice', 'credit-full') + action('Start with editable lines', 'credit-partial') + '</div></div></div>') : ''}
        ${panel('Document details', `<div class="card-body"><div class="business-strip">${safeLogo(business.logo) ? '<img class="business-logo" alt="Business logo" src="' + esc(safeLogo(business.logo)) + '">' : icon('building')}<div><strong>${esc(business.name || 'My business')}</strong>
          <small>${esc(business.email || 'Business profile')}${business.address ? ' · ' + esc(business.address.split('\n')[0]) : ''}</small></div>
          <a href="settings.html" class="ms-auto">Business profile</a></div>
          <div class="form-grid document-fields">
            ${isCredit ? '' : '<div class="field"><label class="form-label" for="clientSearch">Client</label><div class="input-group"><input class="form-control" id="clientSearch" name="clientSearch" list="client-options" autocomplete="off" placeholder="Search clients…" required><button class="btn btn-outline-secondary" type="button" id="new-client" aria-label="Create client">' + icon('plus') + '</button></div><datalist id="client-options"></datalist><input type="hidden" name="clientId"></div>'}
            ${field('number', (isQuote ? 'Quote' : isCredit ? 'Credit note' : 'Invoice') + ' number', doc.number, { attrs: { placeholder: 'Assigned when first saved', maxlength: 60 } })}
            ${field('date', 'Issue date', doc.date, { type: 'date', required: true })}
            ${isCredit ? '' : field('due', isQuote ? 'Expiration date' : 'Due date', doc.due, { type: 'date', required: true })}
            ${isCredit || isQuote ? '' : field('terms', 'Payment terms (days)', doc.terms, { type: 'number', attrs: { min: 0, max: 365, step: 1 } })}
            ${field('po', 'Purchase order number', doc.po)}
            ${field('currency', 'Currency', doc.currency, { options: currencyOptions(doc.currency), attrs: isCredit ? { disabled: 'disabled' } : {} })}
            ${field('template', 'Document template', doc.template, { options: templateOptions(doc.template) })}
            ${field('paper', 'Paper size', doc.paper, { options: option([['A4', 'A4'], ['Letter', 'US Letter']], doc.paper) })}
            ${field('taxMode', 'Line tax mode', doc.taxMode, { options: option([['exclusive', 'Exclusive'], ['inclusive', 'Inclusive']], doc.taxMode), attrs: isCredit ? { disabled: 'disabled' } : {} })}
            ${field('logo', 'Document logo', '', { type: 'file', attrs: { accept: 'image/png,image/jpeg,image/webp' }, help: 'Optional. Uses the business logo by default.' })}
          </div></div>`)}
        ${panel('Line items', '<div id="line-items" class="line-items"></div><div class="line-footer">' + action('Add item', 'add-item', 'outline-secondary', 'plus') + '</div>')}
        ${panel('Notes and payment', '<div class="card-body form-grid">' +
          field('notes', 'Notes', doc.notes, { type: 'textarea' }) + field('conditions', 'Terms and conditions', doc.conditions, { type: 'textarea' }) +
          field('instructions', 'Payment instructions', doc.instructions, { type: 'textarea' }) + field('bank', 'Bank details', doc.bank, { type: 'textarea' }) + '</div>')}
      </div>
      <aside class="editor-side stack">
        ${panel('Summary', '<div class="card-body">' + field('shipping', 'Shipping', doc.shipping, { type: 'number', attrs: { min: 0, step: 'any' } }) +
          '<div id="editor-summary" class="mt-3"></div><div class="editor-actions"><button class="btn btn-primary" type="submit" name="intent" value="issue">Issue ' +
          typeName + '</button><button class="btn btn-outline-secondary" type="submit" name="intent" value="draft">Save draft</button>' +
          action('Preview', 'editor-preview', 'outline-secondary', 'file-description') + '</div><p class="alert alert-danger mt-3 mb-0" id="editor-error" role="alert" hidden></p></div>')}
        ${panel('Live preview', '<div id="live-paper" class="live-paper"></div>')}
      </aside>
    </form>`;
  const form = $('#document-editor');
  const input = name => form.elements.namedItem(name);
  const lineContainer = $('#line-items');
  const docName = row => clientName(row) + (row.email ? ' · ' + row.email : '');
  function showClients(selected) {
    const list = db.clients.filter(row => !row.archived || row.id === selected);
    $('#client-options').innerHTML = list.map(row => '<option value="' + esc(docName(row)) + '"></option>').join('');
    const client = db.clients.find(row => row.id === selected);
    input('clientId').value = client ? client.id : '';
    input('clientSearch').value = client ? docName(client) : '';
  }
  function applyClient(client) {
    input('clientId').value = client?.id || '';
    if (client && !existing) {
      input('currency').value = client.currency;
      if (input('terms')) {
        input('terms').value = client.terms;
        input('due').value = addDays(input('date').value || today(), client.terms);
      }
    }
  }
  function productChoices(selected) {
    return option([['', 'Custom line'], ...db.products.filter(row => (!row.archived && row.currency === doc.currency) || row.id === selected)
      .map(row => [row.id, row.name + ' · ' + row.sku])], selected);
  }
  function renderItems() {
    lineContainer.innerHTML = doc.items.map((item, index) => `<fieldset class="line-item" data-index="${index}">
      <legend>Item ${index + 1}</legend><div class="line-tools">
        <button type="button" class="icon-btn" data-line="up" aria-label="Move item ${index + 1} up" ${index === 0 ? 'disabled' : ''}>↑</button>
        <button type="button" class="icon-btn" data-line="down" aria-label="Move item ${index + 1} down" ${index === doc.items.length - 1 ? 'disabled' : ''}>↓</button>
        <button type="button" class="icon-btn" data-line="copy" aria-label="Duplicate item ${index + 1}">${icon('copy')}</button>
        <button type="button" class="icon-btn" data-line="remove" aria-label="Remove item ${index + 1}" ${doc.items.length === 1 ? 'disabled' : ''}>${icon('x')}</button>
      </div><div class="line-fields">
      ${field('item_' + index + '_productId', 'Product or service', '', { options: productChoices(item.productId), wide: true, attrs: { 'data-item': 'productId' } })}
      ${field('item_' + index + '_description', 'Description', item.description, { type: 'textarea', wide: true, rows: 2, required: true, attrs: { 'data-item': 'description' } })}
      ${itemField(index, 'quantity', 'Quantity', item.quantity, { min: '.0001', step: 'any', required: 'required' })}
      ${itemField(index, 'unit', 'Unit', item.unit, {}, 'text')}
      ${itemField(index, 'price', 'Unit price', item.price, { min: 0, step: 'any', required: 'required' })}
      ${itemField(index, 'discount', 'Discount %', item.discount, { min: 0, max: 100, step: 'any' })}
      ${itemField(index, 'tax', 'Tax %', item.tax, { min: 0, max: 100, step: 'any', list: 'tax-rates' })}
      <div class="line-output"><span>Line total</span><output data-line-total></output></div></div></fieldset>`).join('') +
      `<datalist id="tax-rates">${option(db.settings.taxes.map(rate => [rate.rate, rate.name]))}</datalist>`;
  }
  function read() {
    const values = new FormData(form);
    ['number', 'date', 'due', 'po', 'currency', 'template', 'paper', 'taxMode', 'notes', 'conditions', 'instructions', 'bank', 'invoiceId', 'clientId'].forEach(key => {
      if (values.has(key)) doc[key] = String(values.get(key)).trim();
    });
    if (!isCredit) doc.client = db.clients.find(row => row.id === doc.clientId);
    doc.terms = Number(values.get('terms') ?? doc.terms);
    doc.shipping = Number(values.get('shipping'));
    doc.items = $$('[data-index]', lineContainer).map(row => {
      const value = key => $('[data-item=' + key + ']', row).value;
      const product = db.products.find(row => row.id === value('productId'));
      return { productId: value('productId'), productName: product?.name || '', description: value('description'),
        quantity: Number(value('quantity')), unit: value('unit'), price: Number(value('price')), discount: Number(value('discount')), tax: Number(value('tax')) };
    });
  }
  function refresh() {
    const total = calculate(doc);
    $('#editor-summary').innerHTML = summaryMarkup(db, doc, type, total);
    $$('[data-line-total]', lineContainer).forEach((el, index) => {
      el.value = new Intl.NumberFormat(db.settings.locale, { style: 'currency', currency: doc.currency }).format(major(total.lines[index].total, doc.currency));
    });
    if (matchMedia('(min-width: 1140px)').matches) $('#live-paper').innerHTML = paper(db, doc, type);
  }
  const updatePreview = () => { read(); refresh(); };
  const errorBox = $('#editor-error');
  function error(message) { errorBox.textContent = message; errorBox.hidden = !message; if (message) errorBox.scrollIntoView({ block: 'nearest' }); }
  function chooseOriginal(mode) {
    const invoice = originals.find(row => row.id === input('invoiceId').value);
    if (!invoice) { error('Choose an original invoice first.'); return; }
    Object.assign(doc, { invoiceId: invoice.id, clientId: invoice.clientId, client: invoice.client, business: structuredClone(invoice.business),
      currency: invoice.currency, taxMode: invoice.taxMode, items: structuredClone(invoice.items), shipping: mode === 'full' ? invoice.shipping : 0 });
    if (mode === 'partial') doc.items = doc.items.map(item => ({ ...item, quantity: Math.min(item.quantity, 1) }));
    input('currency').value = doc.currency;
    input('taxMode').value = doc.taxMode;
    input('shipping').value = doc.shipping;
    renderItems(); refresh(); error('');
  }
  if (isCredit) {
    input('invoiceId').onchange = () => chooseOriginal('full');
    $('#credit-full').onclick = () => { dirty = true; chooseOriginal('full'); };
    $('#credit-partial').onclick = () => { dirty = true; chooseOriginal('partial'); };
  } else {
    showClients(doc.clientId);
    $('#new-client').onclick = () => createClientModal(db, client => { showClients(client.id); applyClient(client); dirty = true; read(); renderItems(); refresh(); });
  }
  renderItems(); refresh();
  form.addEventListener('input', event => {
    dirty = true;
    const name = event.target.name;
    if (name === 'clientSearch') {
      const client = db.clients.find(row => (!row.archived || row.id === doc.clientId) && docName(row) === event.target.value);
      applyClient(client);
      if (client) { read(); renderItems(); }
    }
    if ((name === 'terms' || name === 'date') && input('terms') && input('date').value) {
      input('due').value = addDays(input('date').value, input('terms').value || 0);
    }
    if (name === 'currency') { read(); renderItems(); }
    updatePreview();
  });
  form.addEventListener('change', async event => {
    if (event.target.name === 'logo' && event.target.files[0]) {
      try { doc.business.logo = await safeImage(event.target.files[0]); refresh(); error(''); }
      catch (failure) { error(failure.message); event.target.value = ''; }
    }
    if (event.target.dataset.item === 'productId') {
      const row = event.target.closest('[data-index]');
      const item = db.products.find(product => product.id === event.target.value);
      if (!item || item.currency !== doc.currency) return;
      [['description', item.description || item.name], ['unit', item.unit], ['price', item.price], ['tax', item.tax]].forEach(([key, value]) => {
        $('[data-item=' + key + ']', row).value = value;
      });
      updatePreview();
      $('[data-item=description]', row).focus();
    }
  });
  function focusItem(index) { $('[data-index="' + index + '"] [data-item=description]', lineContainer)?.focus(); }
  $('#add-item').onclick = () => { read(); dirty = true; doc.items.push(blankItem()); renderItems(); refresh(); focusItem(doc.items.length - 1); };
  lineContainer.onclick = event => {
    const button = event.target.closest('[data-line]');
    if (!button) return;
    const index = Number(button.closest('[data-index]').dataset.index);
    const command = button.dataset.line;
    read(); dirty = true;
    let destination = index;
    if (command === 'copy') doc.items.splice(index + 1, 0, { ...doc.items[index] });
    if (command === 'remove') doc.items.splice(index, 1);
    if (command === 'up' || command === 'down') {
      destination = index + (command === 'up' ? -1 : 1);
      [doc.items[index], doc.items[destination]] = [doc.items[destination], doc.items[index]];
    }
    renderItems(); refresh(); focusItem(Math.min(destination, doc.items.length - 1));
  };
  $('#editor-preview').onclick = () => {
    read();
    const preview = dialog('Document preview', paper(db, doc, type));
    preview.classList.add('paper-dialog');
    preview.addEventListener('close', () => preview.classList.remove('paper-dialog'), { once: true });
  };
  matchMedia('(min-width: 1140px)').addEventListener('change', refresh);
  window.addEventListener('beforeunload', event => { if (dirty) { event.preventDefault(); event.returnValue = ''; } });
  form.onsubmit = event => {
    event.preventDefault();
    read();
    const issue = event.submitter?.value === 'issue';
    const perform = () => {
      const id = update(current => {
        const prior = current[type].find(row => row.id === doc.id);
        if (existing && prior?.state !== 'draft') throw new Error('This document is no longer an editable draft.');
        assertDocument(current, type, doc);
        if (issue && calculate(doc).total <= 0) throw new Error('The document total must be positive to issue it.');
        const fresh = { ...doc, id: doc.id || crypto.randomUUID(), state: issue ? 'issued' : 'draft',
          number: doc.number || nextNumber(current, type), updatedAt: new Date().toISOString() };
        if (prior) current[type][current[type].indexOf(prior)] = fresh;
        else current[type].push(fresh);
        return fresh.id;
      });
      dirty = false;
      transition(type, id, issue ? 'Document issued in this browser.' : 'Draft saved in this browser.');
    };
    error('');
    try {
      assertDocument(db, type, doc);
      if (issue) confirm('Issue ' + typeName + '?', 'Issuing locks the document number, line items and totals.', 'Issue document', perform);
      else perform();
    } catch (failure) { error(failure.message); }
  };
}
