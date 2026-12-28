import { addDays, today, calculate } from '../static/js/domain.js';

export function sampleWorkspace() {
  const business = { name: 'Northstar Studio', email: 'accounts@northstar.example', phone: '+1 415 555 0142',
    address: '180 Montgomery Street\nSan Francisco, CA 94104\nUnited States', taxId: '', website: '', logo: '' };
  const names = ['Meridian Creative', 'Oak & Field Co.', 'Atlas Design Studio', 'Pacific Supply Co.', 'Harbor Collective',
    'Sable Architecture', 'Aster Coffee Roasters', 'Daybreak Press', 'Linden Works', 'Avenue Editions', 'Fieldwork Labs',
    'Brightwater Agency', 'Maple House', 'Juniper Market', 'Common Ground', 'Elmwood Interiors', 'Cedarline Studio',
    'Copper Finch', 'Olive & Stone', 'Gridline Systems', 'Fernwood Books', 'Horizon Consulting', 'Bluebird Goods',
    'Pinecrest Media', 'Westward Paper'];
  const clients = names.map((company, index) => ({ id: 'C' + (index + 1), type: 'company', name: ['Avery', 'Jordan', 'Morgan', 'Cameron', 'Sam'][index % 5] + ' ' + ['Reed', 'Shaw', 'Wells'][index % 3],
    company, email: 'accounts@' + company.toLowerCase().replace(/[^a-z]/g, '') + '.example',
    billingAddress: (120 + index * 6) + ' Market Street\nSan Francisco, CA 94103', shippingAddress: '', country: 'United States',
    terms: index % 4 === 3 ? 15 : 30, currency: index > 19 ? 'EUR' : 'USD', phone: '', website: '', taxId: '', vat: '', notes: '', archived: false }));
  const offerings = ['Brand strategy', 'Design consultation', 'Visual identity', 'Editorial layout', 'Web design', 'UX research',
    'Content strategy', 'Accessibility review', 'Creative direction', 'Design retainer', 'Brand guidelines', 'Icon collection',
    'Presentation template', 'Print artwork', 'Digital toolkit', 'Social pack', 'Photography license', 'Illustration set',
    'Typography guide', 'Marketing assets'];
  const products = offerings.map((name, index) => ({ id: 'P' + (index + 1), name, sku: 'NS-' + (100 + index),
    description: name + ' for an agreed project scope.', type: index < 10 ? 'service' : 'product', unit: index < 3 ? 'hour' : 'item',
    price: [125, 180, 240, 460, 750, 520, 390, 650, 860, 1100, 300, 240, 225, 160, 275, 290, 420, 190, 130, 300][index],
    currency: index > 16 ? 'EUR' : 'USD', tax: index % 5 === 4 ? 8.25 : 0, archived: false }));
  const base = (index, date) => {
    const client = clients[index % clients.length];
    const product = products[index % 16];
    return { clientId: client.id, client, business, currency: client.currency, date, template: 'Modern', paper: 'A4',
      taxMode: 'exclusive', terms: client.terms, shipping: 0, po: '', notes: 'Thank you for your business.',
      conditions: '', instructions: 'Please include the document number with your payment.', bank: '',
      items: [{ productId: product.currency === client.currency ? product.id : '', description: product.name, quantity: 2 + index % 6,
        unit: product.unit, price: product.price, discount: index % 7 === 0 ? 5 : 0, tax: product.tax }] };
  };
  const invoices = Array.from({ length: 50 }, (_, index) => {
    const date = addDays(today(), -2 - index * 3);
    return { ...base(index, date), id: 'I' + (150 - index), number: 'INV-' + String(150 - index).padStart(4, '0'),
      due: addDays(date, index === 1 ? 0 : 30), state: index % 12 === 3 ? 'draft' : index === 37 ? 'void' : index % 3 === 0 ? 'issued' : 'sent' };
  });
  const payments = invoices.filter((doc, index) => doc.state !== 'draft' && doc.state !== 'void' && (index % 8 < 6))
    .slice(0, 30).map((doc, index) => ({ id: 'PAY' + (index + 1), invoiceId: doc.id, clientId: doc.clientId, currency: doc.currency,
      amount: Math.round(calculate(doc).total * (index % 5 === 2 ? .4 : 1)),
      date: addDays(doc.date, Math.min(7, index + 1)), method: index % 3 === 0 ? 'Card' : 'Bank transfer', reference: 'TRX-' + (8301 + index), notes: '' }));
  const quotes = Array.from({ length: 15 }, (_, index) => {
    const date = addDays(today(), -index * 4);
    return { ...base(index + 3, date), id: 'Q' + (index + 1), number: 'QUO-' + String(15 - index).padStart(4, '0'),
      due: addDays(date, 30), state: ['draft', 'issued', 'accepted', 'rejected'][index % 4] };
  });
  const receipts = payments.slice(0, 5).map((payment, index) => {
    const invoice = invoices.find(doc => doc.id === payment.invoiceId);
    return { ...invoice, id: 'R' + (index + 1), number: 'REC-000' + (index + 1), state: 'issued', date: payment.date,
      paymentId: payment.id, invoiceId: invoice.id, shipping: 0, items: [], amount: payment.amount };
  });
  const credits = [7, 14, 31].map((index, count) => {
    const invoice = invoices[index];
    return { ...invoice, id: 'CN' + (count + 1), number: 'CN-000' + (count + 1), invoiceId: invoice.id,
      state: count === 2 ? 'draft' : 'issued', date: addDays(invoice.date, 7), shipping: 0,
      notes: 'Adjustment for a reduction in project scope.', items: invoice.items.map(item => ({ ...item, quantity: 1 })) };
  });
  const expenses = Array.from({ length: 20 }, (_, index) => ({ id: 'E' + (index + 1),
    category: ['Software', 'Office', 'Travel', 'Contractors', 'Marketing'][index % 5],
    vendor: ['Studio Tools', 'Market Street Supply', 'Regional Transit', 'Common Type', 'Publish Works'][index % 5],
    date: addDays(today(), -index * 5 - 1), amount: 3500 + index * 2144, tax: index % 3 === 1 ? 425 : 0,
    currency: index % 6 === 5 ? 'EUR' : 'USD', notes: '' }));
  return { version: 1, clients, products, invoices, quotes, receipts, credits, payments, expenses, backups: [],
    settings: { business, currency: 'USD', template: 'Modern', paper: 'A4', theme: 'light', locale: 'en-US', dateFormat: 'medium',
      timezone: Intl.DateTimeFormat().resolvedOptions().timeZone, accent: '#2065df', documentAccent: '#174d9b',
      taxMode: 'exclusive', taxes: [{ name: 'Sales tax', rate: 8.25 }], methods: ['Bank transfer', 'Card', 'Cash', 'Check'],
      terms: 30, notes: 'Thank you for your business.', conditions: '', instructions: 'Please include the document number with your payment.',
      bank: '', numberFormat: '{prefix}-{number}', sequences: { invoices: { prefix: 'INV', next: 151 }, quotes: { prefix: 'QUO', next: 16 },
        receipts: { prefix: 'REC', next: 6 }, credits: { prefix: 'CN', next: 4 } }, backupFrequency: 'manual',
      mcp: { enabled: false, read: true, write: false, confirm: true }, setup: false, demo: true } };
}
