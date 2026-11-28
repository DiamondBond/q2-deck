// The library's lists: the phone's Library page, Albums, Artists, Songs and Genres.

import { h, icon, phone } from '../dom.js';
import { art, setArt } from '../ui/art.js';
import { sortKey } from '../search-core.js';
import { lib, albumsBy, artistsSorted, songsBy, lettersOf, albumArtById } from '../library.js';
import { player } from '../player.js';
import { link } from '../router.js';
import { count, number } from '../format.js';
import { VirtualList } from '../ui/virtual-list.js';
import { page, libraryState, albumGrid, songList, letterIndex, sortButton, playButtons, scroller, pad, scanningNote } from './common.js';
import { mixtapeOn } from './mixes.js';

const pref = (key, fallback) => {
  try { return localStorage.getItem(`deck-${key}`) || fallback; } catch { return fallback; }
};
const setPref = (key, value) => {
  try { localStorage.setItem(`deck-${key}`, value); } catch { /* for this visit */ }
};

/* ---------- Library (a phone's first page) ---------- */

export function home() {
  const p = page({ title: 'Library' });
  const sections = [
    ['albums', 'album', 'Albums', () => lib.albums.length],
    ['artists', 'artist', 'Artists', () => artistsSorted().length],
    ['songs', 'song', 'Songs', () => lib.tracks.length],
    ['genres', 'genre', 'Genres', () => lib.genres.length],
    ['folders', 'folder', 'Folders', () => null],
    ['playlists', 'playlist', 'Playlists', () => null],
  ];
  const list = h('nav.section-list', { 'aria-label': 'Library' },
    sections.map(([path, ic, label, n]) => {
      const c = lib.loaded ? n() : null;
      return h('a.section-link', { href: `#/${path}` },
        icon(ic), h('span.grow', null, label), c != null ? h('span.count.tnum', null, number(c)) : null, icon('forward', 'chev'));
    }));
  p.el.append(list);
  // Mixtape's mixes, while it's on the card.
  mixtapeOn().then((on) => on && list.append(h('a.section-link', { href: '#/mixes' }, icon('mix'), h('span.grow', null, 'Mixes'), icon('forward', 'chev'))));
  const info = player.info?.library;
  if (info?.state === 'scanning') p.el.append(scanningNote(info));
  // The albums, newest first, under the sections: something to tap straight away.
  if (lib.loaded && lib.albums.length) {
    const recent = albumsBy('year').slice(0, 12);
    p.el.append(h('div.section-head', null, h('h2', null, 'Albums'), h('a.text-btn', { href: '#/albums' }, 'See All')));
    const shelf = h('div.shelf', { role: 'list' });
    for (const ai of recent) {
      const al = lib.albums[ai];
      shelf.append(h('a.shelf-tile', { href: link('album', al.id), role: 'listitem' },
        art(null, { url: albumArtById(al.id), size: 150, id: al.id, name: al.title }),
        h('span.tile-title', null, al.title), h('span.tile-sub', null, al.artist)));
    }
    p.el.append(shelf);
  }
  return { el: p.el };
}

/* ---------- Albums ---------- */

const ALBUM_SORTS = [
  { value: 'artist', label: 'Artist' },
  { value: 'title', label: 'Title' },
  { value: 'year', label: 'Year' },
];

export function albums() {
  let order = pref('albums-sort', 'artist');
  const p = page({ title: 'Albums', back: '#/', root: true });
  p.bar.querySelector('.page-actions').append(sortButton(ALBUM_SORTS, () => order, (v) => {
    order = v;
    setPref('albums-sort', v);
    draw();
  }));
  const holder = h('div.page-body');
  p.el.append(holder);
  let grid = null;
  const draw = () => {
    grid?.destroy();
    holder.replaceChildren();
    const state = libraryState();
    if (state) {
      holder.append(state);
      return;
    }
    const list = albumsBy(order);
    holder.append(h('p.page-count', null, count(list.length, 'album')));
    grid = albumGrid(list, { sub: order === 'year' ? (al) => [al.year, al.artist].filter(Boolean).join(' · ') : undefined });
    holder.append(grid.el);
    if (order !== 'year') {
      const keyOf = order === 'title' ? (ai) => lib.albums[ai].key : (ai) => lib.albums[ai].artistKey;
      holder.append(letterIndex(lettersOf(list, keyOf), (at) => grid.list.scrollTo(grid.rowOf(at), pad())));
    }
    requestAnimationFrame(() => grid?.layout());
  };
  draw();
  return { el: p.el, destroy: () => grid?.destroy() };
}

/* ---------- Artists ---------- */

