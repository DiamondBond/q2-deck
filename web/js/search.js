// Searching the library: in a worker so typing never waits on it, on the page's thread where a
// worker can't start. The latest query wins; answers to older ones are dropped.

import { lib } from './library.js';
import { buildIndex, search as searchHere } from './search-core.js';

let worker = null;
let workerVersion = -1;
let localIndex = null;
let localVersion = -1;
let seq = 0;
const waiting = new Map();

function slim() {
  // Only what search reads: the worker gets a copy, not the linked-up library.
  return {
    artists: lib.artists.map((a) => ({ name: a.name })),
    albums: lib.albums.map((a) => ({ title: a.title, artist: a.artist })),
    tracks: lib.tracks.map((t) => ({ t: t.t, a: t.a, al: t.al })),
  };
}

function ensureWorker() {
  if (worker === false) return false;
  if (!worker) {
    try {
      worker = new Worker(new URL('./search-worker.js', import.meta.url), { type: 'module' });
      worker.onmessage = (e) => {
        if (e.data.type !== 'result') return;
        const done = waiting.get(e.data.id);
        waiting.delete(e.data.id);
        done?.(e.data.result);
      };
      worker.onerror = () => {
        worker = false;
        for (const [, done] of waiting) done(null);
        waiting.clear();
      };
    } catch {
      worker = false;
      return false;
    }
  }
  if (workerVersion !== lib.version) {
    worker.postMessage({ type: 'library', library: slim(), version: lib.version });
    workerVersion = lib.version;
  }
  return true;
}

// Ready the index before the first key: called when the search page opens.
export function warmSearch() {
  if (lib.loaded) ensureWorker();
}

export function search(query, limits) {
  if (!lib.loaded) return Promise.resolve(null);
  const id = ++seq;
  if (ensureWorker()) {
    return new Promise((resolve) => {
      waiting.set(id, (result) => resolve(id === seq ? result : undefined));
      worker.postMessage({ type: 'search', id, query, limits });
    }).then((result) => result === null ? local(query, limits) : result);
  }
  return Promise.resolve(local(query, limits));
}

function local(query, limits) {
  if (localVersion !== lib.version) {
    localIndex = buildIndex(lib);
    localVersion = lib.version;
  }
  return searchHere(localIndex, query, limits);
}
