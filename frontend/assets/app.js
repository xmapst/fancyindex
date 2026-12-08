import { canDownloadInParts } from './download.js';
import { closePreview, openPreview } from './preview.js';
import { startTransfer } from './transfer.js';

const $ = id => document.getElementById(id);
let params = new URLSearchParams(location.search);
const siteRoot = new URL('../../', import.meta.url);

const date = new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeStyle: 'short' });
const amount = new Intl.NumberFormat(undefined, { maximumFractionDigits: 1 });
const defaultPageSize = 50;
const maxPageSize = 200;
let listingRequest;
let filterTimer;
let listing;

function element(tag, text, className) {
  const node = document.createElement(tag);
  if (text) node.textContent = text;
  if (className) node.className = className;
  return node;
}

function link(text, href, className) {
  const node = element('a', text, className);
  node.href = href;
  return node;
}

function button(text, click, className) {
  const node = element('button', text, className);
  node.type = 'button';
  node.addEventListener('click', click);
  return node;
}

function sizeLabel(bytes) {
  const units = ['B', 'KiB', 'MiB', 'GiB', 'TiB', 'PiB'];
  let unit = 0;
  while (bytes >= 1024 && unit < units.length - 1) {
    bytes /= 1024;
    unit++;
  }
  return `${amount.format(bytes)} ${units[unit]}`;
}

function directoryLink(text, href, className) {
  const anchor = link(text, href, className);
  anchor.dataset.browse = '';
  return anchor;
}

function breadcrumbs(path) {
  const nav = $('breadcrumbs');
  const parts = path.split('/').filter(Boolean);
  const root = parts.length ? directoryLink('/', siteRoot.href) : element('span', '/');
  root.setAttribute('aria-label', 'Root directory');
  if (!parts.length) root.setAttribute('aria-current', 'page');
  nav.replaceChildren(root);
  const crumbs = [];
  let href = siteRoot.href;
  for (const [index, part] of parts.entries()) {
    href += encodeURIComponent(part) + '/';
    const current = index === parts.length - 1;
    const crumb = current ? element('span', part) : directoryLink(part, href);
    crumb.title = part;
    if (current) crumb.setAttribute('aria-current', 'page');
    crumbs.push(crumb);
  }
  if (crumbs.length > 3) {
    const ancestors = element('details', '', 'crumb-menu');
    const toggle = element('summary', '…');
    toggle.setAttribute('aria-label', 'Show ancestor directories');
    const links = element('div', '', 'menu-panel');
    links.append(...crumbs.splice(0, crumbs.length - 2));
    ancestors.append(toggle, links);
    crumbs.unshift(ancestors);
  }
  crumbs.forEach((crumb, index) => {
    if (index > 0) {
      const separator = element('span', '/');
      separator.setAttribute('aria-hidden', 'true');
      nav.append(separator);
    }
    nav.append(crumb);
  });
  const title = parts.at(-1);
  $('title').hidden = !title;
  $('title').textContent = title ?? '';
  document.title = title ? `${title} · FancyIndex` : 'FancyIndex';
}

function downloadActions(item) {
  const group = element('div', '', 'actions-inner');
  const download = link('Download', item.download);
  download.setAttribute('aria-label', `Download ${item.name}`);
  group.append(download);
  if (canDownloadInParts(item.size)) {
    const menu = element('details', '', 'download-menu');
    const toggle = element('summary', '▾');
    toggle.setAttribute('aria-label', `More download options for ${item.name}`);
    const panel = element('div', '', 'menu-panel');
    panel.append(button('Parallel download', () => {
      menu.open = false;
      void startTransfer(item, sizeLabel);
    }));
    menu.append(toggle, panel);
    group.append(menu);
  }
  return group;
}

function renderFiles() {
  const visible = listing.items;
  const rows = document.createDocumentFragment();
  for (const item of visible) {
    const row = element('tr');
    const name = element('td');
    const nameContent = element('div', '', 'file-cell');
    const glyph = element('span', '', item.is_dir ? 'glyph folder' : 'glyph file');
    glyph.setAttribute('aria-hidden', 'true');
    nameContent.append(glyph, item.is_dir
      ? directoryLink(item.name, item.url, 'file-name')
      : button(item.name, () => openPreview(item, visible), 'file-name'));
    name.append(nameContent);

    const actions = element('td', '', 'row-actions');
    if (!item.is_dir) actions.append(downloadActions(item));
    row.append(
      name,
      element('td', item.is_dir ? '—' : sizeLabel(item.size), 'size'),
      element('td', item.mod_time ? date.format(new Date(item.mod_time)) : '—', 'modified'),
      actions,
    );
    rows.append(row);
  }
  $('files').replaceChildren(rows);
  $('status').hidden = visible.length > 0;
  $('status').textContent = params.has('q') ? 'No entries match your search.' : 'This directory is empty.';
}

function positiveInteger(value, fallback) {
  const number = Number(value);
  return /^\d+$/.test(value ?? '') && Number.isSafeInteger(number) && number > 0 ? number : fallback;
}

function pageLinks(limit) {
  const page = Math.floor(listing.offset / limit) + 1;
  const totalPages = Math.max(1, Math.ceil(listing.total / limit));
  function pageLink(id, target) {
    const control = $(id);
    const available = target >= 1 && target <= totalPages;
    control.setAttribute('aria-disabled', String(!available));
    if (available) {
      const query = new URLSearchParams(params);
      query.set('offset', (target - 1) * limit);
      control.href = '?' + query;
    } else {
      control.removeAttribute('href');
    }
  }
  const start = listing.items.length ? listing.offset + 1 : 0;
  const end = listing.offset + listing.items.length;
  $('page-range').textContent = `${start}–${end} / ${listing.total}`;
  pageLink('page-prev', page - 1);
  pageLink('page-next', page + 1);
  $('pages').hidden = false;
}

