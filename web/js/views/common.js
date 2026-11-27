// What the pages share: the header, rows of songs, album tiles, the letter index, menus of actions,
// and the empty and loading states.

import { $, h, icon, setText, phone, onLongPress } from '../dom.js';
import { art, setArt } from '../ui/art.js';
import { openMenu, menuHead } from '../ui/menu.js';
import { toast } from '../ui/toast.js';
import { VirtualList } from '../ui/virtual-list.js';
import { lib, albumArt } from '../library.js';
import { player, playTracks, shuffleTracks, insertTracks } from '../player.js';
import { back as goBack, go, link } from '../router.js';
import { clock, count } from '../format.js';

export const scroller = () => $('main');

/* ---------- The page and its header ---------- */

// title: the page's name, large at the top and small in the bar once that's scrolled away.
// back: where Back goes when there's no history to go back through (root: a section, whose Back
// only a phone shows, the sidebar being there wider). actions: buttons at the right.
export function page({ title, back, root = false, actions = [], large = true, cls }) {
  const barTitle = h('p.page-bar-title', null, title);
  const bar = h('header.page-bar', null,
    back ? h('button.icon-btn.back-btn', { type: 'button', 'aria-label': 'Back', class: root ? 'root' : null, onclick: () => goBack(back) }, icon('back')) : null,
    back && !root ? null : h('span.bar-gap'),
    barTitle,
    h('div.page-actions', null, actions));
  const el = h('div.page', { class: cls }, bar);
  let head = null;
  if (large) {
    head = h('div.page-head', null, h('h1.page-title', null, title));
    el.append(head);
    watchTitle(bar, head);
  }
  return { el, bar, head, barTitle };
}

// The bar's own title shows once `target` (the large title, a hero) has scrolled under it.
export function watchTitle(bar, target) {
  const io = new IntersectionObserver(([e]) => {
    bar.classList.toggle('scrolled', !e.isIntersecting && e.boundingClientRect.top < 80);
  }, { root: scroller(), rootMargin: '-56px 0px 0px 0px' });
  io.observe(target);
  return io;
}

export function sectionHead(title, more) {
  return h('div.section-head', null, h('h2', null, title), more || null);
}

export function empty({ iconName = 'song', title, text, action }) {
  return h('div.empty', null,
    h('div.empty-icon', null, icon(iconName)),
    h('h2', null, title),
    text ? h('p', null, text) : null,
    action || null);
}

export function skeletonGrid(n = 12) {
  return h('div.grid.skeleton', { 'aria-hidden': 'true' },
    Array.from({ length: n }, () => h('div.tile', null, h('span.art'), h('span.sk-line'), h('span.sk-line.short'))));
}

export function skeletonRows(n = 10) {
  return h('div.rows.skeleton', { 'aria-hidden': 'true' },
    Array.from({ length: n }, () => h('div.row', null, h('span.art'), h('span.sk-text', null, h('span.sk-line'), h('span.sk-line.short')))));
}

// When the library isn't there to show: loading, scanning, no card, or a failure.
export function libraryState() {
  const info = player.info?.library;
  if (lib.loaded && lib.tracks.length) return null;
  if (info?.state === 'none') {
    return empty({ iconName: 'card', title: 'No Card in the Q2', text: 'Put a microSD card with music in the Q2, and its library shows here.' });
  }
  if (info?.state === 'scanning' || (lib.loaded && !lib.tracks.length && info?.state !== 'ready')) {
    return scanningNote(info);
  }
  if (lib.loaded && !lib.tracks.length) {
    return empty({ iconName: 'song', title: 'No Music Yet', text: 'Deck found no songs on the card. Copy music to it, then rescan in Settings.' });
  }
  if (lib.error && !lib.loaded) {
    return empty({ iconName: 'warn', title: "The Library Didn't Load", text: lib.error,
      action: h('button.btn.tinted', { type: 'button', onclick: () => import('../library.js').then((m) => m.loadLibrary()) }, icon('refresh'), 'Try Again') });
  }
  return null;
}

export function scanningNote(info) {
  const total = info?.total || 0;
  const done = info?.scanned || 0;
  const bar = h('div.progress', null, h('div.progress-fill'));
  bar.firstChild.style.transform = `scaleX(${total ? Math.min(1, done / total) : 0.04})`;
  return h('div.empty.scanning', null,
    h('div.empty-icon', null, icon('library')),
    h('h2', null, 'Reading the Card'),
    h('p', null, total ? `${done.toLocaleString()} of ${count(total, 'song')}` : 'Looking for music…'),
    bar);
}

/* ---------- Playing what's picked ---------- */

function canPlay() {
  if (player.canPlay) return true;
  toast("This Q2 Pod can't play from Deck yet. Update Q2 Pod to play from here.", 'warn', 4200);
  return false;
}

