import { clientName, currencies, templates } from './domain.js';

export const $ = (selector, root = document) => root.querySelector(selector);
export const $$ = (selector, root = document) => [...root.querySelectorAll(selector)];
export const esc = value => String(value ?? '').replace(/[&<>"']/g, char => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[char]);
export const url = (page, params = {}) => page + '.html' + (Object.keys(params).length ? '?' + new URLSearchParams(params) : '');
const iconBase = new URL('../vendor/tabler/icons/', import.meta.url);
export const icon = name => `<span class="ti" style="--icon:url('${esc(new URL(name + '.svg', iconBase).href)}')" aria-hidden="true"></span>`;
export const link = (text, href, style = 'outline-secondary', symbol = '') =>
  `<a class="btn btn-${style}" href="${esc(href)}">${symbol ? icon(symbol) : ''}${esc(text)}</a>`;
export const action = (text, id, style = 'outline-secondary', symbol = '') =>
  `<button class="btn btn-${style}" type="button" id="${id}">${symbol ? icon(symbol) : ''}${esc(text)}</button>`;
export const heading = (name, description, actions = '', back = '') =>
  `<div class="page-heading"><div>${back}<h1>${esc(name)}</h1>${description ? '<p>' + esc(description) + '</p>' : ''}</div><div class="page-actions">${actions}</div></div>`;
export const panel = (title, body, extra = '', subtitle = '') =>
  `<section class="card"><div class="card-header panel-header"><div><h2 class="card-title">${esc(title)}</h2>${subtitle ? '<div class="text-secondary small mt-1">' + esc(subtitle) + '</div>' : ''}</div>${extra}</div>${body}</section>`;
export const option = (choices, chosen) => choices.map(choice => {
  const [value, label] = Array.isArray(choice) ? choice : [choice, choice];
  return `<option value="${esc(value)}"${String(value) === String(chosen) ? ' selected' : ''}>${esc(label)}</option>`;
}).join('');
export const currencyOptions = chosen => option(currencies, chosen);
export const templateOptions = chosen => option(templates, chosen);
export const clientOptions = (db, selected) => option(db.clients.filter(c => !c.archived || c.id === selected)
  .sort((a, b) => clientName(a).localeCompare(clientName(b))).map(c => [c.id, clientName(c)]), selected);

let preferences = {};
export function setPreferences(value) { preferences = value; }
export function money(value, currency) {
  return new Intl.NumberFormat(preferences.locale || 'en-US', { style: 'currency', currency, currencyDisplay: 'symbol' }).format(value);
}
export function date(value) {
  if (!value) return '—';
  if (preferences.dateFormat === 'iso') return value;
  return new Intl.DateTimeFormat(preferences.locale || 'en-US', { dateStyle: preferences.dateFormat || 'medium', timeZone: 'UTC' })
    .format(new Date(value + 'T12:00:00Z'));
}
export function field(name, label, value = '', opts = {}) {
  const id = opts.id || name;
  const attributes = Object.entries(opts.attrs || {}).map(([key, val]) => ` ${key}="${esc(val)}"`).join('');
  const common = `id="${id}" name="${name}"${opts.required ? ' required' : ''}${attributes}`;
  let input;
  if (opts.options !== undefined) input = `<select class="form-select" ${common}>${opts.options}</select>`;
  else if (opts.type === 'textarea') input = `<textarea class="form-control" rows="${opts.rows || 3}" ${common}>${esc(value)}</textarea>`;
  else input = `<input class="form-control" type="${opts.type || 'text'}" ${common} value="${esc(value)}">`;
  return `<div class="field ${opts.wide ? 'span-full' : ''}"><label class="form-label" for="${id}">${esc(label)}</label>${input}${opts.help ? '<div class="form-hint">' + esc(opts.help) + '</div>' : ''}</div>`;
}
export const checkbox = (name, label, checked) => `<label class="form-check"><input class="form-check-input" type="checkbox" name="${name}" ${checked ? 'checked' : ''}><span class="form-check-label">${esc(label)}</span></label>`;
const states = { draft: ['Draft', 'neutral'], issued: ['Issued', 'blue'], sent: ['Sent', 'blue'], paid: ['Paid', 'green'],
  overdue: ['Overdue', 'red'], partial: ['Partially paid', 'amber'], void: ['Void', 'neutral'], accepted: ['Accepted', 'green'],
  rejected: ['Rejected', 'red'], converted: ['Converted', 'blue'], active: ['Active', 'green'], archived: ['Archived', 'neutral'] };
export const statusLabel = key => states[key]?.[0] || key;
export const badge = key => `<span class="status status-${states[key]?.[1] || 'neutral'}">${esc(statusLabel(key))}</span>`;
export function empty(title, description = '', next = '') {
  return `<div class="empty-state">${icon('file-description')}<h3>${esc(title)}</h3><p>${esc(description)}</p>${next}</div>`;
}
export function detailGrid(entries) {
  return '<dl class="detail-grid">' + entries.map(([label, value]) =>
    `<div><dt>${esc(label)}</dt><dd>${value || '—'}</dd></div>`).join('') + '</dl>';
}
export function toast(message, error = false) {
  const div = document.createElement('div');
  div.className = 'local-toast' + (error ? ' error' : '');
  div.textContent = message;
  $('#toast-stack').append(div);
  setTimeout(() => div.remove(), 4800);
}
export function dialog(title, body, submitText = '', onSubmit, destructive = false) {
  const modal = $('#dialog');
  modal.innerHTML = `<form><div class="dialog-head"><h2 id="dialog-title">${esc(title)}</h2>
    <button type="button" class="icon-btn" aria-label="Close dialog">${icon('x')}</button></div>
    <div class="dialog-body">${body}</div><div class="dialog-foot"><button type="button" class="btn btn-outline-secondary" data-close>${submitText ? 'Cancel' : 'Close'}</button>
    ${submitText ? '<button class="btn btn-' + (destructive ? 'danger' : 'primary') + '" type="submit">' + esc(submitText) + '</button>' : ''}</div>
    <p class="alert alert-danger mx-3" role="alert" hidden></p></form>`;
  $$('button[type=button]:is(.icon-btn,[data-close])', modal).forEach(button => button.onclick = () => modal.close());
  $('form', modal).onsubmit = async event => {
    event.preventDefault();
    try { if (onSubmit) await onSubmit(new FormData(event.currentTarget)); modal.close(); }
    catch (error) { const alert = $('[role=alert]', modal); alert.textContent = error.message; alert.hidden = false; }
  };
  if (!modal.open) modal.showModal();
  return modal;
}
export function confirm(title, message, label, callback, destructive = false) {
  return dialog(title, `<p class="mb-0">${esc(message)}</p>`, label, callback, destructive);
}
export function download(name, body, mime) {
  const object = URL.createObjectURL(new Blob([body], { type: mime }));
  const anchor = Object.assign(document.createElement('a'), { href: object, download: name });
  anchor.click();
  setTimeout(() => URL.revokeObjectURL(object), 5000);
}
export function csv(name, headers, rows) {
  const encode = value => {
    const string = String(value ?? '');
    const safe = typeof value === 'string' && /^[\s]*[=+@\-\t\r]/.test(string) ? "'" + string : string;
    return '"' + safe.replaceAll('"', '""') + '"';
  };
  download(name + '.csv', [headers, ...rows].map(row => row.map(encode).join(',')).join('\r\n'), 'text/csv;charset=utf-8');
}

export function recordsTable(host, config) {
  const { columns, rows, filter, search, csvName, selectable, selectActions = () => '', extras = '', description } = config;
  const params = new URLSearchParams(location.search);
  let page = 1;
  let sort = config.sort || '';
  let direction = config.direction || 'desc';
  const selected = new Set();
  const size = 10;
  host.innerHTML = `<section class="card records"><div class="records-filters">
    <label class="table-search">${icon('search')}<input class="form-control" type="search" name="q" aria-label="Search records" placeholder="${esc(config.placeholder || 'Search records…')}" value="${esc(params.get('q') || '')}"></label>
    ${extras}<div class="records-actions">${csvName ? action('Export CSV', 'export-csv', 'outline-secondary', 'download') : ''}</div></div>
    <div class="bulk-bar" hidden></div><div class="table-responsive" tabindex="0" role="region" aria-label="${esc(config.label)} table"></div><div class="records-footer"></div></section>`;
  $$('select, input[type=date]', host).forEach(el => { if (params.has(el.name)) el.value = params.get(el.name); });
  const controlValues = () => Object.fromEntries($$('.records-filters input, .records-filters select', host).map(el => [el.name, el.value]));
  let visible = [];
  function render() {
    const controls = controlValues();
    const query = controls.q.toLowerCase().trim();
    visible = rows.filter(row => (!query || search(row).toLowerCase().includes(query)) && (!filter || filter(row, controls)));
    const criterion = columns.find(column => column.key === sort);
    if (criterion) visible.sort((a, b) => {
      const first = criterion.value(a);
      const second = criterion.value(b);
      return (direction === 'asc' ? 1 : -1) * (typeof first === 'number' ? first - second : String(first).localeCompare(String(second), undefined, { numeric: true }));
    });
    const pages = Math.max(1, Math.ceil(visible.length / size));
    page = Math.min(page, pages);
    const start = (page - 1) * size;
    const displayed = visible.slice(start, start + size);
    const table = $('.table-responsive', host);
    const headers = columns.map(col => `<th scope="col" ${col.key === sort ? 'aria-sort="' + (direction === 'asc' ? 'ascending' : 'descending') + '"' : ''}
      class="${col.numeric ? 'text-end' : ''}">${col.key ? '<button class="sort-button" data-sort="' + col.key + '">' + esc(col.label) + (col.key === sort ? (direction === 'asc' ? ' ↑' : ' ↓') : '') + '</button>' : esc(col.label)}</th>`).join('');
    table.innerHTML = displayed.length ? `<table class="table table-vcenter"><thead><tr>${selectable ? '<th scope="col"><input type="checkbox" class="form-check-input" data-select-page aria-label="Select this page"></th>' : ''}${headers}</tr></thead><tbody>
      ${displayed.map(row => '<tr>' + (selectable ? `<td><input class="form-check-input" type="checkbox" data-row="${esc(row.id)}" aria-label="Select ${esc(row.number || row.id)}" ${selected.has(row.id) ? 'checked' : ''}></td>` : '') +
        columns.map(col => `<td class="${col.numeric ? 'numeric text-end' : ''}">${col.render ? col.render(row) : esc(col.value(row))}</td>`).join('') + '</tr>').join('')}</tbody></table>` :
      empty(rows.length ? 'No matching records' : 'No records yet', rows.length ? 'Adjust your search or filters to see more results.' : description);
    const bulk = $('.bulk-bar', host);
    bulk.hidden = !selected.size;
    bulk.innerHTML = selected.size ? `<strong>${selected.size} selected</strong> ${selectActions(selected)} ${action('Clear selection', 'clear-selection')}` : '';
    $('#clear-selection', bulk)?.addEventListener('click', () => { selected.clear(); render(); });
    const selectPage = $('[data-select-page]', host);
    if (selectPage) {
      selectPage.checked = displayed.every(row => selected.has(row.id));
      selectPage.indeterminate = !selectPage.checked && displayed.some(row => selected.has(row.id));
      selectPage.onchange = () => {
        displayed.forEach(row => selectPage.checked ? selected.add(row.id) : selected.delete(row.id));
        render();
        $('[data-select-page]', host)?.focus();
      };
    }
    const footer = $('.records-footer', host);
    footer.innerHTML = `<span>${visible.length ? (start + 1) + '–' + (start + displayed.length) + ' of ' + visible.length : '0'} records</span>
      <div class="pagination-controls"><button class="icon-btn" data-page-step="-1" aria-label="Previous page" ${page === 1 ? 'disabled' : ''}>${icon('chevron-left')}</button>
      <span>Page ${page} of ${pages}</span><button class="icon-btn" data-page-step="1" aria-label="Next page" ${page === pages ? 'disabled' : ''}>${icon('chevron-right')}</button></div>`;
  }
  $('.records-filters', host).oninput = () => { page = 1; selected.clear(); render(); };
  host.addEventListener('click', event => {
    const sortButton = event.target.closest('[data-sort]');
    const pageButton = event.target.closest('[data-page-step]');
    if (sortButton) {
      const key = sortButton.dataset.sort;
      direction = key === sort && direction === 'asc' ? 'desc' : 'asc';
      sort = key; page = 1; render();
      $([ '[data-sort="', key, '"]' ].join(''), host)?.focus();
    }
    if (pageButton) { page += Number(pageButton.dataset.pageStep); render(); $('.table-responsive', host).focus(); }
  });
  host.addEventListener('change', event => {
    if (!event.target.dataset.row) return;
    const id = event.target.dataset.row;
    if (event.target.checked) selected.add(id);
    else selected.delete(id);
    render();
    $$('[data-row]', host).find(input => input.dataset.row === id)?.focus();
  });
  $('#export-csv', host)?.addEventListener('click', () => {
    const cols = columns.filter(col => col.key || col.csv);
    csv(csvName, cols.map(col => col.label), (selected.size ? visible.filter(row => selected.has(row.id)) : visible)
      .map(row => cols.map(col => (col.csv || col.value)(row))));
  });
  render();
}
