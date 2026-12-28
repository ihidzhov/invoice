import { $, $$, dialog, request, toast } from './ui.js';

// The server calculates every number and renders the page. This module edits
// the form and asks for a fresh preview after each change.
const form = $('#document-editor');
const lines = $('#line-items');
const livePaper = $('#live-paper');
const errorBox = $('#editor-error');
const data = JSON.parse($('#editor-data').textContent);
const input = name => form.elements.namedItem(name);
const isCredit = Boolean(input('invoiceId'));
let pending, timer;

function error(message) {
  errorBox.textContent = message;
  errorBox.hidden = !message;
  if (message) errorBox.scrollIntoView({ block: 'nearest' });
}
function body() {
  const values = new FormData(form);
  values.delete('logo');
  // Disabled fields of a credit note still take part in the preview.
  for (const name of ['currency', 'taxMode']) if (!values.has(name)) values.set(name, input(name).value);
  if (input('taxExempt').checked) values.set('taxExempt', 'on');
  return values;
}
async function refresh() {
  clearTimeout(timer);
  pending?.abort();
  pending = new AbortController();
  try {
    const result = await (await request(form.dataset.live, { method: 'POST', body: body(), signal: pending.signal })).json();
    $('#editor-summary').innerHTML = result.summary;
    livePaper.innerHTML = result.paper;
    $$('[data-line-total]', lines).forEach((output, index) => { output.value = result.lines[index] ?? ''; });
    return true;
  } catch (failure) {
    if (failure.name !== 'AbortError') toast(failure.message, true);
    return false;
  }
}
const schedule = () => { clearTimeout(timer); timer = setTimeout(refresh, 160); };
const changed = () => { form.dispatchEvent(new Event('input')); schedule(); };

function renumber() {
  const rows = $$('.line-item', lines);
  rows.forEach((row, index) => {
    row.dataset.index = index;
    $('legend', row).textContent = 'Item ' + (index + 1);
    $$('[name], [id], [for]', row).forEach(element => {
      for (const attribute of ['name', 'id', 'for']) {
        const value = element.getAttribute(attribute);
        if (value) element.setAttribute(attribute, value.replace(/^item_[^_]+(?:__)?_(?=[a-zA-Z]+$)/, `item_${index}_`));
      }
    });
    $$('[aria-label]', row).forEach(element => element.setAttribute('aria-label', element.getAttribute('aria-label').replace(/item \S+/, 'item ' + (index + 1))));
    $('[data-line=up]', row).disabled = index === 0;
    $('[data-line=down]', row).disabled = index === rows.length - 1;
    $('[data-line=remove]', row).disabled = rows.length === 1;
  });
}
const focusItem = index => $$('.line-item', lines)[index] && $('[data-item=description]', $$('.line-item', lines)[index]).focus();
const blank = () => $('#line-template').content.firstElementChild.cloneNode(true);

// Only catalog items in the document currency can be added; a selected one stays.
function showProducts(row) {
  const select = $('[data-item=productId]', row);
  const current = select.selectedOptions[0];
  const options = [new Option('Custom line', '')];
  for (const product of data.products) if (product.currency === input('currency').value) options.push(new Option(product.label, product.id));
  if (current?.value && !options.some(option => option.value === current.value)) options.push(new Option(current.text, current.value));
  const value = select.value;
  select.replaceChildren(...options);
  select.value = value;
}
const showAllProducts = () => $$('.line-item', lines).forEach(showProducts);

function addDays(value, days) {
  const date = new Date(value + 'T12:00:00Z');
  if (Number.isNaN(date.getTime())) return '';
  date.setUTCDate(date.getUTCDate() + Number(days || 0));
  return date.toISOString().slice(0, 10);
}
const terms = () => input('termsPreset').value === 'custom' ? input('terms').value : input('termsPreset').value;
function setTerms(days) {
  const preset = input('termsPreset');
  preset.value = [...preset.options].some(option => option.value === String(days)) ? days : 'custom';
  input('terms').value = days;
  preset.dispatchEvent(new Event('terms'));
}
function addChoice(select, value) {
  if (![...select.options].some(option => option.value === value)) select.add(new Option(value.replace('|', ' ') + '%', value));
  select.value = value;
}
function followTerms() {
  if (input('terms') && input('date').value) input('due').value = addDays(input('date').value, terms());
}
function applyClient(client) {
  input('clientId').value = client?.id || '';
  if (!client || data.existing) return;
  input('currency').value = client.currency;
  if (input('terms')) { setTerms(client.terms); followTerms(); }
  input('taxExempt').checked = client.exempt;
  showAllProducts();
}