export const idsOf = (indices) => indices.map((i) => lib.tracks[i].id);

export function playList(indices, start = 0) {
  if (canPlay()) playTracks(idsOf(indices), start);
}
export function shuffleList(indices) {
  if (canPlay()) shuffleTracks(idsOf(indices));
}
export function queueList(indices, where) {
  if (canPlay()) insertTracks(idsOf(indices), where);
}

export function playButtons(indices) {
  return h('div.play-row', null,
    h('button.btn.tinted', { type: 'button', onclick: () => playList(indices, 0), disabled: !indices.length }, icon('play'), 'Play'),
    h('button.btn.tinted', { type: 'button', onclick: () => shuffleList(indices), disabled: !indices.length }, icon('shuffle'), 'Shuffle'));
}

/* ---------- Menus of actions ---------- */

export function trackMenu(ti, anchor, extra = []) {
  const t = lib.tracks[ti];
  if (!t) return;
  const al = lib.albums[t.al];
  const artist = al && lib.artistById.get(al.artistId);
  const head = menuHead(art(null, { url: albumArt(al), size: 48, id: al?.id, name: al?.title, lazy: false }), t.t, [t.a, al?.title].filter(Boolean).join(' — '));
  openMenu({
    anchor,
    head,
    items: [
      { label: 'Play', icon: 'play', run: () => playList([ti]) },
      { label: 'Play Next', icon: 'play-next', run: () => queueList([ti], 'next') },
      { label: 'Add to Queue', icon: 'add-queue', run: () => queueList([ti], 'end') },
      ...extra,
      '-',
      al ? { label: 'Go to Album', icon: 'album', run: () => go(link('album', al.id)) } : null,
      artist ? { label: 'Go to Artist', icon: 'artist', run: () => go(link('artist', artist.id)) } : null,
    ],
  });
}

export function albumMenu(ai, anchor) {
  const al = lib.albums[ai];
  if (!al) return;
  const artist = lib.artistById.get(al.artistId);
  openMenu({
    anchor,
    head: menuHead(art(null, { url: albumArt(al), size: 48, id: al.id, name: al.title, lazy: false }), al.title, al.artist),
    items: [
      { label: 'Play', icon: 'play', run: () => playList(al.tracks) },
      { label: 'Shuffle', icon: 'shuffle', run: () => shuffleList(al.tracks) },
      { label: 'Play Next', icon: 'play-next', run: () => queueList(al.tracks, 'next') },
      { label: 'Add to Queue', icon: 'add-queue', run: () => queueList(al.tracks, 'end') },
      '-',
      artist ? { label: 'Go to Artist', icon: 'artist', run: () => go(link('artist', artist.id)) } : null,
    ],
  });
}

// A sort button: a menu of orders, the one in use checked.
export function sortButton(options, currentValue, pick) {
  const b = h('button.icon-btn.tint-btn', { type: 'button', 'aria-label': 'Sort', 'aria-haspopup': 'menu', title: 'Sort' }, icon('sort'));
  b.addEventListener('click', () => openMenu({
    anchor: b,
    items: [{ title: 'Sort By' }, ...options.map((o) => ({ label: o.label, checked: o.value === currentValue(), run: () => pick(o.value) }))],
  }));
  return b;
}

export function moreButton(label, run) {
  const b = h('button.icon-btn.tint-btn', { type: 'button', 'aria-label': label, 'aria-haspopup': 'menu' }, icon('more'));
  b.addEventListener('click', () => run(b));
  return b;
}

/* ---------- Rows of songs ---------- */

export const nowId = () => player.state?.track?.id ?? null;

// A row of a song. mode: 'art' (its album's picture), 'number' (its track number: an album's list).
export function trackRow(mode = 'art') {
  const lead = mode === 'number' ? h('span.num.tnum') : h('span.art');
  const title = h('span.row-title');
  const sub = h('span.row-sub');
  const dur = h('span.row-dur.tnum');
  const main = h('button.row-main', { type: 'button' }, lead, h('span.row-text', null, title, sub), dur);
  const more = h('button.row-more.icon-btn', { type: 'button', 'aria-label': 'More', 'aria-haspopup': 'menu' }, icon('more'));
  const row = h('div.row.track', { role: 'listitem', class: mode === 'number' ? 'numbered' : null }, main, more);
  row._parts = { lead, title, sub, dur, main, more, mode };
  return row;
}

