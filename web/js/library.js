// The library: the Q2's whole index, kept in IndexedDB by its ETag so the page opens with it at
// once, fetched again only when it changed. Albums, artists and genres are linked up here, and the
// sorted orders the views ask for are worked out once each.

import { getJSON, request, ApiError } from './api.js';
import { sortKey, letterOf } from './search-core.js';

const listeners = new Set();

export const lib = {
  loaded: false,      // there's an index to show (from the cache or the Q2)
  fresh: false,       // it's the Q2's current one
  error: null,
  etag: '',
  data: null,         // { artists, albums, tracks } as the API sends them
  albums: [],
  artists: [],
  tracks: [],
  genres: [],
  trackById: new Map(),
  albumById: new Map(),
  artistById: new Map(),
  genreByKey: new Map(),
  sorted: new Map(),
  version: 0,
  onChange(fn) {
    listeners.add(fn);
    return () => listeners.delete(fn);
  },
};

/* ---------- IndexedDB ---------- */

function idb() {
  return new Promise((resolve, reject) => {
    const req = indexedDB.open('deck', 1);
    req.onupgradeneeded = () => req.result.createObjectStore('kv');
    req.onsuccess = () => resolve(req.result);
    req.onerror = () => reject(req.error);
  });
}

async function idbGet(key) {
  const db = await idb();
  return new Promise((resolve, reject) => {
    const req = db.transaction('kv').objectStore('kv').get(key);
    req.onsuccess = () => resolve(req.result);
    req.onerror = () => reject(req.error);
  }).finally(() => db.close());
}

async function idbPut(key, value) {
  const db = await idb();
  return new Promise((resolve, reject) => {
    const tx = db.transaction('kv', 'readwrite');
    tx.objectStore('kv').put(value, key);
    tx.oncomplete = () => resolve();
    tx.onerror = () => reject(tx.error);
  }).finally(() => db.close());
}

/* ---------- Linking up ---------- */

function build(data, etag) {
  const albums = data.albums || [];
  const artists = data.artists || [];
  const tracks = data.tracks || [];
  const albumById = new Map();
  const artistById = new Map();
  const trackById = new Map();
  albums.forEach((a, i) => {
    a.idx = i;
    a.tracks = [];
    a.ms = 0;
    a.discs = 1;
    a.key = sortKey(a.title);
    a.artistKey = sortKey(a.artist);
    albumById.set(a.id, a);
  });
  artists.forEach((a, i) => {
    a.idx = i;
    a.albums = [];
    a.songs = 0;
    a.key = sortKey(a.name);
    a.art = null;
    artistById.set(a.id, a);
  });
  tracks.forEach((t, i) => {
    trackById.set(t.id, i);
    const al = albums[t.al];
    if (al) {
      al.tracks.push(i);
      al.ms += t.ms || 0;
      if ((t.d || 1) > al.discs) al.discs = t.d;
    }
  });
  const genreByKey = new Map();
  for (const al of albums) {
    const ar = artistById.get(al.artistId);
    if (ar) {
      ar.albums.push(al.idx);
      ar.songs += al.tracks.length;
      if (!ar.art && al.art) ar.art = al.id;
    }
    const g = (al.genre || '').trim();
    if (g) {
      const key = sortKey(g) || g.toLowerCase();
      let genre = genreByKey.get(key);
      if (!genre) genreByKey.set(key, genre = { name: g, key, albums: [], songs: 0, art: null });
      genre.albums.push(al.idx);
      genre.songs += al.tracks.length;
      if (!genre.art && al.art) genre.art = al.id;
    }
  }
  // An artist's albums newest first, the way an artist's page lists them.
  for (const ar of artists) ar.albums.sort((x, y) => (albums[y].year || 0) - (albums[x].year || 0) || cmp(albums[x].key, albums[y].key));
  const genres = [...genreByKey.values()].sort((a, b) => cmp(a.key, b.key));

  Object.assign(lib, {
    loaded: true, data, etag, albums, artists, tracks, genres,
    albumById, artistById, trackById, genreByKey, sorted: new Map(),
  });
  lib.version++;
  for (const fn of listeners) fn(lib);
}

const cmp = (a, b) => (a < b ? -1 : a > b ? 1 : 0);

/* ---------- Loading ---------- */

let loading = null;

