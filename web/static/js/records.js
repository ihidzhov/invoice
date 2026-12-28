import { $, $$, esc, request, toast } from './ui.js';

// Lists work as plain GET forms. This module loads results in place and keeps
// the selection, which exists only in the browser.
const form = $('#records-form');
const table = $('.table-responsive', form);
const bulk = $('.bulk-bar', form);
const exportLink = $('#export-csv');
const selected = new Set();
let pending, timer;

function showSelection() {
  const boxes = $$('[data-row]', table);
  boxes.forEach(box => { box.checked = selected.has(box.dataset.row); });
  const page = $('[data-select-page]', table);
  if (page) {
    page.checked = boxes.length > 0 && boxes.every(box => box.checked);
    page.indeterminate = !page.checked && boxes.some(box => box.checked);
  }
  bulk.hidden = !selected.size;
  bulk.innerHTML = selected.size ? `<strong>${esc(selected.size)} selected</strong> <button type="button" class="btn btn-outline-secondary" id="clear-selection">Clear selection</button>` : '';
  const url = new URL(exportLink.href);
  url.searchParams.delete('ids');
  if (selected.size) url.searchParams.set('ids', [...selected].join(','));
  exportLink.href = url;
}
async function load(submitter) {
  clearTimeout(timer);
  pending?.abort();
  pending = new AbortController();
  const params = new URLSearchParams([...new FormData(form, submitter)].filter(([, value]) => value !== ''));
  const order = params.getAll('sort').at(-1);
  params.set('sort', order);
  const url = new URL(form.action);
  url.search = params;
  try {
    const response = await request(url, { signal: pending.signal, headers: { Accept: 'text/html' } });
    const fresh = new DOMParser().parseFromString(await response.text(), 'text/html');
    table.innerHTML = $('#records-form .table-responsive', fresh).innerHTML;
    $('.records-footer', form).innerHTML = $('#records-form .records-footer', fresh).innerHTML;
    exportLink.href = $('#export-csv', fresh).getAttribute('href');
    form.elements.sort.value = order;
    history.replaceState(null, '', url);
    showSelection();
  } catch (error) { if (error.name !== 'AbortError') toast(error.message, true); }
}
form.addEventListener('input', event => {
  if (!event.target.closest('.records-filters')) return;
  selected.clear();
  clearTimeout(timer);
  timer = setTimeout(load, event.target.type === 'search' ? 180 : 0);
});
form.addEventListener('submit', async event => {
  event.preventDefault();
  const button = event.submitter;
  await load(button?.name ? button : undefined);
  if (button?.dataset.sort) $(`[data-sort="${button.dataset.sort}"]`, table)?.focus();
  else if (button?.dataset.pageStep) table.focus();
});
form.addEventListener('change', event => {
  const box = event.target;
  const mark = row => { if (box.checked) selected.add(row.dataset.row); else selected.delete(row.dataset.row); };
  if (box.dataset.row) mark(box);
  else if ('selectPage' in box.dataset) $$('[data-row]', table).forEach(mark);
  else return;
  showSelection();
});
bulk.addEventListener('click', event => {
  if (event.target.id === 'clear-selection') { selected.clear(); showSelection(); }
});
// Place an open row menu outside the scroll container, so that the last row can show all actions.
form.addEventListener('toggle', event => {
  const details = event.target;
  if (!details.matches?.('.row-menu') || !details.open) return;
  const rect = $('summary', details).getBoundingClientRect();
  const menu = $('.menu-items', details);
  const top = rect.bottom + 5;
  menu.style.top = (top + menu.offsetHeight > innerHeight ? rect.top - menu.offsetHeight - 5 : top) + 'px';
  menu.style.left = Math.max(10, rect.right - menu.offsetWidth) + 'px';
}, true);
addEventListener('scroll', () => $$('.row-menu[open]', form).forEach(menu => { menu.open = false; }), true);
