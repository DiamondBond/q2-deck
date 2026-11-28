// Mixes: Mixtape's, made by Mixtape on the card (the server's /api/mixes and /api/mix). They are
// there while a Mixtape with its mix verb is installed, which each page load asks; without one,
// nothing of them shows. A mix plays as any songs do.

import { $, h, icon } from '../dom.js';
import { request, getJSON, postJSON } from '../api.js';
import { lib, albumArt, albumArtById, albumsBy, artistsSorted, songsBy } from '../library.js';
import { link, go } from '../router.js';
import { count, duration } from '../format.js';
import { fold } from '../search-core.js';
import { art } from '../ui/art.js';
import { toast } from '../ui/toast.js';
import { page, empty, skeletonRows, songList, playList, sectionHead, libraryState } from './common.js';
import { failed } from './browse.js';

let found = Promise.resolve(false);

// Whether Mixtape is on the card: the sidebar's Mixes shows if it is.
export function findMixtape() {
  found = request('HEAD', '/api/mixes').then((r) => r.ok, () => false);
  found.then((on) => { $('sideMixes').hidden = !on; });
}
export const mixtapeOn = () => found;

// Mixtape's own rows, as its menu names them: [key or picker, title, subtitle].
const KINDS = [
  ['shuffle', 'Shuffle', 'Any songs from your Library'],
  ['played', 'Most Played', 'Your most played songs'],
  ['forgotten', 'Forgotten Favourites', 'Loved or played a lot, but not lately'],
  ['never', 'Never Played', 'Songs with no play counted'],
  ['deep', 'Deep Cuts', 'Unplayed songs by the artists you play most'],
];
const FROM = [
  ['song', 'From a Song', 'Pick a song, hear its neighbours'],
  ['album', 'From an Album', 'Its sound, its era'],
  ['artist', 'From an Artist', 'Their sound, and those near it'],
];

const row = (href, lead, title, sub) => h('a.row.folder-row', { href, role: 'listitem' },
  lead, h('span.row-text', null, h('span.row-title', null, title), sub ? h('span.row-sub', null, sub) : null),
  icon('forward', 'chev'));
const mixRow = ([key, title, sub]) => row(link('mix', key), h('span.pl-icon', null, icon('mix')), title, sub);
const rows = (list) => h('div.rows', { role: 'list' }, list);

// Leaves a page that isn't there without Mixtape.
const gone = () => found.then((on) => { if (!on) go('#/', { replace: true }); });

/* ---------- Mixes: the menu ---------- */

export function mixes() {
  gone();
  const p = page({ title: 'Mixes', back: '#/', root: true });
  const body = h('div.page-body', null, skeletonRows(8));
  p.el.append(body);
  let alive = true;
  const load = async () => {
    try {
      const m = await getJSON('/api/mixes', { timeout: 70000 });
      if (!alive) return;
      body.replaceChildren(rows([m.today && mixRow([m.today.key, m.today.name, m.today.sub]), KINDS.map(mixRow),
        FROM.map(([what, title, sub]) => row(link('mixes', what), h('span.pl-icon', null, icon('mix')), title, sub))]));
      if (!m.heard) body.append(h('p.page-count', null, 'The mixes by sound wait for Mixtape to hear your music: Scan Your Music, under Options in Mixtape on the Q2.'));
      const online = [m.lastfm && ['lastfm', 'Similar Artists', 'Artists like your top ones, from your card'],
        m.listenbrainz && ['listenbrainz', 'Recommendations', 'Its picks for you, from your card']].filter(Boolean);
      if (online.length) body.append(sectionHead('Online'), rows(online.map(mixRow)));
      if (m.recent?.length) body.append(sectionHead('Recent Mixes'), rows(m.recent.map((r) => mixRow([r.key, r.name, r.sub]))));
    } catch (error) {
      if (alive) body.replaceChildren(failed(error, load));
    }
  };
  load();
  return { el: p.el, destroy: () => { alive = false; } };
}

/* ---------- From a Song, an Album or an Artist: one picked ---------- */

// Its rows: [text the filter reads, href, the picture's art() options, title, sub].
function choices(what) {
  if (what === 'album') {
    return albumsBy('artist').map((ai) => lib.albums[ai]).filter((al) => al.tracks.length).map((al) => [
      `${al.title} ${al.artist}`, link('mix', 'album') + `?track=${encodeURIComponent(lib.tracks[al.tracks[0]].id)}`,
      { url: albumArt(al), size: 44, id: al.id, name: al.title }, al.title, al.artist]);
  }
  if (what === 'artist') {
    return artistsSorted().map((i) => lib.artists[i]).map((ar) => {
      const songs = ar.albums.flatMap((ai) => lib.albums[ai].tracks);
      const own = songs.find((ti) => fold(lib.tracks[ti].a) === fold(ar.name)) ?? songs[0];
      return [ar.name, link('mix', 'artist') + `?track=${encodeURIComponent(lib.tracks[own].id)}`,
        { url: albumArtById(ar.art), size: 44, id: ar.id, name: ar.name }, ar.name, count(ar.songs, 'song')];
    });
  }
  return songsBy('title').map((ti) => {
    const t = lib.tracks[ti];
    const al = lib.albums[t.al];
    return [`${t.t} ${t.a}`, link('mix', 'song') + `?track=${encodeURIComponent(t.id)}`,
      { url: albumArt(al), size: 44, id: al?.id, name: al?.title }, t.t, t.a];
  });
}

