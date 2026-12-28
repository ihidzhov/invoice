import { sampleWorkspace } from './seed.js';
import { currencies, types } from '../static/js/domain.js';
const key = 'fastinvoice.workspace.v1';
export const collections = [...Object.keys(types), 'clients', 'products', 'payments', 'expenses', 'backups'];

export function validateWorkspace(value) {
  const valid = value?.version === 1 && collections.every(name => Array.isArray(value[name])
    && value[name].every(row => row && typeof row === 'object' && typeof row.id === 'string'))
    && value.settings?.business && currencies.includes(value.settings.currency)
    && value.settings.sequences && value.settings.mcp && Array.isArray(value.settings.methods) && Array.isArray(value.settings.taxes)
    && Object.keys(types).every(type => value.settings.sequences[type] && typeof value.settings.sequences[type].prefix === 'string'
      && Number.isSafeInteger(value.settings.sequences[type].next) && value[type].every(doc =>
        currencies.includes(doc.currency) && Array.isArray(doc.items) && typeof doc.number === 'string'))
    && ['payments', 'expenses', 'products'].every(type => value[type].every(row => currencies.includes(row.currency)));
  if (!valid) throw new Error('Choose a valid FastInvoice workspace JSON file.');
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
