import { highlightCode } from './syntax.js';

const dialog = document.getElementById('preview');
const title = document.getElementById('preview-title');
const body = document.getElementById('preview-body');
const download = document.getElementById('preview-download');
const tools = dialog.querySelector('.preview-tools');
const find = document.getElementById('preview-find');
const wrap = document.getElementById('preview-wrap');
const sourceMode = document.getElementById('preview-source');
const search = document.getElementById('preview-search');
const searchInput = search.querySelector('input');
const searchResult = search.querySelector('output');
const resize = document.getElementById('preview-resize');
const desktop = window.matchMedia('(min-width: 46.01rem) and (pointer: fine)');
const maxText = 2 * 1024 * 1024;
let preview;
let readerEditor;
let editorModule;
let wrapLines = false;
let preferSource = false;
let matchOffset = -1;
let request;
let items = [];
let index = 0;

export function openPreview(item, entries) {
  items = entries.filter(entry => !entry.is_dir);
  index = items.indexOf(item);
  if (index < 0) return;
  showItem();
  dialog.showModal();
  resize.setAttribute('aria-valuenow', String(Math.round(dialog.getBoundingClientRect().width / innerWidth * 100)));
}

export function closePreview() {
  if (dialog.open) dialog.close();
}

function step(delta) {
  const target = index + delta;
  if (target >= 0 && target < items.length) {
    index = target;
    showItem();
  }
}

function showItem() {
  const item = items[index];
  request?.abort();
  clearPreview();
  const controller = new AbortController();
  request = controller;
  title.textContent = item.name;
  download.href = item.download;
  void showText(item, controller.signal);
}

async function showText(item, signal) {
  showMessage('Loading preview…');
  try {
    const response = await fetch(item.content, { signal, headers: { Range: `bytes=0-${maxText}` } });
    if (!response.ok) {
      await response.body?.cancel();
      throw new Error('Could not load the preview.');
    }

    const reader = response.body?.getReader();
    const decoder = new TextDecoder();
    const chunks = [];
    let bytes = 0;
    let truncated = false;
    if (reader) {
      try {
        while (true) {
          const chunk = await reader.read();
          if (chunk.done) break;
          const remaining = maxText - bytes;
          if (chunk.value.byteLength > remaining) {
            chunks.push(decoder.decode(chunk.value.subarray(0, remaining), { stream: true }));
            truncated = true;
            await reader.cancel();
            break;
          }
          bytes += chunk.value.byteLength;
          chunks.push(decoder.decode(chunk.value, { stream: true }));
        }
      } finally {
        reader.releaseLock();
      }
    }

    signal.throwIfAborted();
    const source = chunks.join('') + (truncated ? '' : decoder.decode());
    if (!source) {
      showMessage('This file is empty.');
      return;
    }
    preview = { item, text: source, signal, truncated };
    tools.hidden = false;
    sourceMode.disabled = false;
    sourceMode.hidden = !desktop.matches;
    renderPreview(false);
    if (preferSource && desktop.matches) void openSource();
  } catch (error) {
    if (!signal.aborted) showMessage(error.message);
  }
}

function clearMatch() {
  CSS.highlights?.delete('preview-match');
  matchOffset = -1;
  searchResult.textContent = '';
}

function closeSearch() {
  search.hidden = true;
  find.setAttribute('aria-expanded', 'false');
  searchInput.value = '';
  clearMatch();
}

function clearPreview() {
  readerEditor?.dispose();
  readerEditor = undefined;
  preview = undefined;
  tools.hidden = true;
  closeSearch();
}

function renderPreview(focus = false) {
  readerEditor?.dispose();
  readerEditor = undefined;
  sourceMode.setAttribute('aria-pressed', 'false');
  body.replaceChildren();

  if (preview.truncated) {
    const notice = document.createElement('p');
    notice.className = 'preview-notice muted';
    notice.textContent = 'Showing the first 2 MiB. Download the file to read the rest.';
    body.append(notice);
  }

  const container = document.createElement('div');
  container.className = 'preview-code';
  container.toggleAttribute('data-wrap', wrapLines);
  const lines = preview.text.split('\n', 10001).length;
  if (lines <= 10000) {
    const numbers = document.createElement('div');
    numbers.className = 'preview-line-numbers';
    numbers.setAttribute('aria-hidden', 'true');
    numbers.textContent = Array.from({ length: lines }, (_, index) => index + 1).join('\n');
    container.append(numbers);
  }
  const pre = document.createElement('pre');
  const code = document.createElement('code');
  pre.tabIndex = 0;
  code.textContent = preview.text;
  pre.append(code);
  container.append(pre);
  body.append(container);
  highlightCode(code, preview.item.name, preview.text, preview.signal, highlightMatch);
  if (focus) pre.focus();
}

function loadEditor() {
  if (!editorModule) {
    const stylesheet = document.createElement('link');
    stylesheet.rel = 'stylesheet';
    stylesheet.href = new URL('./monaco-editor.css', import.meta.url);
    const styles = new Promise((resolve, reject) => {
      stylesheet.onload = resolve;
      stylesheet.onerror = reject;
    });
    document.head.append(stylesheet);
    editorModule = Promise.all([import('./monaco-editor.js'), styles])
      .then(([module]) => module)
      .catch(error => {
        stylesheet.remove();
        editorModule = undefined;
        throw error;
      });
  }
  return editorModule;
}

