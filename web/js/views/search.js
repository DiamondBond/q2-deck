// Search: as you type, over songs, albums and artists, grouped, the best match on top, the matched
// letters in bold. Arrow keys move through the results; recent searches wait under an empty box.

import { $, h, icon, marked, phone } from '../dom.js';
import { art } from '../ui/art.js';
import { lib, albumArt, albumArtById } from '../library.js';
import { search, warmSearch } from '../search.js';
import { highlight } from '../search-core.js';
import { link, setQuery, router } from '../router.js';
import { count } from '../format.js';
import { page, empty, trackRow, fillTrack, wireTrackRows, albumTile, fillAlbum, wireAlbumTiles, playList, libraryState, sectionHead } from './common.js';

const RECENT_KEY = 'deck-recent-searches';

function recent() {
  try { return JSON.parse(localStorage.getItem(RECENT_KEY)) || []; } catch { return []; }
}
export function remember(query) {
  query = query.trim();
  if (!query) return;
  const list = [query, ...recent().filter((q) => q.toLowerCase() !== query.toLowerCase())].slice(0, 8);
  try { localStorage.setItem(RECENT_KEY, JSON.stringify(list)); } catch { /* for this visit */ }
}
function forget() {
  try { localStorage.removeItem(RECENT_KEY); } catch { /* nothing kept */ }
}

