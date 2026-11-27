// Search off the page's thread: the index built once per library, each query answered in turn.

import { buildIndex, search } from './search-core.js';

let index = null;

self.onmessage = (e) => {
  const msg = e.data;
  if (msg.type === 'library') {
    index = buildIndex(msg.library);
    self.postMessage({ type: 'ready', version: msg.version });
  } else if (msg.type === 'search') {
    const result = index ? search(index, msg.query, msg.limits) : null;
    self.postMessage({ type: 'result', id: msg.id, result });
  }
};