function updateAddress() {
  history.replaceState(null, '', location.pathname + (params.size ? '?' + params : '') + location.hash);
}

$('page-size').addEventListener('change', event => {
  params.set('limit', event.currentTarget.value);
  params.delete('offset');
  navigate('?' + params);
});
$('filter').addEventListener('input', event => {
  const search = event.currentTarget.value.trim();
  if (search) params.set('q', search);
  else params.delete('q');
  params.delete('offset');
  updateAddress();
  listingRequest?.abort();
  $('pages').hidden = true;
  clearTimeout(filterTimer);
  filterTimer = setTimeout(loadDirectory, 200);
});

function activeSort(button) {
  return button.dataset.sort === listing.sort || (button.dataset.sort === 'namedirfirst' && listing.sort === 'name');
}

const sortButtons = document.querySelectorAll('[data-sort]');
for (const sort of sortButtons) {
  sort.addEventListener('click', () => {
    if (!listing) return;
    const active = activeSort(sort);
    params.set('sort', active ? listing.sort : sort.dataset.sort);
    params.set('order', active && listing.order === 'asc' ? 'desc' : 'asc');
    params.delete('offset');
    navigate('?' + params);
  });
}

async function fetchListing(limit, offset, signal) {
  const query = new URLSearchParams({ list: '1', limit, offset });
  for (const key of ['sort', 'order', 'q']) {
    if (params.has(key)) query.set(key, params.get(key));
  }
  const response = await fetch('?' + query, { signal });
  if (response.status === 401) {
    const error = new Error('This directory requires authentication.');
    error.status = 401;
    throw error;
  }
  if (!response.ok) throw new Error(`Could not open this directory (HTTP ${response.status}).`);
  const result = await response.json();
  for (const item of result.items) {
    item.url = new URL('.' + item.url, siteRoot).href;
    if (!item.is_dir) {
      item.content = new URL('.' + item.content, siteRoot).href;
      item.download = new URL('.' + item.download, siteRoot).href;
    }
  }
  return result;
}

async function loadDirectory() {
  const controller = new AbortController();
  listingRequest = controller;
  const limit = Math.min(positiveInteger(params.get('limit'), defaultPageSize), maxPageSize);
  const requestedOffset = positiveInteger(params.get('offset'), 0);
  let offset = Math.floor(requestedOffset / limit) * limit;
  $('files').replaceChildren();
  $('status').hidden = false;
  $('status').textContent = 'Loading directory…';

  try {
    let result = await fetchListing(limit, offset, controller.signal);
    if (!result.items.length && offset > 0) {
      offset = Math.floor(Math.max(0, result.total - 1) / limit) * limit;
      result = await fetchListing(limit, offset, controller.signal);
      if (!result.items.length && offset > 0) {
        offset = 0;
        result = await fetchListing(limit, offset, controller.signal);
      }
    }
    if (controller.signal.aborted) return;
    if (params.has('offset') && params.get('offset') !== String(offset)) {
      if (offset) params.set('offset', offset);
      else params.delete('offset');
      updateAddress();
    }
    listing = result;
    const files = listing.total - listing.num_dirs;
    $('summary').textContent = `${listing.num_dirs} ${listing.num_dirs === 1 ? 'folder' : 'folders'} · ${files} ${files === 1 ? 'file' : 'files'}`;
    for (const sort of sortButtons) {
      const column = sort.closest('th');
      if (activeSort(sort)) column.setAttribute('aria-sort', listing.order === 'asc' ? 'ascending' : 'descending');
      else column.removeAttribute('aria-sort');
    }
    renderFiles();
    pageLinks(limit);
  } catch (error) {
    if (!controller.signal.aborted) {
      const status = $('status');
      status.textContent = error.message;
      if (error.status === 401) status.append(' ', link('Sign in', location.href));
    }
  }
}

function navigate(href) {
  history.pushState(null, '', href);
  syncDirectory();
}

function syncDirectory() {
  listingRequest?.abort();
  clearTimeout(filterTimer);
  params = new URLSearchParams(location.search);
  const route = decodeURIComponent(location.pathname.slice(siteRoot.pathname.length - 1).replace(/\/$/, '')) || '/';
  const pageSize = $('page-size');
  const limit = Math.min(positiveInteger(params.get('limit'), defaultPageSize), maxPageSize);
  for (const option of Array.from(pageSize.options)) {
    if (option.dataset.custom) option.remove();
  }
  if (!Array.from(pageSize.options).some(option => Number(option.value) === limit)) {
    const option = new Option(String(limit), String(limit));
    option.dataset.custom = 'true';
    pageSize.add(option);
  }
  pageSize.value = String(limit);
  $('filter').value = params.get('q') ?? '';
  $('filter').disabled = false;
  $('pages').hidden = true;
  $('summary').textContent = '';
  listing = undefined;
  breadcrumbs(route);
  void loadDirectory();
}

document.addEventListener('click', event => {
  for (const menu of document.querySelectorAll('details[open]')) {
    if (!menu.contains(event.target)) menu.open = false;
  }
  const anchor = event.target.closest('a[data-browse], #page-prev[href], #page-next[href]');
  if (!anchor || event.defaultPrevented || event.button !== 0 || event.metaKey || event.ctrlKey ||
      event.shiftKey || event.altKey) return;
  event.preventDefault();
  navigate(anchor.href);
});
document.addEventListener('keydown', event => {
  if (event.key !== 'Escape') return;
  const menu = event.target.closest('details[open]');
  if (menu) {
    menu.open = false;
    menu.querySelector('summary').focus();
  }
});
window.addEventListener('popstate', () => {
  closePreview();
  syncDirectory();
});
syncDirectory();