form.addEventListener('input', event => {
  const name = event.target.name;
  if (!name) return;
  if (name === 'clientSearch') applyClient(data.clients.find(client => client.label === event.target.value));
  if (name === 'terms' || name === 'termsPreset' || name === 'date') followTerms();
  if (name === 'currency') showAllProducts();
  if (name !== 'logo') schedule();
});
form.addEventListener('change', async event => {
  const target = event.target;
  if (target.name === 'logo' && target.files[0]) {
    try {
      if (target.files[0].size > 400000) throw new Error('Choose a PNG, JPEG or WebP logo up to 400 KB.');
      const upload = new FormData();
      upload.set('logo', target.files[0]);
      input('logoId').value = (await (await request('/logos', { method: 'POST', body: upload })).json()).id;
      error('');
      refresh();
    } catch (failure) { error(failure.message); }
    target.value = '';
  }
  if (target.dataset.item === 'productId') {
    const product = data.products.find(item => item.id === target.value);
    if (!product || product.currency !== input('currency').value) return;
    const row = target.closest('.line-item');
    for (const key of ['description', 'unit', 'price', 'tax']) $(`[data-item=${key}]`, row).value = product[key];
    addChoice($('[data-item=taxName]', row), product.taxName);
    schedule();
    $('[data-item=description]', row).focus();
  }
});
$('#add-item').onclick = () => {
  const row = blank();
  lines.append(row);
  showProducts(row);
  renumber();
  changed();
  focusItem(lines.children.length - 1);
};
lines.onclick = event => {
  const button = event.target.closest('[data-line]');
  if (!button) return;
  const row = button.closest('.line-item');
  let target = row;
  switch (button.dataset.line) {
    case 'copy':
      target = row.cloneNode(true);
      $$('select', row).forEach((select, index) => { $$('select', target)[index].value = select.value; });
      $('textarea', target).value = $('textarea', row).value;
      $$('input', row).forEach((control, index) => { $$('input', target)[index].value = control.value; });
      row.after(target);
      break;
    case 'remove': target = row.nextElementSibling || row.previousElementSibling; row.remove(); break;
    case 'up': row.previousElementSibling.before(row); break;
    case 'down': row.nextElementSibling.after(row); break;
  }
  renumber();
  changed();
  focusItem([...lines.children].indexOf(target));
};

$('#editor-preview').onclick = async () => {
  if (!await refresh()) return;
  const preview = dialog('Document preview', livePaper.innerHTML);
  preview.classList.add('paper-dialog');
  preview.addEventListener('close', () => preview.classList.remove('paper-dialog'), { once: true });
};
$('#new-client')?.addEventListener('click', () => {
  dialog('Create client', $('#client-form').innerHTML, 'Create client', async values => {
    const client = await (await request('/clients', { method: 'POST', body: values })).json();
    data.clients.push(client);
    $('#client-options').append(new Option('', client.label));
    input('clientSearch').value = client.label;
    applyClient(client);
    changed();
  });
});
if (isCredit) {
  const choose = async mode => {
    const invoice = input('invoiceId').value;
    if (!invoice) { error('Choose an original invoice first.'); return; }
    try {
      const result = await (await request('/credit-notes/lines?' + new URLSearchParams({ invoice, mode }))).json();
      lines.innerHTML = result.lines;
      input('currency').value = result.currency;
      input('taxMode').value = result.taxMode;
      input('taxExempt').checked = result.taxExempt;
      input('shipping').value = result.shipping;
      addChoice(input('shippingTax'), result.shippingTax);
      error('');
      changed();
    } catch (failure) { error(failure.message); }
  };
  input('invoiceId').addEventListener('change', () => choose('full'));
  $('#credit-full').onclick = () => choose('full');
  $('#credit-partial').onclick = () => choose('partial');
}
if (!errorBox.hidden) errorBox.scrollIntoView({ block: 'nearest' });