const SHOWN = 60;

export function mixPick(route) {
  gone();
  const what = ['song', 'album', 'artist'].includes(route.params.what) ? route.params.what : 'song';
  const title = FROM.find((f) => f[0] === what)[1];
  const p = page({ title, back: '#/mixes' });
  const input = h('input.search-in', { type: 'search', placeholder: `Find ${what === 'artist' ? 'an artist' : `a ${what}`}`,
    autocomplete: 'off', spellcheck: 'false', 'aria-label': title });
  const list = h('div.rows', { role: 'list' });
  p.el.append(h('div.search-top', null, h('label.search-field', null, icon('search'), input)), list);
  let all = null;
  const draw = () => {
    const state = libraryState();
    if (state) {
      list.replaceChildren(state);
      return;
    }
    all ??= choices(what).map((c) => [fold(c[0]), ...c.slice(1)]);
    const q = fold(input.value);
    const shown = (q ? all.filter((c) => c[0].includes(q)) : all).slice(0, SHOWN);
    list.replaceChildren(...shown.map(([, href, pic, t, sub]) => row(href, art(null, pic), t, sub)));
    if (!shown.length) list.append(empty({ iconName: 'search', title: 'No Results', text: `Nothing in the library matches “${input.value}”.` }));
  };
  input.addEventListener('input', draw);
  draw();
  return { el: p.el, onLibrary: () => { all = null; draw(); } };
}

/* ---------- A mix ---------- */

// The last mix shown, kept a while as Mixtape keeps its own: back on its page, it's the same mix.
const KEEP_MS = 10 * 60 * 1000;
let kept = null; // { want, at, m }

const ask = (body) => postJSON('/api/mix', body, { timeout: 70000 });

export function mix(route) {
  gone();
  const want = `${route.params.key}\n${route.query.track || ''}`;
  const p = page({ title: 'Mix', back: '#/mixes' });
  const body = h('div.page-body', null, skeletonRows(10));
  p.el.append(body);
  let alive = true;
  let sl = null;
  let busy = false;

  const show = (m) => {
    sl?.list.destroy();
    sl = null;
    const name = m.name || 'Mix';
    p.head.querySelector('.page-title').textContent = name;
    p.barTitle.textContent = name;
    document.title = `${name} — Deck`;
    const tracks = (m.songs || []).map((s) => lib.trackById.get(s.track)).filter((i) => i != null);
    if (!tracks.length) {
      body.replaceChildren(libraryState() || empty({ iconName: 'mix', title: name, text: m.said || 'None of its songs are in the library.' }));
      return;
    }
    const ids = m.songs.map((s) => s.id);
    const run = (label, op) => h('button.btn.tinted', { type: 'button', onclick: () => act(op, ids, m.key) }, icon(op === 'save' ? 'playlist' : 'refresh'), label);
    const ms = tracks.reduce((sum, ti) => sum + (lib.tracks[ti].ms || 0), 0);
    body.replaceChildren(h('div.list-top', null, h('p.page-count', null, `${count(tracks.length, 'song')}, ${duration(ms)}`),
      h('div.play-row', null, h('button.btn.tinted', { type: 'button', onclick: () => playList(tracks) }, icon('play'), 'Play'),
        m.key !== 'played' ? [run('Re-roll', 'reroll'), run('Save as Playlist', 'save')] : null)));
    sl = songList(tracks);
    body.append(sl.el);
  };

  const act = async (op, ids, key) => {
    if (busy) return;
    busy = true;
    try {
      const m = await ask({ key, op, ids });
      if (op === 'save') toast(m.said, m.saved ? 'ok' : 'warn', 5200);
      else if (alive) {
        kept = { want, at: Date.now(), m };
        show(m);
      }
    } catch (error) {
      toast(error.message);
    } finally {
      busy = false;
    }
  };

  const load = async () => {
    body.replaceChildren(skeletonRows(10));
    try {
      const [key, track] = want.split('\n');
      const m = await ask(track ? { key, track } : { key });
      if (!alive) return;
      if (m.songs?.length) kept = { want, at: Date.now(), m };
      show(m);
    } catch (error) {
      if (alive) body.replaceChildren(failed(error, load));
    }
  };
  if (kept?.want === want && Date.now() - kept.at < KEEP_MS) show(kept.m);
  else load();
  return {
    el: p.el,
    onLibrary: () => { if (kept?.want === want) show(kept.m); },
    destroy: () => { alive = false; sl?.list.destroy(); },
  };
}