export function artists() {
  const p = page({ title: 'Artists', back: '#/', root: true });
  const state = libraryState();
  if (state) {
    p.el.append(state);
    return { el: p.el };
  }
  const list = artistsSorted();
  p.el.append(h('p.page-count', null, count(list.length, 'artist')));
  const box = h('div.rows.vlist', { role: 'list' });
  const vl = new VirtualList({
    scroller: scroller(),
    box,
    count: list.length,
    height: phone.matches ? 64 : 60,
    create: () => {
      const a = h('span.art.round');
      const name = h('span.row-title');
      const sub = h('span.row-sub');
      const row = h('a.row.artist-row', { role: 'listitem', href: '#/' }, a, h('span.row-text', null, name, sub), icon('forward', 'chev'));
      row._p = { a, name, sub };
      return row;
    },
    render: (row, i) => {
      const ar = lib.artists[list[i]];
      row.href = link('artist', ar.id);
      setArt(row._p.a, { url: albumArtById(ar.art), size: 44, id: ar.id, name: ar.name, lazy: false });
      row._p.name.textContent = ar.name;
      row._p.sub.textContent = `${count(ar.albums.length, 'album')} · ${count(ar.songs, 'song')}`;
    },
  });
  p.el.append(h('div.page-body', null, box, letterIndex(lettersOf(list, (i) => lib.artists[i].key), (at) => vl.scrollTo(at, pad()))));
  return { el: p.el, destroy: () => vl.destroy() };
}

/* ---------- Songs ---------- */

const SONG_SORTS = [
  { value: 'title', label: 'Title' },
  { value: 'artist', label: 'Artist' },
  { value: 'album', label: 'Album' },
];

export function songs() {
  let order = pref('songs-sort', 'title');
  const p = page({ title: 'Songs', back: '#/', root: true });
  const holder = h('div.page-body');
  p.el.append(holder);
  p.bar.querySelector('.page-actions').append(sortButton(SONG_SORTS, () => order, (v) => {
    order = v;
    setPref('songs-sort', v);
    draw();
  }));
  let sl = null;
  const draw = () => {
    sl?.list.destroy();
    holder.replaceChildren();
    const state = libraryState();
    if (state) {
      holder.append(state);
      return;
    }
    const list = songsBy(order);
    holder.append(h('div.list-top', null, h('p.page-count', null, count(list.length, 'song')), playButtons(list)));
    sl = songList(list);
    holder.append(sl.el);
    const keyOf = order === 'title' ? (ti) => sortKey(lib.tracks[ti].t)
      : order === 'artist' ? (ti) => lib.albums[lib.tracks[ti].al]?.artistKey || '' : (ti) => lib.albums[lib.tracks[ti].al]?.key || '';
    holder.append(letterIndex(lettersOf(list, keyOf), (at) => sl.list.scrollTo(at, pad())));
  };
  draw();
  return { el: p.el, destroy: () => sl?.list.destroy() };
}

/* ---------- Genres ---------- */

export function genres() {
  const p = page({ title: 'Genres', back: '#/', root: true });
  const state = libraryState();
  if (state) {
    p.el.append(state);
    return { el: p.el };
  }
  if (!lib.genres.length) {
    p.el.append(h('div.empty', null, h('h2', null, 'No Genres'), h('p', null, "The card's songs aren't tagged with genres.")));
    return { el: p.el };
  }
  const box = h('div.genre-grid', { role: 'list' });
  for (const g of lib.genres) {
    box.append(h('a.genre-tile', { href: link('genre', g.key), role: 'listitem' },
      art(null, { url: albumArtById(g.art), size: 96, id: g.key, name: g.name }),
      h('span.genre-text', null, h('span.row-title', null, g.name), h('span.row-sub', null, `${count(g.albums.length, 'album')} · ${count(g.songs, 'song')}`))));
  }
  p.el.append(box);
  return { el: p.el };
}

export function genre(route) {
  const g = lib.genreByKey.get(route.params.key);
  const p = page({ title: g?.name || 'Genre', back: '#/genres' });
  if (!g) {
    p.el.append(libraryState() || h('div.empty', null, h('h2', null, 'Genre Not Found')));
    return { el: p.el };
  }
  const indices = g.albums.slice().sort((a, b) => {
    const A = lib.albums[a];
    const B = lib.albums[b];
    return A.artistKey < B.artistKey ? -1 : A.artistKey > B.artistKey ? 1 : (A.year || 0) - (B.year || 0);
  });
  const all = indices.flatMap((ai) => lib.albums[ai].tracks);
  p.el.append(h('div.list-top', null, h('p.page-count', null, `${count(indices.length, 'album')} · ${count(all.length, 'song')}`), playButtons(all)));
  const grid = albumGrid(indices);
  p.el.append(grid.el);
  requestAnimationFrame(() => grid.layout());
  return { el: p.el, destroy: () => grid.destroy() };
}

