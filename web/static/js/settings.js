import { update, emptyWorkspace } from '../../mock/store.js';
import { newDoc, types } from './domain.js';
import { safeImage, transition } from './editor.js';
import { paper } from './print.js';
import { $, action, checkbox, confirm, currencyOptions, esc, field, heading, link, option, panel, templateOptions, url } from './ui.js';

const sections = { business: 'Business profile', general: 'General', documents: 'Documents', taxes: 'Taxes',
  methods: 'Payment methods', appearance: 'Appearance', about: 'About' };
const pick = (name, label, value, options) => field(name, label, value, { options: option(options, value) });
const steps = [['Welcome'], ['Business information'], ['Document preferences'], ['Ready to start']];

function businessFields(value, minimal = false) {
  return [
    field('name', 'Business name', value.name, { required: true }),
    field('email', 'Email', value.email, { type: 'email' }),
    field('phone', 'Phone', value.phone, { type: 'tel' }),
    minimal ? '' : field('website', 'Website', value.website, { type: 'url' }),
    field('address', 'Business address', value.address, { type: 'textarea', wide: true }),
    minimal ? '' : field('returnAddress', 'Mailing address', value.returnAddress, { type: 'textarea', wide: true }),
    field('taxId', 'Tax identification', value.taxId),
    field('logo', 'Logo', '', { type: 'file', attrs: { accept: 'image/png,image/jpeg,image/webp' }, help: 'PNG, JPEG or WebP up to 400 KB.' }),
    value.logo ? checkbox('removeLogo', 'Remove current logo', false) : ''
  ].join('');
}
async function readBusiness(data, previous) {
  const values = Object.fromEntries([...data].filter(([key, value]) => typeof value === 'string' && key !== 'removeLogo')
    .map(([key, value]) => [key, value.trim()]));
  const file = data.get('logo');
  values.logo = file?.size ? await safeImage(file) : data.has('removeLogo') ? '' : previous.logo;
  if (!values.name) throw new Error('Enter your business name.');
  return { ...previous, ...values };
}
function docPreferences(settings) {
  return field('currency', 'Default currency', settings.currency, { options: currencyOptions(settings.currency) }) +
    field('template', 'Default template', settings.template, { options: templateOptions(settings.template) }) +
    pick('paper', 'Paper size', settings.paper, [['A4', 'A4'], ['Letter', 'US Letter']]) +
    field('terms', 'Default payment terms (days)', settings.terms, { type: 'number', attrs: { min: 0, max: 365, step: 1 }, required: true });
}
function settingsFields(section, s) {
  switch (section) {
    case 'business': return businessFields(s.business);
    case 'general': return [
      pick('language', 'Interface language', 'en', [['en', 'English']]),
      pick('locale', 'Number format', s.locale, [['en-US', 'English (US)'], ['en-GB', 'English (UK)'], ['de-DE', 'German (Germany)'], ['fr-FR', 'French (France)']]),
      pick('dateFormat', 'Date format', s.dateFormat, [['medium', 'Month, day and year'], ['short', 'Numeric short date'], ['iso', 'ISO (YYYY-MM-DD)']]),
      pick('timezone', 'Business timezone', s.timezone || 'UTC', [...new Set([s.timezone || 'UTC', 'UTC', ...(Intl.supportedValuesOf?.('timeZone') || [])])]),
      field('currency', 'Default currency', s.currency, { options: currencyOptions(s.currency) }),
      pick('theme', 'Theme', s.theme, [['light', 'Light'], ['dark', 'Dark'], ['system', 'Match device']])
    ].join('');
    case 'documents': return docPreferences(s) + field('numberFormat', 'Numbering format', s.numberFormat,
      { required: true, attrs: { maxlength: 30 }, help: 'Use {number} and optionally {prefix} and {year}.', wide: true }) +
      Object.entries(s.sequences).map(([type, sequence]) =>
        field('prefix_' + type, types[type] + ' prefix', sequence.prefix, { required: true, attrs: { maxlength: 12 } }) +
        field('next_' + type, 'Next ' + types[type].toLowerCase() + ' number', sequence.next, { type: 'number', required: true, attrs: { min: 1, max: 999999999, step: 1 } })).join('') +
      field('notes', 'Default notes', s.notes, { type: 'textarea', wide: true }) + field('conditions', 'Default terms and conditions', s.conditions, { type: 'textarea', wide: true });
    case 'taxes': return pick('taxMode', 'Tax treatment', s.taxMode, [['exclusive', 'Exclusive (tax added)'], ['inclusive', 'Inclusive (tax included)']]) +
      field('taxes', 'Tax rates', s.taxes.map(rate => rate.name + ' | ' + rate.rate).join('\n'), { type: 'textarea', wide: true, help: 'Enter one tax per line as name | percentage. Example: Sales tax | 8.25' });
    case 'methods': return field('methods', 'Payment methods', s.methods.join('\n'), { type: 'textarea', wide: true, help: 'Enter one payment method per line.' }) +
      field('bank', 'Bank accounts and details', s.bank, { type: 'textarea', wide: true }) +
      field('instructions', 'Payment instructions', s.instructions, { type: 'textarea', wide: true });
    default: return pick('accent', 'Workspace accent', s.accent, [['#2065df', 'Blue'], ['#065e77', 'Teal'], ['#5540a8', 'Indigo'], ['#3e5b7a', 'Slate']]) +
      pick('documentAccent', 'Document accent', s.documentAccent, [['#174d9b', 'Blue'], ['#146156', 'Teal'], ['#273343', 'Charcoal'], ['#71354b', 'Burgundy']]) +
      field('template', 'Default template', s.template, { options: templateOptions(s.template) }) +
      pick('paper', 'Paper size', s.paper, [['A4', 'A4'], ['Letter', 'US Letter']]);
  }
}
function saveSection(current, section, data) {
  const values = Object.fromEntries([...data].map(([key, value]) => [key, value.trim()]));
  const s = current.settings;
  if (section === 'documents') {
    if (!values.numberFormat.includes('{number}') || /[{}]/.test(values.numberFormat.replace(/\{(?:prefix|year|number)\}/g, ''))) {
      throw new Error('Use {number} and only the supported numbering tokens.');
    }
    for (const type of Object.keys(s.sequences)) {
      if (!values['prefix_' + type]) throw new Error('Enter a prefix for every document type.');
      s.sequences[type] = { prefix: values['prefix_' + type], next: Number(values['next_' + type]) };
      delete values['prefix_' + type];
      delete values['next_' + type];
    }
    values.terms = Number(values.terms);
  }
  if (section === 'taxes') values.taxes = values.taxes.split('\n').map(line => line.trim()).filter(Boolean).map(line => {
    const [label, rate, extra] = line.split('|');
    const value = Number(rate);
    if (!label.trim() || !rate?.trim() || extra !== undefined || !Number.isFinite(value) || value < 0 || value > 100) {
      throw new Error('Each tax must have a name and a percentage from 0 to 100.');
    }
    return { name: label.trim(), rate: value };
  });
  if (section === 'methods') {
    values.methods = [...new Set(values.methods.split('\n').map(line => line.trim()).filter(Boolean))];
    if (!values.methods.length) throw new Error('Enter at least one payment method.');
  }
  Object.assign(s, values);
}
export function settings(main, db, params) {
  const section = Object.hasOwn(sections, params.get('section')) ? params.get('section') : 'business';
  const s = db.settings;
  const tabs = '<nav class="section-tabs" aria-label="Settings sections">' + Object.entries(sections).map(([id, label]) =>
    `<a href="${url('settings', { section: id })}" ${id === section ? 'aria-current="page"' : ''}>${esc(label)}</a>`).join('') + '</nav>';
  main.innerHTML = heading('Settings', 'Manage your local workspace and document defaults.') + tabs;
  if (section === 'about') {
    main.insertAdjacentHTML('beforeend', panel('About FastInvoice', `<div class="card-body"><h3>FastInvoice 0.1.0</h3>
      <p>Local Mode frontend preview. Your workspace is stored in this browser.</p><div class="d-flex flex-wrap gap-2">
      ${link('Project website', 'https://fastinvoicepdf.com/')}${link('GitHub repository', 'https://github.com/ihidzhov/invoice')}
      ${link('Tabler MIT license', 'static/vendor/tabler/LICENSE')}${link('Tabler Icons MIT license', 'static/vendor/tabler/LICENSE-icons')}</div></div>`));
    return;
  }
  main.insertAdjacentHTML('beforeend', `<form id="settings-form" class="directory-form">
    ${panel(sections[section], '<div class="card-body"><div class="form-grid">' + settingsFields(section, s) +
      '</div><p class="alert alert-danger mt-3 mb-0" id="settings-error" role="alert" hidden></p></div>')}
    <div class="form-footer"><button class="btn btn-primary" type="submit">Save settings</button></div></form>`);
  const form = $('#settings-form');
  if (section === 'appearance') {
    main.insertAdjacentHTML('beforeend', '<section class="card directory-form mt-3"><div class="card-header"><h2 class="card-title">Document preview</h2></div><div id="appearance-paper" class="appearance-paper"></div></section>');
    const render = () => {
      const current = Object.fromEntries(new FormData(form));
      const doc = newDoc(db, 'invoices', { ...current, number: 'INV-0001', state: 'issued',
        client: { name: 'Cameron Reed', company: 'Oak & Field Co.', billingAddress: '128 Market Street' },
        items: [{ description: 'Design consultation', quantity: 3, unit: 'hour', price: 180, discount: 5, tax: 8.25 }] });
      $('#appearance-paper').innerHTML = paper(db, doc, 'invoices');
    };
    form.addEventListener('change', render);
    render();
  }
  form.onsubmit = async event => {
    event.preventDefault();
    try {
      const data = new FormData(form);
      if (section === 'business') {
        const business = await readBusiness(data, s.business);
        update(current => { current.settings.business = business; });
      } else update(current => saveSection(current, section, data));
      sessionStorage.setItem('fastinvoice.message', 'Settings saved in this browser.');
      location.reload();
    } catch (error) {
      const status = $('#settings-error'); status.textContent = error.message; status.hidden = false;
    }
  };
}
export function setup(main, db) {
  main.classList.add('setup-page');
  const current = db.settings;
  let progress = 0;
  let useDemo = current.demo;
  let business = current.setup ? structuredClone(current.business) : { name: '', email: '', address: '', logo: '' };
  let preferences = { currency: current.currency, terms: current.terms, template: current.template, paper: current.paper };
  function render() {
    const copy = [
      ['Set up FastInvoice', 'Create a local invoicing workspace. Your business details are used on new documents.'],
      ['Business information', 'Add the details you want to show on invoices. You can fill in optional fields later.'],
      ['Document preferences', 'Choose the default currency, paper size, template and payment terms.'],
      ['Ready to start', 'Review your choices and open your workspace.']
    ][progress];
    const body = [
      '<div class="setup-welcome"><p>Try FastInvoice with sample clients, invoices and payments, or start with an empty workspace.</p>' +
        (current.demo ? checkbox('useDemo', 'Keep the sample records', useDemo) : '<p>Your existing local records will be available after setup.</p>') + '</div>',
      '<div class="form-grid">' + businessFields(business, true) + '</div>',
      '<div class="form-grid">' + docPreferences(preferences) + '</div>',
      `<dl class="detail-grid p-0"><div><dt>Business</dt><dd>${esc(business.name)}</dd></div><div><dt>Currency</dt><dd>${esc(preferences.currency)}</dd></div>
        <div><dt>Template</dt><dd>${esc(preferences.template)} · ${esc(preferences.paper)}</dd></div><div><dt>Payment terms</dt><dd>${preferences.terms} days</dd></div></dl>`
    ][progress];
    main.innerHTML = heading('First-run setup', 'Configure your local business workspace.', link('Back to dashboard', 'index.html')) +
      `<div class="setup-wrap"><ol class="setup-steps">${steps.map(([label], index) =>
        `<li ${progress === index ? 'aria-current="step"' : ''}><span>${index + 1}</span><b>${label}</b></li>`).join('')}</ol>
        <form id="setup-form">${panel(copy[0], '<div class="card-body">' + body +
          '<p class="alert alert-danger mt-3 mb-0" id="setup-error" role="alert" hidden></p></div>', '', copy[1])}
          <div class="form-footer">${progress ? action('Back', 'setup-back') : link('Explore dashboard', 'index.html')}
          <button type="submit" class="btn btn-primary">${progress === 3 ? 'Open workspace' : 'Continue'}</button></div></form></div>`;
    $('#setup-back')?.addEventListener('click', () => { progress--; render(); });
    $('#setup-form').onsubmit = async event => {
      event.preventDefault();
      const data = new FormData(event.currentTarget);
      try {
        if (progress === 0 && current.demo) useDemo = data.has('useDemo');
        if (progress === 1) business = await readBusiness(data, business);
        if (progress === 2) preferences = { ...Object.fromEntries(data), terms: Number(data.get('terms')) };
        if (progress === 3) {
          const finish = () => {
            if (current.demo && !useDemo) update(latest => {
              const clean = emptyWorkspace(latest);
              Object.assign(clean.settings, preferences, { business, setup: true });
              Object.assign(latest, clean);
            });
            else update(latest => Object.assign(latest.settings, preferences, { business, setup: true }));
            transition('index', '', 'Workspace setup complete.');
          };
          if (current.demo && !useDemo) confirm('Start with an empty workspace?', 'This removes all records and backup snapshots currently stored in this demo workspace.',
            'Start empty', finish, true);
          else finish();
        } else { progress++; render(); }
      } catch (error) { const status = $('#setup-error'); status.textContent = error.message; status.hidden = false; }
    };
  }
  render();
}