async function openSource() {
  const current = preview;
  sourceMode.disabled = true;
  try {
    const { createSourceEditor } = await loadEditor();
    if (current !== preview || !dialog.open || !preferSource || !desktop.matches) return;
    closeSearch();
    const container = document.createElement('div');
    container.className = 'preview-monaco';
    const plain = body.querySelector('.preview-code');
    plain.after(container);
    try {
      readerEditor = createSourceEditor(container, current.item.name, current.text, wrapLines);
    } catch (error) {
      container.remove();
      throw error;
    }
    plain.remove();
    body.querySelector('.preview-editor-message')?.remove();
    sourceMode.setAttribute('aria-pressed', 'true');
    readerEditor.focus();
  } catch {
    if (current !== preview || !dialog.open) return;
    preferSource = false;
    if (!body.querySelector('.preview-editor-message')) {
      const message = document.createElement('p');
      message.className = 'preview-editor-message';
      message.setAttribute('role', 'status');
      message.textContent = 'Could not load source mode.';
      body.prepend(message);
    }
  } finally {
    if (current === preview) sourceMode.disabled = false;
  }
}

function openFind() {
  if (readerEditor) {
    readerEditor.find();
    return;
  }
  search.hidden = false;
  find.setAttribute('aria-expanded', 'true');
  searchInput.focus();
  searchInput.select();
}

function findNext(refocus = false) {
  const query = searchInput.value;
  if (!query || !preview) return;
  let next = preview.text.indexOf(query, matchOffset + 1);
  if (next < 0) next = preview.text.indexOf(query);
  matchOffset = next;
  searchResult.textContent = next < 0 ? 'No matches' : 'Match found';
  highlightMatch(refocus);
}

function highlightMatch(refocus = false) {
  CSS.highlights?.delete('preview-match');
  if (matchOffset < 0) return;
  const code = body.querySelector('code');
  const walker = document.createTreeWalker(code, NodeFilter.SHOW_TEXT);
  const range = document.createRange();
  let offset = 0;
  const end = matchOffset + searchInput.value.length;
  let started = false;
  for (let node = walker.nextNode(); node; node = walker.nextNode()) {
    const after = offset + node.length;
    if (!started && matchOffset < after) {
      range.setStart(node, matchOffset - offset);
      started = true;
    }
    if (started && end <= after) {
      range.setEnd(node, end - offset);
      const scroller = code.closest('.preview-code');
      const box = scroller.getBoundingClientRect();
      const match = range.getBoundingClientRect();
      scroller.scrollBy(match.left < box.left || match.right > box.right ? match.left - box.left - 48 : 0,
        match.top - box.top - scroller.clientHeight / 3);
      if (CSS.highlights && typeof Highlight === 'function') {
        CSS.highlights.set('preview-match', new Highlight(range));
      } else if (refocus) {
        const selection = window.getSelection();
        scroller.querySelector('pre').focus();
        selection.removeAllRanges();
        selection.addRange(range);
      }
      break;
    }
    offset = after;
  }
}

function resizeDrawer(width) {
  const minimum = Math.min(384, innerWidth * .55);
  const maximum = innerWidth * .9;
  const value = Math.min(maximum, Math.max(minimum, width));
  dialog.style.setProperty('--preview-width', `${value}px`);
  resize.setAttribute('aria-valuenow', String(Math.round(value / innerWidth * 100)));
}

find.addEventListener('click', openFind);
wrap.addEventListener('click', () => {
  wrapLines = !wrapLines;
  wrap.setAttribute('aria-pressed', String(wrapLines));
  readerEditor?.wrap(wrapLines);
  body.querySelector('.preview-code')?.toggleAttribute('data-wrap', wrapLines);
});
sourceMode.addEventListener('click', () => {
  preferSource = !readerEditor;
  if (preferSource) void openSource();
  else renderPreview(true);
});
searchInput.addEventListener('input', () => {
  clearMatch();
  findNext();
});
search.addEventListener('submit', event => {
  event.preventDefault();
  findNext(true);
});
document.getElementById('preview-search-close').addEventListener('click', () => {
  closeSearch();
  find.focus();
});
desktop.addEventListener('change', () => {
  sourceMode.hidden = !desktop.matches;
  if (!desktop.matches && readerEditor && preview) renderPreview();
});
resize.addEventListener('pointerdown', event => {
  if (event.button !== 0) return;
  resize.setPointerCapture(event.pointerId);
});
resize.addEventListener('pointermove', event => {
  if (resize.hasPointerCapture(event.pointerId)) resizeDrawer(innerWidth - event.clientX);
});
resize.addEventListener('keydown', event => {
  if (event.key !== 'ArrowLeft' && event.key !== 'ArrowRight') return;
  event.preventDefault();
  event.stopPropagation();
  resizeDrawer(dialog.getBoundingClientRect().width + (event.key === 'ArrowLeft' ? 32 : -32));
});

function showMessage(message) {
  const status = document.createElement('p');
  status.className = 'preview-message muted';
  status.setAttribute('role', 'status');
  status.textContent = message;
  body.replaceChildren(status);
}

document.getElementById('preview-close').addEventListener('click', closePreview);
dialog.addEventListener('close', () => {
  if (dialog.open) return;
  request?.abort();
  clearPreview();
  body.replaceChildren();
});
dialog.addEventListener('click', event => {
  if (event.target === dialog) dialog.close();
});
dialog.addEventListener('keydown', event => {
  if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 'f' && preview) {
    if (readerEditor && event.target.closest('.monaco-editor')) return;
    event.preventDefault();
    openFind();
    return;
  }
  if (event.key === 'Escape' && !search.hidden) {
    event.preventDefault();
    closeSearch();
    find.focus();
    return;
  }
  if (event.target.closest('input, pre, .monaco-editor')) return;
  if (event.key === 'ArrowLeft' || event.key === 'ArrowRight') {
    event.preventDefault();
    step(event.key === 'ArrowLeft' ? -1 : 1);
  }
});
