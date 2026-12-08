import { editor, languages } from 'monaco-editor/editor/editor.api.js';
import '../node_modules/monaco-editor/esm/vs/base/browser/ui/codicons/codicon/codicon.css';
import 'monaco-editor/editor/contrib/clipboard/browser/clipboard.js';
import 'monaco-editor/editor/contrib/find/browser/findController.js';
import 'monaco-editor/editor/contrib/folding/browser/folding.js';
import 'monaco-editor/editor/standalone/browser/quickAccess/standaloneGotoLineQuickAccess.js';
import 'monaco-editor/languages/definitions/go/register.js';
import 'monaco-editor/languages/definitions/javascript/register.js';
import 'monaco-editor/languages/definitions/typescript/register.js';
import 'monaco-editor/languages/definitions/python/register.js';
import 'monaco-editor/languages/definitions/shell/register.js';
import 'monaco-editor/languages/definitions/css/register.js';
import 'monaco-editor/languages/definitions/html/register.js';
import 'monaco-editor/languages/definitions/xml/register.js';
import 'monaco-editor/languages/definitions/ini/register.js';
import 'monaco-editor/languages/definitions/yaml/register.js';
import 'monaco-editor/languages/definitions/markdown/register.js';
import 'monaco-editor/languages/definitions/dockerfile/register.js';
import 'monaco-editor/languages/definitions/sql/register.js';
import 'monaco-editor/languages/definitions/rust/register.js';
import { createTokenizationSupport } from 'monaco-editor/languages/features/json/tokenization.js';

globalThis.MonacoEnvironment = {
  getWorker: () => new Worker(new URL('./monaco-worker.js', import.meta.url), { type: 'module' }),
};
languages.register({ id: 'json', extensions: ['.json', '.jsonl', '.ndjson'] });
languages.setTokensProvider('json', createTokenizationSupport(true));

export function createSourceEditor(container, name, source, wrap) {
  const filename = name.toLowerCase();
  const language = languages.getLanguages().find(candidate =>
    candidate.filenames?.some(value => value.toLowerCase() === filename) ||
    candidate.extensions?.some(extension => filename.endsWith(extension))
  )?.id ?? 'plaintext';
  const model = editor.createModel(source, language);
  const view = editor.create(container, {
    model,
    readOnly: true,
    domReadOnly: true,
    automaticLayout: true,
    minimap: { enabled: false },
    wordWrap: wrap ? 'on' : 'off',
    scrollBeyondLastLine: false,
    theme: document.documentElement.dataset.theme === 'dark' ? 'vs-dark' : 'vs',
    ariaLabel: 'File source code',
  });
  return {
    focus: () => view.focus(),
    find: () => view.getAction('actions.find')?.run(),
    wrap: enabled => view.updateOptions({ wordWrap: enabled ? 'on' : 'off' }),
    dispose() {
      view.dispose();
      model.dispose();
    },
  };
}
