// The card's folders and its playlists.

import { h, icon } from '../dom.js';
import { art } from '../ui/art.js';
import { getJSON } from '../api.js';
import { lib } from '../library.js';
import { link } from '../router.js';
import { count, duration } from '../format.js';
import { page, empty, skeletonRows, playButtons, songList, libraryState } from './common.js';

const indicesOf = (ids) => ids.map((id) => lib.trackById.get(id)).filter((i) => i != null);

export function failed(error, retry) {
  return empty({ iconName: 'warn', title: "Couldn't Load This", text: error.message,
    action: h('button.btn.tinted', { type: 'button', onclick: retry }, icon('refresh'), 'Try Again') });
}

/* ---------- Folders ---------- */

export function folders(route) {
  const path = route.query.path || '';
  const parts = path.split('/').filter(Boolean);
  const name = parts.length ? parts[parts.length - 1] : 'Folders';
  const parent = parts.length > 1 ? `#/folders?path=${encodeURIComponent(parts.slice(0, -1).join('/'))}` : parts.length ? '#/folders' : '#/';
  const p = page({ title: name, back: parent, root: !parts.length });
  const crumbs = h('nav.crumbs', { 'aria-label': 'Folder path' },
    h('a', { href: '#/folders' }, icon('card'), 'Card'),
    parts.map((part, i) => [h('span.crumb-sep', { 'aria-hidden': 'true' }, '/'),
      i === parts.length - 1 ? h('span', { 'aria-current': 'page' }, part)
        : h('a', { href: `#/folders?path=${encodeURIComponent(parts.slice(0, i + 1).join('/'))}` }, part)]));
  if (parts.length) p.el.append(crumbs);
  const body = h('div.page-body', null, skeletonRows(8));
  p.el.append(body);
  let alive = true;
  let sl = null;
  const load = async () => {
    body.replaceChildren(skeletonRows(8));
    try {
      const data = await getJSON(`/api/folders?path=${encodeURIComponent(path)}`);
      if (!alive) return;
      body.replaceChildren();
      const tracks = indicesOf(data.tracks || []);
      if (!data.dirs?.length && !tracks.length) {
        body.append(empty({ iconName: 'folder', title: 'Empty Folder', text: 'No music or folders in here.' }));
        return;
      }
      if (data.dirs?.length) {
        const list = h('div.rows.folder-list', { role: 'list' });
        for (const d of data.dirs) {
          list.append(h('a.row.folder-row', { href: `#/folders?path=${encodeURIComponent(d.path)}`, role: 'listitem' },
            d.art ? art(null, { url: d.art, size: 44, id: d.path, name: d.name }) : h('span.folder-icon', null, icon('folder')),
            h('span.row-text', null, h('span.row-title', null, d.name)),
            icon('forward', 'chev')));
        }
        body.append(list);
      }
      if (tracks.length) {
        body.append(h('div.list-top', null, h('p.page-count', null, count(tracks.length, 'song')), playButtons(tracks)));
        sl = songList(tracks);
        body.append(sl.el);
      }
    } catch (error) {
      if (alive) body.replaceChildren(failed(error, load));
    }
  };
  load();
  return { el: p.el, destroy: () => { alive = false; sl?.list.destroy(); } };
}

/* ---------- Playlists ---------- */

let playlistCache = null;

export function playlistsList() {
  return playlistCache;
}

export async function fetchPlaylists() {
  const data = await getJSON('/api/playlists');
  playlistCache = data.playlists || [];
  return playlistCache;
}

export function playlists() {
  const p = page({ title: 'Playlists', back: '#/', root: true });
  const body = h('div.page-body', null, skeletonRows(6));
  p.el.append(body);
  let alive = true;
  const load = async () => {
    try {
      const list = await fetchPlaylists();
      if (!alive) return;
      if (!list.length) {
        body.replaceChildren(empty({ iconName: 'playlist', title: 'No Playlists', text: 'Playlists are the card’s .m3u and .m3u8 files. Put some on the card and they show here.' }));
        return;
      }
      body.replaceChildren(h('div.rows', { role: 'list' }, list.map((pl) => h('a.row.playlist-row', { href: link('playlist', pl.id), role: 'listitem' },
        h('span.pl-icon', null, icon('playlist')),
        h('span.row-text', null, h('span.row-title', null, pl.name), h('span.row-sub', null, count(pl.count, 'song'))),
        icon('forward', 'chev')))));
    } catch (error) {
      if (alive) body.replaceChildren(failed(error, load));
    }
  };
  load();
  return { el: p.el, destroy: () => { alive = false; } };
}

export function playlist(route) {
  const known = playlistCache?.find((pl) => pl.id === route.params.id);
  const p = page({ title: known?.name || 'Playlist', back: '#/playlists' });
  const body = h('div.page-body', null, skeletonRows(10));
  p.el.append(body);
  let alive = true;
  let sl = null;
  const load = async () => {
    try {
      const data = await getJSON(`/api/playlists/${encodeURIComponent(route.params.id)}`);
      if (!alive) return;
      p.head.querySelector('.page-title').textContent = data.name;
      p.barTitle.textContent = data.name;
      const tracks = indicesOf(data.tracks || []);
      body.replaceChildren();
      if (!tracks.length) {
        body.append(libraryState() || empty({ iconName: 'playlist', title: 'Nothing to Play', text: 'None of this playlist’s songs are in the library.' }));
        return;
      }
      const ms = tracks.reduce((sum, ti) => sum + (lib.tracks[ti].ms || 0), 0);
      body.append(h('div.list-top', null, h('p.page-count', null, `${count(tracks.length, 'song')}, ${duration(ms)}`), playButtons(tracks)));
      sl = songList(tracks);
      body.append(sl.el);
    } catch (error) {
      if (alive) body.replaceChildren(failed(error, load));
    }
  };
  load();
  return { el: p.el, destroy: () => { alive = false; sl?.list.destroy(); } };
}

