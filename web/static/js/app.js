import { $, $$, confirm, dialog, esc, icon, request, toast } from './ui.js';

const root = document.documentElement;
const workspace = $('#workspace');
const sidebar = $('#sidebar');
const toggle = $('#sidebar-toggle');
const scrim = $('.nav-scrim');
const mobile = matchMedia('(max-width: 820px)');

function navigation(open) {
  workspace.classList.toggle('mobile-open', mobile.matches && open);
  sidebar.inert = mobile.matches && !open;
  $('.workspace-main').inert = mobile.matches && open;
  toggle.setAttribute('aria-expanded', String(open));
}
const reset = () => navigation(!mobile.matches && !workspace.classList.contains('rail'));
workspace.classList.toggle('rail', localStorage.getItem('fastinvoice.rail') === 'true');
reset();
mobile.addEventListener('change', reset);
toggle.onclick = () => {
  if (mobile.matches) {
    navigation(!workspace.classList.contains('mobile-open'));
    if (workspace.classList.contains('mobile-open')) $('.side-link.active, .brand', sidebar).focus();
    return;
  }
  workspace.classList.toggle('rail');
  localStorage.setItem('fastinvoice.rail', workspace.classList.contains('rail'));
  reset();
};
scrim.onclick = () => { navigation(false); toggle.focus(); };

// Menus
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

// Theme
const themeButton = $('#theme-button');
function showTheme() {
  const dark = root.dataset.bsTheme === 'dark';
  themeButton.innerHTML = icon(dark ? 'sun' : 'moon');
  themeButton.setAttribute('aria-label', dark ? 'Switch to light mode' : 'Switch to dark mode');
}
document.addEventListener('themechange', showTheme);
if (root.dataset.theme === 'system') showTheme();
themeButton.onclick = async () => {
  const theme = root.dataset.bsTheme === 'dark' ? 'light' : 'dark';
  root.dataset.theme = root.dataset.bsTheme = theme;
  showTheme();
  try { await request('/theme', { method: 'POST', body: new URLSearchParams({ theme }) }); }
  catch (error) { toast(error.message, true); }
};

// Search
function search() {
  if ($('#dialog').open) return;
  const modal = dialog('Search workspace', '<input class="form-control" type="search" aria-label="Search invoices, clients and pages" placeholder="Search invoices, clients and pages…" autofocus><div class="search-results mt-3"></div>');
  const input = $('input', modal);
  let pending;
  async function render() {
    pending?.abort();
    pending = new AbortController();
    try {
      const matches = await (await request('/search?q=' + encodeURIComponent(input.value.trim()), { signal: pending.signal })).json();
      $('.search-results', modal).innerHTML = matches.map(({ title, href, meta }) =>
        `<a href="${esc(href)}"><strong>${esc(title)}</strong><span>${esc(meta)}</span></a>`).join('') ||
        `<div class="empty-state">${icon('file-description')}<h3>No results</h3><p>Try an invoice number or client name.</p></div>`;
    } catch (error) { if (error.name !== 'AbortError') toast(error.message, true); }
  }
  input.oninput = render;
  $('form', modal).onsubmit = async event => {
    event.preventDefault();
    await render();
    const first = $('.search-results a', modal);
    if (first) location.href = first.href;
  };
  render();
}
$('#global-search').onclick = search;

// Forms: unsaved changes, confirmation and protection against double submits
let dirty = false;
$$('form[data-dirty-check]').forEach(form => form.addEventListener('input', () => { dirty = true; }));
addEventListener('beforeunload', event => { if (dirty) event.preventDefault(); });
const sent = new WeakSet();
document.addEventListener('submit', event => {
  const button = event.submitter;
  const form = event.target;
  if (event.defaultPrevented || form.closest('#dialog')) return;
  if (button?.dataset.confirm && !button.dataset.confirmed) {
    event.preventDefault();
    confirm(button.dataset.confirmTitle, button.dataset.confirm, button.dataset.confirmLabel, () => {
      button.dataset.confirmed = 'true';
      form.requestSubmit(button);
      delete button.dataset.confirmed;
    }, 'danger' in button.dataset);
    return;
  }
  if (form.method !== 'post') return;
  if (sent.has(form)) { event.preventDefault(); return; }
  sent.add(form);
  dirty = false;
});
addEventListener('pageshow', event => { if (event.persisted) location.reload(); });
$$('form[data-auto-submit]').forEach(form => {
  const submit = event => { if (event.target.checkValidity()) form.requestSubmit(); };
  [...form.elements].forEach(control => control.addEventListener('change', submit));
});
setTimeout(() => $$('#toast-stack .local-toast').forEach(message => message.remove()), 6500);

// Printing
$$('[data-print], #print-document').forEach(button => { button.onclick = () => window.print(); });
if ($('[data-auto-print]')) {
  const print = () => { $('#print-document').focus(); window.print(); };
  if (document.readyState === 'complete') print();
  else addEventListener('load', print, { once: true });
}

// Payment form: show the balance of the chosen invoice
const payment = $('[data-form=payment]');
if (payment) {
  const invoice = $('#invoiceId', payment), amount = $('#amount', payment), date = $('#date', payment);
  invoice.onchange = () => {
    const [due, issued, label] = (invoice.getAttribute('data-' + invoice.value) || '').split('|');
    amount.value = due || '';
    if (due) { amount.max = due; date.min = issued; }
    else { amount.removeAttribute('max'); date.removeAttribute('min'); }
    $('#invoiceId-hint').textContent = due ? `Available to pay: ${label}.` : 'Choose an invoice to see its current balance.';
  };
}