// A song into a row. sub: the line under the title (artist — album, or the artist alone).
export function fillTrack(row, ti, { sub, number } = {}) {
  const t = lib.tracks[ti];
  const p = row._parts;
  row._ti = ti;
  row.dataset.tid = t.id;
  row.classList.toggle('playing', t.id === nowId());
  if (p.mode === 'number') setText(p.lead, String(number ?? t.n ?? ''));
  else {
    const al = lib.albums[t.al];
    setArt(p.lead, { url: albumArt(al), size: 44, id: al?.id, name: al?.title, lazy: false });
  }
  setText(p.title, t.t);
  setText(p.sub, sub ?? [t.a, lib.albums[t.al]?.title].filter(Boolean).join(' — '));
  p.sub.hidden = !p.sub.textContent;
  setText(p.dur, t.ms ? clock(t.ms) : '');
  p.main.setAttribute('aria-label', `${t.t}, ${t.a || ''}`);
  p.more.setAttribute('aria-label', `More for ${t.t}`);
}

// Tap to play from there, ⋯ or a right click or a long press for the menu. list(): the song
// indices the row's index points into, played as a whole from it.
export function wireTrackRows(box, list) {
  box.addEventListener('click', (e) => {
    const row = e.target.closest('.row.track');
    if (!row || row._ti == null) return;
    if (e.target.closest('.row-more')) {
      trackMenu(row._ti, e.target.closest('.row-more'));
      return;
    }
    if (e.target.closest('.row-main')) {
      const l = list();
      const at = row._at ?? l.indexOf(row._ti);
      playList(l, Math.max(0, at));
    }
  });
  box.addEventListener('contextmenu', (e) => {
    const row = e.target.closest('.row.track');
    if (!row || row._ti == null) return;
    e.preventDefault();
    trackMenu(row._ti, e);
  });
  onLongPress(box, (e, target) => {
    const row = target.closest?.('.row.track');
    if (row && row._ti != null) trackMenu(row._ti, e);
  });
}

// The playing song's row marked wherever it's on screen.
export function markPlaying(root = document) {
  const id = nowId();
  for (const row of root.querySelectorAll('.row.track.playing')) if (row.dataset.tid !== id) row.classList.remove('playing');
  if (id) for (const row of root.querySelectorAll(`.row.track[data-tid="${CSS.escape(id)}"]`)) row.classList.add('playing');
}

export const rowHeight = () => (phone.matches ? 64 : 56);

// A virtual list of songs. Returns { el, list } with list the VirtualList.
export function songList(indices, { sub, mode = 'art', numbers } = {}) {
  const box = h('div.rows.vlist', { role: 'list' });
  const vl = new VirtualList({
    scroller: scroller(),
    box,
    count: indices.length,
    height: rowHeight(),
    create: () => trackRow(mode),
    render: (el, i) => fillTrack(el, indices[i], { sub: sub?.(indices[i]), number: numbers?.(i) }),
  });
  wireTrackRows(box, () => indices);
  return { el: box, list: vl };
}

/* ---------- Album tiles ---------- */

export function albumTile() {
  const a = h('span.art');
  const title = h('span.tile-title');
  const sub = h('span.tile-sub');
  const linkEl = h('a.tile-link', { href: '#/' }, h('span.tile-art', null, a), title, sub);
  const playBtn = h('button.tile-play', { type: 'button', 'aria-label': 'Play' }, icon('play'));
  const moreBtn = h('button.tile-more', { type: 'button', 'aria-label': 'More', 'aria-haspopup': 'menu' }, icon('more'));
  const tile = h('div.tile', { role: 'listitem' }, linkEl, h('span.tile-hover', null, playBtn, moreBtn));
  tile._parts = { a, title, sub, linkEl, playBtn, moreBtn };
  return tile;
}

export function fillAlbum(tile, ai, { sub, size = 192 } = {}) {
  const al = lib.albums[ai];
  const p = tile._parts;
  tile._ai = ai;
  p.linkEl.href = link('album', al.id);
  setArt(p.a, { url: albumArt(al), size, id: al.id, name: al.title, lazy: false });
  setText(p.title, al.title);
  setText(p.sub, sub ? sub(al) : al.artist);
  p.linkEl.setAttribute('aria-label', `${al.title}, ${al.artist}`);
  p.playBtn.setAttribute('aria-label', `Play ${al.title}`);
  p.moreBtn.setAttribute('aria-label', `More for ${al.title}`);
}

export function wireAlbumTiles(box) {
  box.addEventListener('click', (e) => {
    const tile = e.target.closest('.tile');
    if (!tile || tile._ai == null) return;
    if (e.target.closest('.tile-play')) playList(lib.albums[tile._ai].tracks);
    else if (e.target.closest('.tile-more')) albumMenu(tile._ai, e.target.closest('.tile-more'));
  });
  box.addEventListener('contextmenu', (e) => {
    const tile = e.target.closest('.tile');
    if (!tile || tile._ai == null) return;
    e.preventDefault();
    albumMenu(tile._ai, e);
  });
  onLongPress(box, (e, target) => {
    const tile = target.closest?.('.tile');
    if (tile && tile._ai != null) albumMenu(tile._ai, e);
  });
}