export function searchView(route) {
  const p = page({ title: 'Search', back: null });
  const input = h('input.search-in', {
    type: 'search', placeholder: 'Songs, albums, artists', autocomplete: 'off', spellcheck: 'false',
    enterkeyhint: 'search', 'aria-label': 'Search the library', 'aria-controls': 'searchResults',
  });
  const clear = h('button.search-clear', { type: 'button', 'aria-label': 'Clear', hidden: true }, icon('close'));
  const field = h('label.search-field', null, icon('search'), input, clear);
  const results = h('div.search-results', { id: 'searchResults', 'aria-live': 'polite' });
  // On a phone the box is the page's; wider, the sidebar's box is the one typed in.
  if (phone.matches) p.el.append(h('div.search-top', null, field));
  p.el.append(results);
  warmSearch();

  let query = route.query.q || '';
  let showAllSongs = false;
  input.value = query;
  const side = $('sideSearch');
  if (side && !phone.matches && side.value !== query) side.value = query;

  const onType = (value) => {
    query = value;
    showAllSongs = false;
    clear.hidden = !value;
    setQuery(value ? { q: value } : {});
    run();
  };
  input.addEventListener('input', () => onType(input.value));
  clear.addEventListener('click', () => {
    input.value = '';
    onType('');
    input.focus();
  });
  const onSide = () => {
    if (router.current.name === 'search') onType(side.value);
  };
  side?.addEventListener('input', onSide);

  const keys = (e) => {
    if (e.key === 'ArrowDown') {
      const first = results.querySelector('[data-r]');
      if (first) {
        e.preventDefault();
        first.focus();
      }
    } else if (e.key === 'Enter') {
      const first = results.querySelector('[data-r]');
      if (first) {
        e.preventDefault();
        first.click();
      }
    } else if (e.key === 'Escape' && (e.target.value)) {
      e.preventDefault();
      e.target.value = '';
      onType('');
    }
  };
  input.addEventListener('keydown', keys);
  side?.addEventListener('keydown', keys);
  results.addEventListener('keydown', (e) => {
    if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return;
    const all = [...results.querySelectorAll('[data-r]')];
    const at = all.indexOf(document.activeElement.closest?.('[data-r]') ?? document.activeElement);
    if (at < 0) return;
    e.preventDefault();
    if (e.key === 'ArrowUp' && at === 0) {
      (phone.matches ? input : side)?.focus();
      return;
    }
    all[Math.max(0, Math.min(all.length - 1, at + (e.key === 'ArrowDown' ? 1 : -1)))].focus();
  });
  results.addEventListener('click', (e) => {
    if (e.target.closest('[data-r], .row-main, .tile-link')) remember(query);
  });

  async function run() {
    const q = query;
    if (!q.trim()) {
      drawRecent();
      return;
    }
    const state = libraryState();
    if (state) {
      results.replaceChildren(state);
      return;
    }
    const result = await search(q, { songs: showAllSongs ? 200 : 50, albums: 24, artists: 12 });
    if (result === undefined || q !== query) return; // a later key's answer is on its way
    if (!result) return;
    draw(result);
  }

  function drawRecent() {
    const list = recent();
    if (!list.length) {
      results.replaceChildren(empty({ iconName: 'search', title: 'Search Your Library', text: lib.loaded ? `${count(lib.tracks.length, 'song')}, ${count(lib.albums.length, 'album')} and ${count(lib.artists.length, 'artist')} on the card.` : 'Songs, albums and artists on the card.' }));
      return;
    }
    results.replaceChildren(
      sectionHead('Recent Searches', h('button.text-btn', { type: 'button', onclick: () => { forget(); drawRecent(); } }, 'Clear')),
      h('div.rows.recent', { role: 'list' }, list.map((q) => h('button.row.recent-row', { type: 'button', role: 'listitem', 'data-r': '', onclick: () => {
        input.value = q;
        if (side) side.value = q;
        onType(q);
      } }, icon('search'), h('span.row-title', null, q)))));
  }

  function draw(r) {
    const frag = document.createDocumentFragment();
    if (!r.top) {
      results.replaceChildren(empty({ iconName: 'search', title: 'No Results', text: `Nothing on the card matches “${query.trim()}”. Check the spelling or try fewer words.` }));
      return;
    }
    frag.append(topResult(r.top));

    if (r.songs.total) {
      const songs = r.songs.items.map((x) => x.i);
      const shown = showAllSongs ? songs : songs.slice(0, phone.matches ? 5 : 8);
      const more = r.songs.total > shown.length ? h('button.text-btn', { type: 'button', onclick: () => { showAllSongs = true; run(); } }, 'See All') : null;
      frag.append(sectionHead(`Songs${r.songs.total > 8 ? ` · ${r.songs.total.toLocaleString()}` : ''}`, more));
      const box = h('div.rows.result-songs', { role: 'list' });
      for (const ti of shown) {
        const row = trackRow('art');
        fillTrack(row, ti);
        const t = lib.tracks[ti];
        row._parts.title.replaceChildren(marked(t.t, highlight(t.t, query)));
        const sub = [t.a, lib.albums[t.al]?.title].filter(Boolean).join(' — ');
        row._parts.sub.replaceChildren(marked(sub, highlight(sub, query)));
        row._parts.main.dataset.r = '';
        box.append(row);
      }
      wireTrackRows(box, () => shown);
      frag.append(box);
    }

    if (r.albums.total) {
      frag.append(sectionHead('Albums'));
      const grid = h('div.result-albums', { role: 'list' });
      for (const { i } of r.albums.items) {
        const tile = albumTile();
        fillAlbum(tile, i);
        const al = lib.albums[i];
        tile._parts.title.replaceChildren(marked(al.title, highlight(al.title, query)));
        tile._parts.sub.replaceChildren(marked(al.artist, highlight(al.artist, query)));
        tile._parts.linkEl.dataset.r = '';
        grid.append(tile);
      }
      wireAlbumTiles(grid);
      frag.append(grid);
    }

    if (r.artists.total) {
      frag.append(sectionHead('Artists'));
      frag.append(h('div.rows', { role: 'list' }, r.artists.items.map(({ i }) => {
        const ar = lib.artists[i];
        return h('a.row.artist-row', { href: link('artist', ar.id), role: 'listitem', 'data-r': '' },
          art('round', { url: albumArtById(ar.art), size: 44, id: ar.id, name: ar.name }),
          h('span.row-text', null, h('span.row-title', null, marked(ar.name, highlight(ar.name, query))),
            h('span.row-sub', null, count(ar.albums.length, 'album'))),
          icon('forward', 'chev'));
      })));
    }
    results.replaceChildren(frag);
  }

  function topResult(top) {
    let pic;
    let title;
    let sub;
    let href = null;
    let onPlay;
    if (top.kind === 'artist') {
      const ar = lib.artists[top.i];
      pic = art('round', { url: albumArtById(ar.art), size: 96, id: ar.id, name: ar.name });
      title = ar.name;
      sub = 'Artist';
      href = link('artist', ar.id);
      onPlay = () => playList(ar.albums.flatMap((ai) => lib.albums[ai].tracks));
    } else if (top.kind === 'album') {
      const al = lib.albums[top.i];
      pic = art(null, { url: albumArt(al), size: 96, id: al.id, name: al.title });
      title = al.title;
      sub = `Album · ${al.artist}`;
      href = link('album', al.id);
      onPlay = () => playList(al.tracks);
    } else {
      const t = lib.tracks[top.i];
      const al = lib.albums[t.al];
      pic = art(null, { url: albumArt(al), size: 96, id: al?.id, name: al?.title });
      title = t.t;
      sub = `Song · ${t.a}`;
      onPlay = () => playList([top.i]);
    }
    const main = href
      ? h('a.top-main', { href, 'data-r': '' }, pic, h('span.top-text', null, h('span.top-title', null, marked(title, highlight(title, query))), h('span.top-sub', null, sub)))
      : h('button.top-main', { type: 'button', 'data-r': '', onclick: onPlay }, pic, h('span.top-text', null, h('span.top-title', null, marked(title, highlight(title, query))), h('span.top-sub', null, sub)));
    return h('div.top-wrap', null, sectionHead('Top Result'), h('div.top-result', null, main,
      h('button.top-play', { type: 'button', 'aria-label': `Play ${title}`, onclick: () => { remember(query); onPlay(); } }, icon('play'))));
  }

  run();
  // Focus to the box, unless the page has gone already (Back and Forward quickly).
  requestAnimationFrame(() => {
    if (!p.el.isConnected) return;
    if (phone.matches) { if (!query) input.focus({ preventScroll: true }); } else side?.focus({ preventScroll: true });
  });

  return {
    el: p.el,
    destroy() {
      side?.removeEventListener('input', onSide);
      side?.removeEventListener('keydown', keys);
    },
    onLibrary: () => run(),
  };
}