// Addresses: a state list for the United States, free text elsewhere
document.addEventListener('input', event => {
  if (!event.target.matches('[data-country]')) return;
  const country = event.target, form = country.form;
  const domestic = /^(usa?|united states( of america)?)$/i.test(country.value.trim().replaceAll('.', ''));
  const prefix = country.name.replace(/country$/, '');
  const [select, text] = $$(`[name="${prefix}state"]`, form);
  if (select.disabled !== domestic) return;
  select.hidden = select.disabled = !domestic;
  text.hidden = text.disabled = domestic;
  const label = select.parentElement.querySelector('label');
  label.textContent = domestic ? 'State' : 'State / Province / Region';
  label.htmlFor = (domestic ? select : text).id;
  $(`[name="${prefix}postalCode"]`, form).parentElement.querySelector('label').textContent = domestic ? 'ZIP Code' : 'Postal code';
});

// Payment terms: the number of days matters for custom terms only
$$('[name=termsPreset]').forEach(preset => {
  const days = preset.form.elements.terms;
  const show = () => {
    const custom = preset.value === 'custom';
    days.closest('.field').hidden = !custom;
    if (!custom) days.value = preset.value;
  };
  preset.addEventListener('change', show);
  preset.addEventListener('terms', show);
  show();
});

// Taxes: a named rate fills in the percentage, another percentage is custom
document.addEventListener('input', event => {
  const { target } = event;
  const line = target.closest('.line-item, #record-form');
  if (!line) return;
  const choice = $('[data-item=taxName], #taxName', line), rate = $('[data-item=tax], #tax', line);
  if (!choice || !rate) return;
  if (target === choice) {
    const value = choice.value.slice(choice.value.lastIndexOf('|') + 1);
    if (value || !choice.value) rate.value = value || 0;
  } else if (target === rate) choice.value = [...choice.options].find(option => option.value.endsWith('|')).value;
}, true);

// Settings
const zones = $('select[data-timezones]');
if (zones) {
  const known = new Set([...zones.options].map(option => option.value));
  zones.append(...(Intl.supportedValuesOf?.('timeZone') || []).filter(zone => !known.has(zone)).map(zone => new Option(zone, zone)));
}
const appearance = $('[data-form=appearance]');
appearance?.addEventListener('change', async () => {
  try {
    const { paper } = await (await request('/settings/appearance/preview?' + new URLSearchParams([...new FormData(appearance)].filter(([key]) => key !== 'csrf')))).json();
    $('#appearance-paper').innerHTML = paper;
  } catch (error) { toast(error.message, true); }
});

// First-run setup in four steps
const setup = $('#setup-form');
if (setup) {
  const steps = $$('[data-step]', setup), markers = $$('.setup-steps li');
  const back = $('[data-setup-back]', setup), skip = $('[data-setup-skip]', setup), next = $('[type=submit]', setup);
  let step = Number(setup.dataset.start);
  setup.elements.timezone.value = Intl.DateTimeFormat().resolvedOptions().timeZone || '';
  const show = () => {
    steps.forEach((section, index) => { section.hidden = index !== step; });
    markers.forEach((marker, index) => index === step ? marker.setAttribute('aria-current', 'step') : marker.removeAttribute('aria-current'));
    back.hidden = step === 0;
    skip.hidden = step !== 0;
    next.textContent = step === 3 ? 'Open workspace' : 'Continue';
    const value = name => setup.elements[name].value;
    $('[data-review=name]').textContent = value('name');
    $('[data-review=currency]').textContent = value('currency');
    $('[data-review=template]').textContent = value('template') + ' · ' + setup.elements.paper.selectedOptions[0].text;
    $('[data-review=terms]').textContent = setup.elements.termsPreset.value === 'custom' ? 'Net ' + value('terms') : setup.elements.termsPreset.selectedOptions[0].text;
  };
  back.onclick = () => { step--; show(); };
  setup.noValidate = true; // hidden steps cannot show browser messages
  setup.addEventListener('submit', event => {
    if (step === 3) return;
    event.preventDefault();
    const invalid = $$('input, select, textarea', steps[step]).find(control => !control.checkValidity());
    if (invalid) { invalid.reportValidity(); return; }
    step++;
    show();
    $('input:not([type=hidden]), select', steps[step])?.focus();
  });
  show();
}

// Backup upload
$$('[data-upload]').forEach(button => {
  button.onclick = () => {
    const modal = dialog(button.dataset.upload, $('#upload-form').innerHTML, 'Review replacement');
    const form = $('form', modal);
    form.onsubmit = null;
    Object.assign(form, { method: 'post', action: '/backup/inspect', enctype: 'multipart/form-data' });
    form.append(Object.assign(document.createElement('input'), { type: 'hidden', name: 'csrf', value: $('meta[name=csrf]').content }));
  };
});

// MCP client instructions
$$('[data-client]').forEach(button => {
  button.onclick = () => {
    $$('[data-client]').forEach(other => other.setAttribute('aria-pressed', String(other === button)));
    $$('[data-client-panel]').forEach(panel => { panel.hidden = panel.dataset.clientPanel !== button.dataset.client; });
  };
});
$$('[data-copy]').forEach(button => {
  button.onclick = async () => {
    try { await navigator.clipboard.writeText($('code', button.closest('[data-client-panel]')).textContent); toast('Configuration copied.'); }
    catch { toast('Clipboard access is unavailable. Select and copy the configuration text.', true); }
  };
});