// Grid geometry for the width it has: columns, the tile's width, the row's height.
export function gridGeometry(width) {
  const small = width < 520;
  const gap = small ? 14 : 20;
  const min = small ? 140 : width < 900 ? 160 : 176;
  const cols = Math.max(2, Math.floor((width + gap) / (min + gap)));
  const tile = (width - gap * (cols - 1)) / cols;
  return { cols, gap, tile, rowH: Math.round(tile + (small ? 50 : 54) + gap) };
}

// A virtual grid of albums, as wide as its box. sub(album): the line under the title.
export function albumGrid(indices, { sub } = {}) {
  const box = h('div.vgrid', { role: 'list' });
  let geo = null;
  let width = 0;
  const vl = new VirtualList({
    scroller: scroller(),
    box,
    count: 0,
    height: 1,
    create: () => h('div.grid-row'),
    render: (row, r) => {
      const from = r * geo.cols;
      const tiles = [...row.children];
      for (let c = 0; c < geo.cols; c++) {
        const ai = indices[from + c];
        let tile = tiles[c];
        if (ai == null) {
          if (tile) tile.hidden = true;
          continue;
        }
        if (!tile) row.append(tile = albumTile());
        tile.hidden = false;
        fillAlbum(tile, ai, { sub, size: geo.tile });
      }
      for (let c = geo.cols; c < tiles.length; c++) tiles[c].remove();
      row.style.gridTemplateColumns = `repeat(${geo.cols}, minmax(0, 1fr))`;
      row.style.columnGap = `${geo.gap}px`;
    },
  });
  const layout = () => {
    const w = box.clientWidth;
    if (!w || w === width) return;
    width = w;
    geo = gridGeometry(w);
    vl.setCount(Math.ceil(indices.length / geo.cols), geo.rowH);
  };
  const ro = new ResizeObserver(layout);
  ro.observe(box);
  wireAlbumTiles(box);
  return {
    el: box,
    list: vl,
    layout,
    // The row an album index (in `indices`) is on: for the letter index.
    rowOf: (at) => (geo ? Math.floor(at / geo.cols) : 0),
    destroy() { ro.disconnect(); vl.destroy(); },
  };
}

// A plain grid of albums (an artist's few): not virtual, pictures loaded as they near the screen.
export function albumGridSmall(indices, { sub } = {}) {
  const box = h('div.grid', { role: 'list' });
  for (const ai of indices) {
    const tile = albumTile();
    fillAlbum(tile, ai, { sub });
    box.append(tile);
  }
  wireAlbumTiles(box);
  return box;
}

/* ---------- The letter index ---------- */

// stops: [{ letter, at }]; jump(at) scrolls the list there. Drag along it on a touch screen.
export function letterIndex(stops, jump) {
  const LETTERS = ['#', ...'ABCDEFGHIJKLMNOPQRSTUVWXYZ'];
  const have = new Map(stops.map((s) => [s.letter, s.at]));
  const bubble = h('div.index-bubble', { 'aria-hidden': 'true' });
  const el = h('div.letter-index', { role: 'navigation', 'aria-label': 'Jump to letter' },
    LETTERS.map((l) => h('button', { type: 'button', tabindex: '-1', 'aria-label': `Jump to ${l}`, dataset: { l }, disabled: !have.has(l) }, l)), bubble);
  let last = null;
  const pick = (l) => {
    if (l === last) return;
    last = l;
    // A letter with nothing under it goes to the next one that has.
    let at = have.get(l);
    if (at == null) {
      const i = LETTERS.indexOf(l);
      for (let k = i + 1; k < LETTERS.length && at == null; k++) at = have.get(LETTERS[k]);
    }
    if (at == null) return;
    setText(bubble, l);
    bubble.classList.add('on');
    navigator.vibrate?.(4);
    jump(at);
  };
  const at = (e) => {
    const r = el.getBoundingClientRect();
    const f = Math.max(0, Math.min(0.999, (e.clientY - r.top) / r.height));
    return LETTERS[Math.floor(f * LETTERS.length)];
  };
  el.addEventListener('pointerdown', (e) => {
    e.preventDefault();
    el.setPointerCapture(e.pointerId);
    el.classList.add('active');
    last = null;
    pick(at(e));
  });
  el.addEventListener('pointermove', (e) => { if (el.hasPointerCapture(e.pointerId)) pick(at(e)); });
  const end = () => {
    el.classList.remove('active');
    bubble.classList.remove('on');
  };
  el.addEventListener('pointerup', end);
  el.addEventListener('pointercancel', end);
  return el;
}

// The sticky bar's height: a row scrolled to the top sits under it.
export const pad = () => document.querySelector('.page-bar')?.offsetHeight ?? 52;

