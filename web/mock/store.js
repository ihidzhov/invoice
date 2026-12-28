import { sampleWorkspace } from './seed.js';
import { currencies, templates, types } from '../static/js/domain.js';

const key = 'fastinvoice.workspace.v1';
export const collections = [...Object.keys(types), 'clients', 'products', 'payments', 'expenses', 'backups'];

const string = value => typeof value === 'string';
const usableNumber = value => typeof value === 'number' && Number.isFinite(value) && value >= 0;
const day = value => string(value) && /^\d{4}-\d{2}-\d{2}$/.test(value) && Number.isFinite(Date.parse(value));
const currency = value => currencies.includes(value);
const business = value => value && string(value.name);
const money = value => Number.isSafeInteger(value) && value >= 0;
const dueDateTypes = ['quotes', 'invoices'];
const states = {
  invoices: ['draft', 'issued', 'sent', 'void'], quotes: ['draft', 'issued', 'accepted', 'rejected', 'converted'],
  receipts: ['issued'], credits: ['draft', 'issued']
};
const validItem = item => item && string(item.description) && usableNumber(item.quantity) && usableNumber(item.price)
  && usableNumber(item.tax) && item.tax <= 100 && usableNumber(item.discount) && item.discount <= 100;
function validDoc(row, type) {
  return currency(row.currency) && Array.isArray(row.items) && row.items.every(validItem)
    && business(row.business) && string(row.number) && day(row.date) && string(row.clientId)
    && states[type].includes(row.state) && (!dueDateTypes.includes(type) || day(row.due))
    && (type !== 'receipts' || (money(row.amount) && string(row.invoiceId) && string(row.paymentId)))
    && (type !== 'credits' || string(row.invoiceId));
}
function validSettings(settings) {
  if (!business(settings?.business) || !currency(settings.currency) || !templates.includes(settings.template)
    || !['A4', 'Letter'].includes(settings.paper) || !['light', 'dark', 'system'].includes(settings.theme)
    || !['medium', 'short', 'iso'].includes(settings.dateFormat) || !usableNumber(settings.terms)
    || !string(settings.numberFormat) || !settings.numberFormat.includes('{number}') || !settings.mcp
    || !Array.isArray(settings.methods) || !settings.methods.every(string) || !Array.isArray(settings.taxes)
    || !settings.taxes.every(rate => rate && string(rate.name) && usableNumber(rate.rate) && rate.rate <= 100)) return false;
  try {
    new Intl.DateTimeFormat(settings.locale, { timeZone: settings.timezone });
  } catch { return false; }
  return Object.keys(types).every(type => {
    const sequence = settings.sequences?.[type];
    return sequence && string(sequence.prefix) && Number.isSafeInteger(sequence.next) && sequence.next > 0;
  });
}
function validWorkspace(value, snapshot) {
  if (value?.version !== 1 || !validSettings(value.settings)) return false;
  for (const name of collections) {
    const rows = value[name];
    if (!Array.isArray(rows) || !rows.every(row => row && string(row.id) && row.id)) return false;
    if (new Set(rows.map(row => row.id)).size !== rows.length) return false;
  }
  const lookup = name => new Set(value[name].map(row => row.id));
  const invoices = lookup('invoices'), clients = lookup('clients'), payments = lookup('payments');
  return Object.keys(types).every(type => value[type].every(row => validDoc(row, type) && clients.has(row.clientId)))
    && value.receipts.every(row => invoices.has(row.invoiceId) && payments.has(row.paymentId))
    && value.credits.every(row => invoices.has(row.invoiceId))
    && value.clients.every(row => string(row.name) && string(row.email) && currency(row.currency))
    && value.products.every(row => string(row.name) && string(row.sku) && string(row.unit) && currency(row.currency)
      && usableNumber(row.price) && usableNumber(row.tax))
    && value.payments.every(row => invoices.has(row.invoiceId) && clients.has(row.clientId) && currency(row.currency)
      && day(row.date) && money(row.amount) && string(row.method))
    && value.expenses.every(row => string(row.vendor) && string(row.category) && currency(row.currency) && day(row.date)
      && money(row.amount) && money(row.tax) && row.tax <= row.amount)
    && (snapshot ? value.backups.length === 0 : value.backups.length <= 3 && value.backups.every(row =>
      string(row.created) && Number.isFinite(Date.parse(row.created)) && validWorkspace(row.snapshot, true)));
}
export function validateWorkspace(value) {
  if (!validWorkspace(value, false)) throw new Error('Choose a valid FastInvoice workspace JSON file.');
  return value;
}
export function load() {
  const saved = localStorage.getItem(key);
  return saved ? validateWorkspace(JSON.parse(saved)) : sampleWorkspace();
}
export function save(db) {
  validateWorkspace(db);
  localStorage.setItem(key, JSON.stringify(db));
}
export function update(change) {
  const current = load();
  const result = change(current);
  save(current);
  return result;
}
export function emptyWorkspace(db) {
  const copy = structuredClone(db);
  for (const name of collections) copy[name] = [];
  copy.settings.demo = false;
  for (const sequence of Object.values(copy.settings.sequences)) sequence.next = 1;
  return copy;
}
