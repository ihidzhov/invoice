import { load, update } from '../../mock/store.js';
import { clientName, setBusinessTimezone, types } from './domain.js';
import { $, $$, action, dialog, empty, esc, heading, icon, link, setPreferences, toast, url } from './ui.js';

const groups = {
  Overview: [['index', 'Dashboard', 'layout-dashboard']],
  Sales: [['invoices', 'Invoices', 'file-invoice'], ['quotes', 'Quotes', 'file-description'],
    ['receipts', 'Receipts', 'receipt'], ['credits', 'Credit notes', 'receipt-refund'], ['payments', 'Payments', 'credit-card']],
  Business: [['clients', 'Clients', 'users'], ['products', 'Products & services', 'package'], ['expenses', 'Expenses', 'wallet']],
  Insights: [['reports', 'Reports', 'chart-bar']],
  System: [['settings', 'Settings', 'settings'], ['backup', 'Backup & restore', 'database'], ['mcp', 'AI & MCP', 'plug']]
};
const pages = Object.values(groups).flat();
const page = document.body.dataset.page;
const title = pages.find(([key]) => key === page)?.[1] || 'First-run setup';
const main = $('#main');
let db;
function theme(value) {
  const resolved = value === 'system' ? (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light') : value;
  document.documentElement.dataset.bsTheme = resolved;
  const control = $('#theme-button');
  if (control) {
    control.innerHTML = icon(resolved === 'dark' ? 'sun' : 'moon');
    control.setAttribute('aria-label', resolved === 'dark' ? 'Switch to light mode' : 'Switch to dark mode');
  }
}
function shell() {
  const business = db.settings.business.name || 'My business';
  const logo = '<img src="static/images/fastinvoice.svg" alt="" width="34" height="34">';
  $('#sidebar').innerHTML = `<a class="brand" href="index.html">${logo}<b>FastInvoice</b></a>
    <nav>${Object.entries(groups).map(([group, entries]) => `<div class="nav-group"><div class="nav-caption">${group}</div>
      ${entries.map(([key, text, glyph]) => `<a class="side-link ${page === key ? 'active' : ''}" href="${url(key)}" title="${esc(text)}" ${page === key ? 'aria-current="page"' : ''}>
        ${icon(glyph)}<span>${esc(text)}</span></a>`).join('')}</div>`).join('')}</nav>
    <div class="side-foot"><span class="local-dot"></span><span class="side-mode">Local workspace</span><small>v0.1.0</small></div>`;
  const create = [['invoices', 'Invoice'], ['quotes', 'Quote'], ['clients', 'Client'], ['payments', 'Payment'], ['expenses', 'Expense']];
  $('#topbar').innerHTML = `<div class="header-left"><button class="icon-btn" id="sidebar-toggle" aria-label="Toggle sidebar" aria-controls="sidebar">${icon('layout-sidebar')}</button>
    <nav class="crumbs" aria-label="Breadcrumb"><a href="index.html">Workspace</a><span aria-hidden="true">/</span><span aria-current="page">${esc(title)}</span></nav></div>
    <div class="header-right"><button type="button" class="search-trigger" id="global-search" aria-label="Search workspace">${icon('search')}<span>Search…</span><kbd>${/Mac/.test(navigator.platform) ? '⌘' : 'Ctrl '}K</kbd></button>
    <details class="nav-menu"><summary class="btn btn-primary" aria-label="Quick create">${icon('plus')}<span class="quick-text">Create</span>${icon('chevron-down')}</summary>
      <div class="menu-items">${create.map(([key, text]) => `<a href="${url(key, { view: 'new' })}">New ${text.toLowerCase()}</a>`).join('')}</div></details>
    <button class="icon-btn" id="theme-button"></button>
    <details class="nav-menu profile-menu"><summary class="profile-button" aria-label="Business profile"><span class="profile-avatar">${esc(business.split(/\s+/).slice(0, 2).map(word => word[0]).join('').toUpperCase())}</span>
    <span class="profile-text"><strong>${esc(business)}</strong><small>${db.settings.demo ? 'Demo workspace' : 'Local mode'}</small></span>${icon('chevron-down')}</summary>
      <div class="menu-items"><a href="settings.html">Business profile</a><a href="setup.html">First-run setup</a><a href="backup.html">Backup &amp; restore</a></div></details></div>`;
  const mq = matchMedia('(max-width: 820px)');
  const toggle = $('#sidebar-toggle');
  const workspace = $('#workspace');
  const scrim = Object.assign(document.createElement('button'), { className: 'nav-scrim', type: 'button' });
  scrim.setAttribute('aria-label', 'Close navigation');
  workspace.prepend(scrim);
  function navigation(open) {
    workspace.classList.toggle('mobile-open', mq.matches && open);
    $('#sidebar').inert = mq.matches && !open;
    $('.workspace-main').inert = mq.matches && open;
    toggle.setAttribute('aria-expanded', String(open));
  }
  workspace.classList.toggle('rail', localStorage.getItem('fastinvoice.rail') === 'true');
  const reset = () => navigation(!mq.matches && !workspace.classList.contains('rail'));
  reset();
  mq.addEventListener('change', reset);
  toggle.onclick = () => {
    if (mq.matches) {
      navigation(!workspace.classList.contains('mobile-open'));
      if (workspace.classList.contains('mobile-open')) $('.side-link.active, .brand', $('#sidebar')).focus();
    }
    else { workspace.classList.toggle('rail'); localStorage.setItem('fastinvoice.rail', workspace.classList.contains('rail')); reset(); }
  };
  scrim.onclick = () => { navigation(false); toggle.focus(); };
  document.addEventListener('click', event => $$('details.nav-menu[open]').forEach(menu => {
    if (!menu.contains(event.target)) menu.open = false;
  }));
  document.addEventListener('keydown', event => {
    if (event.key === 'Escape') {
      $$('details.nav-menu[open]').forEach(menu => { menu.open = false; $('summary', menu).focus(); });
      if (workspace.classList.contains('mobile-open') && !$('#dialog').open) scrim.click();
    }
    if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'k') { event.preventDefault(); search(); }
  });
  $('#theme-button').onclick = () => {
    const next = document.documentElement.dataset.bsTheme === 'dark' ? 'light' : 'dark';
    try { update(current => { current.settings.theme = next; }); db.settings.theme = next; theme(next); }
    catch (error) { toast(error.message, true); }
  };
  $('#global-search').onclick = search;
  theme(db.settings.theme);
  matchMedia('(prefers-color-scheme: dark)').addEventListener('change', () => theme(db.settings.theme));
  const accent = db.settings.accent;
  if (/^#[0-9a-f]{6}$/i.test(accent)) document.documentElement.style.setProperty('--fi-primary', accent);
}
function search() {
  if ($('#dialog').open) return;
  const modal = dialog('Search workspace', '<input class="form-control" type="search" aria-label="Search invoices, clients and pages" placeholder="Search invoices, clients and pages…" autofocus><div class="search-results mt-3"></div>');
  const input = $('input', modal);
  const records = [...pages.map(([key, name]) => [name, url(key), 'Page']),
    ...Object.keys(types).flatMap(type => db[type].map(doc => [doc.number, url(type, { id: doc.id }), clientName(db.clients.find(c => c.id === doc.clientId))])),
    ...db.clients.map(c => [clientName(c), url('clients', { id: c.id }), c.email])];
  function render() {
    const query = input.value.toLowerCase().trim();
    const matches = (query ? records.filter(([name, , meta]) => (name + ' ' + meta).toLowerCase().includes(query)) : records.slice(0, 6)).slice(0, 10);
    $('.search-results', modal).innerHTML = matches.map(([name, href, meta]) =>
      `<a href="${esc(href)}"><strong>${esc(name)}</strong><span>${esc(meta)}</span></a>`).join('') || empty('No results', 'Try an invoice number or client name.');
  }
  input.oninput = render;
  $('form', modal).addEventListener('submit', event => {
    event.preventDefault();
    const first = $('.search-results a', modal);
    if (first) location.href = first.href;
  });
  render();
}
async function boot() {
  try {
    db = load();
    setPreferences(db.settings);
    setBusinessTimezone(db.settings.timezone);
    shell();
    const params = new URLSearchParams(location.search);
    if (page === 'index' || page === 'reports') {
      const { dashboard, reports }  = await import('./insights.js');
      (page === 'index' ? dashboard : reports)(main, db);
    } else if (page in types) {
      const { documents } = await import('./documents.js');
      documents(main, db, page, params);
    } else if (['clients', 'products', 'payments', 'expenses'].includes(page)) {
      const { directory } = await import('./directory.js');
      directory(main, db, page, params);
    } else {
      const { systemPage } = await import('./system.js');
      systemPage(main, db, page, params);
    }
    if (sessionStorage.getItem('fastinvoice.message')) {
      toast(sessionStorage.getItem('fastinvoice.message'));
      sessionStorage.removeItem('fastinvoice.message');
    }
  } catch (error) {
    console.error(error);
    main.innerHTML = heading('Workspace unavailable', 'There was a problem opening this page.') +
      `<div class="alert alert-danger" role="alert">${esc(error.message)}</div>` + link('Try again', location.href);
  } finally { main.setAttribute('aria-busy', 'false'); }
}
boot();
