import { downloadInParts } from './download.js';

const $ = id => document.getElementById(id);
const panel = $('transfer');
const progress = $('transfer-progress');
const status = $('transfer-status');
const action = $('transfer-action');
const direct = $('transfer-direct');
const toggle = $('transfer-toggle');
const details = $('transfer-details');
let request;

function minimize(value) {
  details.hidden = value;
  toggle.setAttribute('aria-expanded', String(!value));
  toggle.textContent = value ? 'Show' : 'Minimize';
}

export async function startTransfer(item, sizeLabel) {
  panel.hidden = false;
  minimize(false);
  if (request) return;

  const controller = new AbortController();
  request = controller;
  $('transfer-file').textContent = item.name;
  $('transfer-bytes').textContent = sizeLabel(item.size);
  $('transfer-percent').textContent = '';
  progress.hidden = false;
  progress.removeAttribute('value');
  direct.href = item.download;
  direct.hidden = false;
  action.disabled = false;
  action.textContent = 'Cancel';
  status.textContent = 'Preparing download…';
  status.removeAttribute('data-error');
  $('transfer-title').textContent = 'Parallel download';

  try {
    await downloadInParts(item, controller, (done, total) => {
      if (controller.signal.aborted) return;
      progress.max = total || 1;
      progress.value = total ? done : 1;
      $('transfer-bytes').textContent = `${sizeLabel(done)} / ${sizeLabel(total)}`;
      const percent = total && done < total ? Math.floor(done / total * 100) : 100;
      $('transfer-percent').textContent = `${percent}%`;
      status.textContent = done === total ? 'Verifying download…' : 'Downloading…';
    }, () => {
      action.disabled = true;
      direct.hidden = true;
      status.textContent = 'Saving file…';
    });
    status.textContent = 'Download complete.';
    $('transfer-title').textContent = 'Download complete';
    action.textContent = 'Done';
  } catch (error) {
    if (!progress.hasAttribute('value')) progress.hidden = true;
    if (error.name === 'AbortError') {
      status.textContent = 'Download cancelled.';
      $('transfer-title').textContent = 'Download cancelled';
    } else {
      status.textContent = error.message;
      status.setAttribute('data-error', '');
      $('transfer-title').textContent = 'Download failed';
    }
    action.textContent = 'Close';
    direct.hidden = false;
  } finally {
    request = undefined;
    action.disabled = false;
  }
}

toggle.addEventListener('click', () => minimize(!details.hidden));
action.addEventListener('click', () => {
  if (!request) {
    panel.hidden = true;
    return;
  }
  request.abort();
  action.disabled = true;
  status.textContent = 'Cancelling…';
});
direct.addEventListener('click', () => {
  request?.abort();
  panel.hidden = true;
});
