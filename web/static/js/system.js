import { load, save, update, validateWorkspace } from '../../mock/store.js';
import { checkbox, confirm, date, detailGrid, dialog, download, empty, esc, field, heading, icon, link, option, panel, toast, $, $$, action } from './ui.js';
import { today } from './domain.js';
import { settings, setup } from './settings.js';

const stamp = () => new Date().toISOString();
function snapshot(db) {
  return { ...db, backups: [] };
}
function jsonFile(name, value) { download(name + '.json', JSON.stringify(value, null, 2), 'application/json'); }
function backup(main, db) {
  const count = ['invoices', 'clients', 'payments', 'expenses'];
  main.innerHTML = heading('Backup & restore', 'Download copies of your workspace and restore them when needed.') +
    `<div class="stack"><div class="system-grid">
      ${panel('Backup and export', '<div class="card-body"><p>Save a JSON copy of your documents, contacts and configuration.</p><div class="d-flex flex-wrap gap-2">' +
        action('Create backup', 'create-backup', 'primary', 'database') + action('Export application data', 'export-data', 'outline-secondary', 'download') + '</div></div>')}
      ${panel('Restore or import', '<div class="card-body"><p>Restore or import a FastInvoice JSON file. Both operations replace the current workspace.</p><div class="d-flex gap-2 flex-wrap">' +
        action('Restore backup', 'restore-backup', 'outline-danger') + action('Import application data', 'import-data') + '</div></div>')}</div>
      ${panel('Backup history', db.backups.length ? '<div class="table-responsive" tabindex="0" role="region" aria-label="Backup history"><table class="table table-vcenter"><thead><tr><th>Created</th><th>Records</th><th>Actions</th></tr></thead><tbody>' +
        db.backups.map((row, index) => `<tr><td>${esc(new Date(row.created).toLocaleString(db.settings.locale))}</td><td>${count.reduce((sum, type) => sum + row.snapshot[type].length, 0)}</td>
          <td><button class="btn btn-outline-secondary" type="button" data-download="${index}">${icon('download')}Download</button>
          <button class="btn btn-outline-secondary" type="button" data-restore="${index}">Restore</button></td></tr>`).join('') + '</tbody></table></div>' :
        empty('No saved backups', 'Create a snapshot or export a copy to a file.'))}
      ${panel('Automatic backups', '<form id="backup-schedule" class="card-body form-grid">' +
        field('frequency', 'Schedule preference', '', { options: option([['manual', 'Manual only'], ['daily', 'Daily'], ['weekly', 'Weekly']], db.settings.backupFrequency) }) +
        '<p class="form-hint align-self-end mb-0">This saves a preference for the future local service. Scheduled backups require the backend.</p><div class="span-full"><button type="submit" class="btn btn-primary">Save preference</button></div></form>')}
    </div>`;
  function replace(incoming, label) {
    confirm(label + '?', 'This replaces the current records, settings and backup history stored in this browser. Export a copy first if you need to keep them.', label, () => {
      save(incoming);
      sessionStorage.setItem('fastinvoice.message', 'Workspace restored from the selected snapshot.');
      location.reload();
    }, true);
  }
  $('#create-backup').onclick = () => {
    try {
      update(current => { current.backups = [{ id: crypto.randomUUID(), created: stamp(), snapshot: snapshot(current) }, ...current.backups].slice(0, 3); });
      sessionStorage.setItem('fastinvoice.message', 'Backup snapshot saved in this browser.');
      location.reload();
    } catch (error) { toast(error.message, true); }
  };
  $('#export-data').onclick = () => {
    try { jsonFile('fastinvoice-data-' + today(), snapshot(load())); }
    catch (error) { toast(error.message, true); }
  };
  $$('[data-download]', main).forEach(button => button.onclick = () => {
    const row = db.backups[Number(button.dataset.download)];
    jsonFile('fastinvoice-backup-' + row.created.slice(0, 10), row.snapshot);
  });
  $$('[data-restore]', main).forEach(button => button.onclick = () => replace(validateWorkspace(db.backups[Number(button.dataset.restore)].snapshot), 'Restore snapshot'));
  function chooseFile(title) {
    const modal = dialog(title, '<p>Choose a FastInvoice JSON file. You will review the replacement before it is applied.</p>' +
      field('workspace', 'Workspace file', '', { type: 'file', required: true, attrs: { accept: '.json,application/json' } }), 'Review replacement');
    $('form', modal).onsubmit = async event => {
      event.preventDefault();
      const alert = $('[role=alert]', modal);
      try {
        const file = new FormData(event.currentTarget).get('workspace');
        if (file.size > 5000000) throw new Error('Choose a workspace file smaller than 5 MB.');
        let imported;
        try { imported = JSON.parse(await file.text()); } catch { throw new Error('This file does not contain valid JSON.'); }
        validateWorkspace(imported);
        modal.close();
        replace(imported, 'Replace workspace');
      } catch (error) { alert.textContent = error.message; alert.hidden = false; }
    };
  }
  $('#restore-backup').onclick = () => chooseFile('Restore a backup file');
  $('#import-data').onclick = () => chooseFile('Import application data');
  $('#backup-schedule').onsubmit = event => {
    event.preventDefault();
    try {
      const frequency = new FormData(event.currentTarget).get('frequency');
      update(current => { current.settings.backupFrequency = frequency; });
      toast('Backup schedule preference saved.');
    } catch (error) { toast(error.message, true); }
  };
}
const tools = [
  ['list_invoices', 'Read', 'Search invoice numbers, statuses and balances.'],
  ['get_client', 'Read', 'Look up client details and open balances.'],
  ['list_payments', 'Read', 'Review payment references and linked invoices.'],
  ['get_financial_report', 'Read', 'Read one currency at a time for a date range.'],
  ['create_invoice_draft', 'Write', 'Create an editable invoice draft.'],
  ['record_payment', 'Write', 'Record a payment against an existing invoice.']
];
const configurations = {
  'Claude Desktop': {
    detail: 'Example for a local stdio server. Add this to the desktop MCP configuration once a FastInvoice binary with MCP support is available.',
    code: JSON.stringify({ mcpServers: { fastinvoice: { command: '/absolute/path/to/fastinvoice', args: ['mcp', '--stdio'] } } }, null, 2),
    href: 'https://support.claude.com/en/articles/10949351-getting-started-with-local-mcp-servers-on-claude-desktop'
  },
  'Claude Code': { detail: 'Register the future local stdio command from the terminal.',
    code: 'claude mcp add --transport stdio fastinvoice -- /absolute/path/to/fastinvoice mcp --stdio',
    href: 'https://code.claude.com/docs/en/mcp' },
  'ChatGPT Desktop': { detail: 'ChatGPT custom MCP apps use a remote endpoint or a supported secure MCP tunnel. This is an example of a future remote URL.',
    code: 'https://mcp.example.com/fastinvoice/mcp',
    href: 'https://help.openai.com/en/articles/12584461-connecting-custom-mcp-servers-in-chatgpt' },
  'Other MCP clients': { detail: 'For a client supporting Streamable HTTP, enter the endpoint after the local backend exposes it.',
    code: 'http://127.0.0.1:8080/mcp',
    href: 'https://modelcontextprotocol.io/specification/2025-11-25/basic/transports' }
};
function mcp(main, db) {
  const prefs = db.settings.mcp;
  main.innerHTML = heading('AI & MCP', 'Preview local integration, permissions and client configuration.') +
    `<div class="stack"><div class="system-grid">
      ${panel('MCP status', detailGrid([['Integration preference', prefs.enabled ? 'Enabled' : 'Disabled'], ['Server', 'Unavailable · frontend simulation'],
        ['Active connections', '0'], ['Transport examples', 'Stdio and Streamable HTTP']]),
        '<span class="status status-amber">Simulated</span>')}
      ${panel('Permissions', '<form class="card-body" id="mcp-permissions">' + checkbox('enabled', 'Enable integration preference', prefs.enabled) +
        checkbox('read', 'Allow read-only tools', prefs.read) + checkbox('write', 'Allow write tools', prefs.write) +
        checkbox('confirm', 'Require confirmation for write operations', prefs.confirm) + '<button class="btn btn-primary mt-2" type="submit">Save preferences</button></form>')}
    </div>
    ${panel('Available tools', '<div class="table-responsive" tabindex="0" role="region" aria-label="MCP tools"><table class="table table-vcenter"><thead><tr><th>Tool</th><th>Access</th><th>Description</th><th>Preference</th></tr></thead><tbody>' +
      tools.map(([tool, access, description]) => '<tr><td><code>' + esc(tool) + '</code></td><td>' + access + '</td><td>' + esc(description) + '</td><td>' +
        (prefs.enabled && (access === 'Read' ? prefs.read : prefs.write) ? 'Allowed' : 'Disabled') + '</td></tr>').join('') + '</tbody></table></div>')}
    ${panel('Connection instructions', '<div class="card-body"><div class="section-tabs mcp-tabs" role="group" aria-label="MCP client">' +
      Object.keys(configurations).map((client, index) => `<button class="btn btn-outline-secondary" data-client="${index}" aria-pressed="${index === 0}">${esc(client)}</button>`).join('') +
      '</div><div id="mcp-configuration"></div></div>', '', 'Illustrative configuration for the future backend')}
    ${panel('Connection activity', '<div id="mcp-activity"></div>', action('Simulate connection check', 'simulate-mcp'))}
    </div>`;
  $('#mcp-permissions').onsubmit = event => {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    try {
      update(current => {
        for (const key of ['enabled', 'read', 'write', 'confirm']) current.settings.mcp[key] = data.has(key);
      });
      sessionStorage.setItem('fastinvoice.message', 'MCP preferences saved locally.');
      location.reload();
    } catch (error) { toast(error.message, true); }
  };
  function renderConfig(index) {
    const data = Object.values(configurations)[index];
    $('#mcp-configuration').innerHTML = '<p>' + esc(data.detail) + '</p><pre class="mcp-code"><code>' + esc(data.code) + '</code></pre>' +
      '<div class="d-flex flex-wrap gap-2">' + action('Copy configuration', 'copy-mcp', 'outline-secondary', 'copy') + link('Client documentation', data.href) + '</div>';
    $('#copy-mcp').onclick = async () => {
      try { await navigator.clipboard.writeText(data.code); toast('Configuration example copied.'); }
      catch { toast('Clipboard access is unavailable. Select and copy the configuration text.', true); }
    };
    $$('[data-client]', main).forEach(button => button.setAttribute('aria-pressed', String(Number(button.dataset.client) === index)));
  }
  function activity(rows) {
    $('#mcp-activity').innerHTML = rows.length ? '<ul class="plain-list mcp-activity">' + rows.map(row =>
      '<li><strong>' + esc(row.message) + '</strong><span>Simulation</span><time>' + esc(new Date(row.date).toLocaleString(db.settings.locale)) + '</time></li>').join('') + '</ul>' :
      empty('No simulated activity', 'Run a connection check to see how activity would appear.');
  }
  $$('[data-client]', main).forEach(button => button.onclick = () => renderConfig(Number(button.dataset.client)));
  $('#simulate-mcp').onclick = () => {
    try {
      const rows = update(current => {
        const data = current.settings.mcp;
        data.activity = [{ date: stamp(), message: data.enabled ? 'Server unavailable in the frontend preview' : 'Integration preference is disabled' },
          ...(data.activity || [])].slice(0, 10);
        return data.activity;
      });
      activity(rows);
    } catch (error) { toast(error.message, true); }
  };
  renderConfig(0);
  activity(prefs.activity || []);
}
export function systemPage(main, db, page, params) {
  if (page === 'settings') settings(main, db, params);
  else if (page === 'setup') setup(main, db);
  else if (page === 'backup') backup(main, db);
  else mcp(main, db);
}
