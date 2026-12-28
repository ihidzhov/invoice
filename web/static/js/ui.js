// Shared browser helpers. Markup comes from the server; these functions only
// build dialogs and messages.
export const $ = (selector, root = document) => root.querySelector(selector);
export const $$ = (selector, root = document) => [...root.querySelectorAll(selector)];
export const esc = value => String(value ?? '').replace(/[&<>"']/g, char => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[char]);
export const icon = name => `<span class="ti" style="--icon:url('${esc(document.body.dataset.icons + name)}.svg')" aria-hidden="true"></span>`;
const token = () => $('meta[name=csrf]').content;

export async function request(url, options = {}) {
  let response;
  try {
    response = await fetch(url, { ...options, headers: { Accept: 'application/json', 'X-CSRF-Token': token(), ...options.headers } });
  } catch (error) {
    if (error.name === 'AbortError') throw error;
    throw new Error('FastInvoice is not running. Start it again and retry.');
  }
  if (!response.ok) {
    const problem = await response.json().catch(() => ({}));
    throw new Error(problem.error || 'FastInvoice could not complete this request. Reload the page.');
  }
  return response;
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
    <div class="dialog-body">${body}</div><p class="alert alert-danger mx-3" role="alert" hidden></p>
    <div class="dialog-foot"><button type="button" class="btn btn-outline-secondary" data-close>${submitText ? 'Cancel' : 'Close'}</button>
    ${submitText ? '<button class="btn btn-' + (destructive ? 'danger' : 'primary') + '" type="submit">' + esc(submitText) + '</button>' : ''}</div></form>`;
  $$('button:is(.icon-btn,[data-close])', modal).forEach(button => { button.onclick = () => modal.close(); });
  $('form', modal).onsubmit = async event => {
    event.preventDefault();
    const submit = event.submitter;
    if (submit) submit.disabled = true;
    try {
      if (onSubmit) await onSubmit(new FormData(event.target));
      modal.close();
    } catch (error) {
      const alert = $('[role=alert]', modal);
      alert.textContent = error.message;
      alert.hidden = false;
      if (submit) submit.disabled = false;
    }
  };
  if (!modal.open) modal.showModal();
  return modal;
}
export const confirm = (title, message, label, callback, destructive = false) =>
  dialog(title, `<p class="mb-0">${esc(message)}</p>`, label, callback, destructive);
