const languages = {
  bash: 'bash', sh: 'bash', zsh: 'bash',
  c: 'c', h: 'c', cc: 'cpp', cpp: 'cpp', cxx: 'cpp', hpp: 'cpp', cs: 'csharp',
  css: 'css', less: 'less', scss: 'scss',
  diff: 'diff', patch: 'diff',
  dockerfile: 'dockerfile',
  go: 'go', graphql: 'graphql', gql: 'graphql',
  ini: 'ini', env: 'ini', toml: 'ini',
  java: 'java', kt: 'kotlin', kts: 'kotlin',
  js: 'javascript', cjs: 'javascript', mjs: 'javascript', jsx: 'javascript',
  ts: 'typescript', cts: 'typescript', mts: 'typescript', tsx: 'typescript',
  json: 'json', jsonl: 'json', ndjson: 'json',
  lua: 'lua', makefile: 'makefile', mk: 'makefile',
  md: 'markdown', markdown: 'markdown',
  m: 'objectivec', pl: 'perl', pm: 'perl', php: 'php',
  py: 'python', pyi: 'python', r: 'r', rb: 'ruby', rs: 'rust',
  sql: 'sql', swift: 'swift', vb: 'vbnet', wat: 'wasm',
  html: 'xml', htm: 'xml', xml: 'xml', svg: 'xml', vue: 'xml', svelte: 'xml',
  yaml: 'yaml', yml: 'yaml',
};

const maxHighlight = 256 * 1024;

export function highlightCode(code, name, source, signal, onHighlight) {
  const filename = name.toLowerCase();
  const ext = filename.slice(filename.lastIndexOf('.') + 1);
  const language = filename === 'makefile' || filename === 'dockerfile'
    ? filename
    : Object.hasOwn(languages, ext) && languages[ext];
  if (!language || signal.aborted || source.includes('\0')) return;

  const end = source.length <= maxHighlight ? source.length : source.lastIndexOf('\n', maxHighlight) + 1;
  if (!end) return;

  let worker;
  try {
    worker = new Worker(new URL('./highlight-worker.js', import.meta.url), { type: 'module' });
  } catch {
    return;
  }
  function dispose() {
    worker.terminate();
    signal.removeEventListener('abort', dispose);
  }
  signal.addEventListener('abort', dispose, { once: true });
  worker.addEventListener('error', dispose, { once: true });
  worker.addEventListener('message', event => {
    dispose();
    if (signal.aborted || !code.isConnected) return;
    // Preserve CRLF when parsing the escaped token markup as HTML.
    code.innerHTML = event.data.replaceAll('\r', '&#13;');
    if (end < source.length) code.append(source.slice(end));
    onHighlight();
  }, { once: true });
  worker.postMessage({ language, source: source.slice(0, end) });
}
