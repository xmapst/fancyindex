import { copyFile } from 'node:fs/promises';
import { build } from 'esbuild';

await build({
  entryPoints: {
    'monaco-editor': 'editor/monaco-editor.js',
    'monaco-worker': 'monaco-editor/editor/editor.worker.js',
  },
  bundle: true,
  format: 'esm',
  target: 'es2022',
  minify: true,
  legalComments: 'inline',
  outdir: 'assets',
  assetNames: 'monaco-[name]',
  loader: { '.ttf': 'file' },
});

await copyFile('node_modules/monaco-editor/LICENSE', 'assets/monaco.LICENSE.txt');
await copyFile('node_modules/monaco-editor/ThirdPartyNotices.txt', 'assets/monaco.NOTICES.txt');
