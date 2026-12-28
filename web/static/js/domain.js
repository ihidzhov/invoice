export const currencies = ['USD', 'EUR', 'GBP', 'CAD', 'AUD', 'CHF', 'JPY'];
export const templates = ['Classic', 'Modern', 'Minimal', 'Corporate', 'Compact'];
export const types = { invoices: 'Invoice', quotes: 'Quote', receipts: 'Receipt', credits: 'Credit note' };
let businessTimezone;
export function setBusinessTimezone(value) {
  businessTimezone = value;
}
export const today = () => new Intl.DateTimeFormat('sv-SE', {
  timeZone: businessTimezone, year: 'numeric', month: '2-digit', day: '2-digit'
}).format(new Date());
export function addDays(date, days) {
  const result = new Date(date + 'T12:00:00Z');
  result.setUTCDate(result.getUTCDate() + Number(days));
  return result.toISOString().slice(0, 10);
}
export const precision = currency => new Intl.NumberFormat('en', { style: 'currency', currency }).resolvedOptions().maximumFractionDigits;
export function minor(value, currency) {
  const scale = 10 ** precision(currency);
  const number = Number(value);
  const rounded = Math.round((Math.abs(number) + Math.abs(number) * Number.EPSILON) * scale);
  return number < 0 ? -rounded : rounded;
}
export const major = (value, currency) => value / 10 ** precision(currency);
export function calculate(doc) {
  const currency = doc.currency;
  const lines = doc.items.map(item => {
    const gross = minor(Number(item.quantity) * Number(item.price), currency);
    const discount = Math.round(gross * Number(item.discount || 0) / 100);
    const net = gross - discount;
    const rate = Number(item.tax || 0);
    const inclusive = doc.taxMode === 'inclusive';
    const tax = Math.round(inclusive ? net * rate / (100 + rate) : net * rate / 100);
    return { gross, discount, tax, taxable: inclusive ? net - tax : net, total: inclusive ? net : net + tax, rate };
  });
  const sum = key => lines.reduce((amount, line) => amount + line[key], 0);
  const shipping = minor(doc.shipping || 0, currency);
  const taxes = Object.groupBy(lines.filter(line => line.rate), line => line.rate);
  return { lines, subtotal: sum('gross'), discount: sum('discount'), tax: sum('tax'), shipping,
    total: sum('total') + shipping, taxes: Object.fromEntries(Object.entries(taxes).map(([rate, group]) =>
      [rate, group.reduce((amount, line) => amount + line.tax, 0)])) };
}
export const paid = (db, doc) => db.payments.filter(payment => payment.invoiceId === doc.id)
  .reduce((sum, payment) => sum + payment.amount, 0);
export const credited = (db, doc) => db.credits.filter(credit => credit.invoiceId === doc.id && credit.state === 'issued')
  .reduce((sum, credit) => sum + calculate(credit).total, 0);
export const balance = (db, doc) => doc.state === 'void' ? 0 : Math.max(0, calculate(doc).total - paid(db, doc) - credited(db, doc));
export const posted = doc => ['issued', 'sent'].includes(doc.state);
export function status(db, doc, type = 'invoices') {
  if (type !== 'invoices' || !posted(doc)) return doc.state;
  if (!balance(db, doc)) return 'paid';
  if (doc.due < today()) return 'overdue';
  if (paid(db, doc) > 0) return 'partial';
  return doc.state;
}
export const clientName = client => client?.company || client?.name || 'Unknown client';
export const blankItem = () => ({ productId: '', description: '', quantity: 1, unit: 'item', price: 0, discount: 0, tax: 0 });
export function newDoc(db, type, extras = {}) {
  const settings = db.settings;
  const date = today();
  return { number: '', state: 'draft', clientId: '', date, due: addDays(date, settings.terms), terms: settings.terms,
    currency: settings.currency, template: settings.template, paper: settings.paper, taxMode: settings.taxMode,
    business: structuredClone(settings.business), items: [blankItem()], shipping: 0, po: '', notes: settings.notes,
    conditions: settings.conditions, instructions: settings.instructions, bank: settings.bank, ...extras };
}
export function nextNumber(db, type) {
  const sequence = db.settings.sequences[type];
  let number;
  do {
    number = db.settings.numberFormat.replaceAll('{prefix}', sequence.prefix)
      .replaceAll('{number}', String(sequence.next++).padStart(4, '0')).replaceAll('{year}', today().slice(0, 4));
  } while (db[type].some(doc => doc.number === number));
  return number;
}