// Shows the cached index at once, then asks the Q2 whether it changed.
export function loadLibrary({ refresh = false } = {}) {
  if (loading) return loading;
  loading = (async () => {
    if (!lib.loaded) {
      try {
        const cached = await idbGet('library');
        if (cached?.text && !lib.loaded) build(JSON.parse(cached.text), cached.etag);
      } catch {
        // No IndexedDB (private mode): straight from the Q2.
      }
    }
    try {
      const headers = lib.etag && !refresh ? { 'If-None-Match': lib.etag } : {};
      const response = await request('GET', '/api/library', undefined, { headers, timeout: 60000 });
      if (response.status === 304) {
        lib.fresh = true;
        lib.error = null;
      } else if (response.ok) {
        // Kept as the text it came as: quicker to store and read back than its objects.
        const text = await response.text();
        const data = JSON.parse(text);
        const etag = response.headers.get('ETag') || data.etag || '';
        lib.fresh = true;
        lib.error = null;
        build(data, etag);
        idbPut('library', { etag, text }).catch(() => {});
      } else {
        let message = `The Q2 answered ${response.status}.`;
        try { message = (await response.json()).error || message; } catch { /* as it is */ }
        throw new ApiError(message, response.status);
      }
    } catch (error) {
      lib.error = error.message;
    }
    for (const fn of listeners) fn(lib);
  })().finally(() => { loading = null; });
  return loading;
}

export async function rescan() {
  const response = await request('POST', '/api/library/rescan');
  if (!response.ok) {
    let message = "The Q2 couldn't look at the card again.";
    try { message = (await response.json()).error || message; } catch { /* as it is */ }
    throw new ApiError(message, response.status);
  }
}

export const getInfo = () => getJSON('/api/info');

/* ---------- What the views ask for ---------- */

// URLs of pictures. The library's ETag in them lets the browser keep them for good.
const v = () => (lib.etag ? `&v=${encodeURIComponent(lib.etag.replace(/"/g, ''))}` : '');
export const albumArt = (album) => (album?.art ? `/api/art/album/${encodeURIComponent(album.id)}?${v().slice(1)}` : null);
export const albumArtById = (id) => albumArt(lib.albumById.get(id));

export function memo(key, make) {
  let value = lib.sorted.get(key);
  if (!value) lib.sorted.set(key, value = make());
  return value;
}

// Album indices in an order: artist (then year, then title), title, or year (newest first).
export function albumsBy(order) {
  return memo(`albums:${order}`, () => {
    const list = lib.albums.map((a) => a.idx);
    const A = lib.albums;
    if (order === 'title') list.sort((x, y) => cmp(A[x].key, A[y].key) || cmp(A[x].artistKey, A[y].artistKey));
    else if (order === 'year') list.sort((x, y) => (A[y].year || 0) - (A[x].year || 0) || cmp(A[x].artistKey, A[y].artistKey) || cmp(A[x].key, A[y].key));
    else list.sort((x, y) => cmp(A[x].artistKey, A[y].artistKey) || (A[x].year || 0) - (A[y].year || 0) || cmp(A[x].key, A[y].key));
    return list;
  });
}

export function artistsSorted() {
  return memo('artists', () => lib.artists.map((a) => a.idx).filter((i) => lib.artists[i].albums.length)
    .sort((x, y) => cmp(lib.artists[x].key, lib.artists[y].key)));
}

// Song indices in an order: title, artist (then album order), album (then disc and track).
export function songsBy(order) {
  return memo(`songs:${order}`, () => {
    const T = lib.tracks;
    const A = lib.albums;
    if (order === 'album') return albumsBy('title').flatMap((ai) => A[ai].tracks);
    if (order === 'artist') return albumsBy('artist').flatMap((ai) => A[ai].tracks);
    const keys = T.map((t) => sortKey(t.t));
    return T.map((_, i) => i).sort((x, y) => cmp(keys[x], keys[y]) || x - y);
  });
}

// The letters a list files under, each with its first position: the side index's stops.
export function lettersOf(list, keyOf) {
  const stops = [];
  let last = null;
  list.forEach((item, at) => {
    const l = letterOf(keyOf(item));
    if (l !== last) {
      stops.push({ letter: l, at });
      last = l;
    }
  });
  return stops;
}

export const trackByIndex = (i) => lib.tracks[i];
export const idsOf = (indices) => indices.map((i) => lib.tracks[i].id);
export const albumOfTrack = (t) => lib.albums[t.al];
