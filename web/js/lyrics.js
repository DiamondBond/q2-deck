// Lyrics for a song, fetched once each: { synced, lines } tidied, or null when it has none.

import { getJSON } from './api.js';
import { tidy } from './lyrics-core.js';

const cache = new Map();

export function getLyrics(id) {
  if (!id) return Promise.resolve(null);
  let p = cache.get(id);
  if (!p) {
    p = getJSON(`/api/lyrics/${encodeURIComponent(id)}`).then((data) => {
      const lines = tidy(data);
      return lines.length ? { synced: !!data.synced, lines } : null;
    }, (error) => {
      if (error.status === 404) return null;
      cache.delete(id); // a failure isn't an answer: ask again next time
      throw error;
    });
    cache.set(id, p);
    if (cache.size > 200) cache.delete(cache.keys().next().value);
  }
  return p;
}

// What's known without asking: true, false, or undefined (not fetched yet).
export function hasLyrics(id) {
  return known.get(id);
}
const known = new Map();
export async function checkLyrics(id) {
  try {
    const l = await getLyrics(id);
    known.set(id, !!l);
    return !!l;
  } catch {
    return undefined;
  }
}
