import highlight from './highlight.min.js';
import dockerfile from './highlight-dockerfile.min.js';

highlight.registerLanguage('dockerfile', dockerfile);

self.addEventListener('message', ({ data: { language, source } }) => {
  const html = highlight.highlight(source, { language, ignoreIllegals: true }).value;
  self.postMessage(html);
});
