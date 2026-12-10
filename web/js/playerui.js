// The player on screen: the bar (tablet and desktop), the mini player (phone), and Now Playing, a
// sheet over everything. The position moves on at 60 fps from the last state while playing.

import { $, h, icon, setIcon, setText, desktop, reducedMotion, throttle } from './dom.js';
import { setArt } from './ui/art.js';
import { Slider } from './ui/slider.js';
import { openMenu, menuHead, closeMenu } from './ui/menu.js';
import { art } from './ui/art.js';
import { player, toggle, next, prev, seek, setVolume, setHeart, shuffleTracks } from './player.js';
import { lib, albumArtById } from './library.js';
import { wireMode } from './modes.js';
import { queuePane, lyricsPane } from './panes.js';
import { colorFrom } from './color.js';
import { checkLyrics, hasLyrics } from './lyrics.js';
import { go, link, hooks } from './router.js';
import { clock, remaining, quality } from './format.js';
import { markPlaying, queueList, idsOf } from './views/common.js';

const OUTPUT_ICON = { jack: 'jack', bluetooth: 'bluetooth', usb: 'usb', airplay: 'airplay' };
const OUTPUT_NAME = { jack: 'Headphones', bluetooth: 'Bluetooth', usb: 'USB', airplay: 'AirPlay' };

let sliders = {};
let npOpen = false;
let npPane = 'art';
let paneCtl = null;
let paneKind = null;
let panel = { kind: null, ctl: null };
let lastTrackKey = null;
let frame = 0;

const split = matchMedia('(min-width: 900px) and (min-aspect-ratio: 5/4)');

/* ---------- What the state shows ---------- */

function trackInfo(s) {
  const t = s?.track;
  const ti = t?.id ? lib.trackById.get(t.id) : null;
  const libTrack = ti != null ? lib.tracks[ti] : null;
  const album = t?.albumId ? lib.albumById.get(t.albumId) : libTrack ? lib.albums[libTrack.al] : null;
  const artist = t?.artistId ? lib.artistById.get(t.artistId) : album ? lib.artistById.get(album.artistId) : null;
  return { t, album, artist, artUrl: t?.art || (album ? albumArtById(album.id) : null) };
}

function render(s) {
  const { t, album, artist, artUrl } = trackInfo(s);
  const playing = s?.playback?.status === 'playing';
  const canPlay = player.canPlay;
  const title = t ? t.title || t.path?.split('/').pop() || 'Unknown' : canPlay ? 'Not Playing' : 'Deck';
  const sub = t ? [t.artist, t.album].filter(Boolean).join(' — ') : canPlay ? (s ? 'Pick something from the library' : 'Connecting to the Q2…') : 'Update Q2 Pod to play from here';

  document.body.dataset.status = s?.playback?.status || 'stopped';
  document.body.classList.toggle('no-track', !t);
  document.body.classList.toggle('browse-only', !canPlay);

  // Titles
  setText($('barTitle'), title);
  setText($('barArtist'), t ? t.artist || '' : sub);
  setText($('miniTitle'), title);
  setText($('miniArtist'), t ? t.artist || '' : sub);
  setText($('npTitle'), t ? title : canPlay ? 'Not Playing' : 'Browse Only');
  setText($('npArtist'), t ? [t.artist, t.album].filter(Boolean).join(' — ') : sub);
  $('barTitle').disabled = !album;
  $('barArtist').disabled = !artist;
  $('npTitle').disabled = !album;
  $('npArtist').disabled = !artist && !album;
  for (const el of $('npMiniHead').querySelectorAll('.np-mini-title')) setText(el, title);
  for (const el of $('npMiniHead').querySelectorAll('.np-mini-artist')) setText(el, t?.artist || '');

  // Art, and the colour from it, when the song changes.
  const key = `${t?.id ?? ''}|${artUrl ?? ''}|${t?.title ?? ''}`;
  if (key !== lastTrackKey) {
    lastTrackKey = key;
    const opts = { url: artUrl, id: album?.id || t?.album || t?.title || 'none', name: t ? (t.album || t.title) : '♪', lazy: false };
    setArt($('bar').querySelector('.art'), { ...opts, size: 56 });
    setArt($('mini').querySelector('.art'), { ...opts, size: 40 });
    setArt($('npArt'), { ...opts, size: 400 });
    setArt($('npMiniHead').querySelector('.art'), { ...opts, size: 48 });
    colorFrom(artUrl);
    mediaMeta(t, artUrl);
    markPlaying();
    if (t?.id) checkLyrics(t.id).then(() => render(player.state));
  }

  // Transport
  for (const id of ['barPlay', 'miniPlay', 'npPlay']) {
    const b = $(id);
    setIcon(b, playing ? 'pause' : 'play');
    b.setAttribute('aria-label', playing ? 'Pause' : 'Play');
    b.disabled = !canPlay || !s;
  }
  for (const id of ['barPrev', 'barNext', 'miniNext', 'npPrev', 'npNext']) $(id).disabled = !canPlay || !t;

  // Heart
  for (const id of ['barHeart', 'npHeart']) {
    const b = $(id);
    const on = !!s?.heart;
    setIcon(b, on ? 'heart-fill' : 'heart');
    b.classList.toggle('on', on);
    b.setAttribute('aria-pressed', String(on));
    b.setAttribute('aria-label', on ? 'Remove from My Favourites' : 'Add to My Favourites');
    b.disabled = !canPlay || !t;
  }

  // Output
  const out = s?.output;
  for (const id of ['barOutput', 'npOutput']) {
    const el = $(id);
    setIcon(el, OUTPUT_ICON[out] || 'jack');
    el.setAttribute('aria-label', `Output: ${OUTPUT_NAME[out] || 'Unknown'}`);
    el.title = `Playing through ${OUTPUT_NAME[out] || 'the Q2'}`;
    el.hidden = !out;
  }
  setText($('npSource'), !s ? 'Connecting…' : s.connected === false ? 'Waiting for the Q2’s player…' : out ? `Q2 · ${OUTPUT_NAME[out] || out}` : 'Q2');
  setText($('npQuality'), quality(t?.format));

  // Volume
  const vol = s?.volume;
  for (const sl of [sliders.barVol, sliders.npVol]) {
    sl.setRange(0, vol?.max || 100);
    sl.set(vol?.level ?? 0);
    sl.setDisabled(!canPlay || !vol);
  }
  const level = vol ? vol.level / (vol.max || 100) : 0;
  setIcon($('bar').querySelector('.vol-i'), level === 0 ? 'vol-0' : level < 0.5 ? 'vol-1' : 'vol-2');

  // Scrubbers
  const len = s?.playback?.lenMs || 0;
  for (const sl of [sliders.barScrub, sliders.npScrub]) {
    sl.setRange(0, len || 1);
    sl.setDisabled(!canPlay || !t || !len);
  }

  // Lyrics button: off when the song has none.
  const has = t?.id ? hasLyrics(t.id) : false;
  for (const id of ['barLyrics', 'npLyrics']) $(id).classList.toggle('dim', has === false);

  tick();
  mediaState(s);
  if (playing) loop();
}

/* ---------- The position, 60 times a second ---------- */

function tick() {
  const s = player.state;
  const pos = player.position();
  const len = s?.playback?.lenMs || 0;
  for (const sl of [sliders.barScrub, sliders.npScrub]) sl.set(pos);
  const shown = sliders.npScrub.dragging ? sliders.npScrub.value : sliders.barScrub.dragging ? sliders.barScrub.value : pos;
  setText($('barPos'), len ? clock(shown) : '0:00');
  setText($('barLeft'), len ? remaining(shown, len) : '--:--');
  setText($('npPos'), len ? clock(shown) : '0:00');
  setText($('npLeft'), len ? remaining(shown, len) : '--:--');
  const f = len ? Math.min(1, pos / len) : 0;
  $('mini').style.setProperty('--p', f.toFixed(4));
  $('bar').style.setProperty('--p', f.toFixed(4));
  if (paneKind === 'lyrics') paneCtl?.tick();
  if (panel.kind === 'lyrics') panel.ctl?.tick();
}

function loop() {
  if (frame) return;
  const step = () => {
    frame = 0;
    if (document.hidden) return;
    tick();
    if (player.state?.playback?.status === 'playing') frame = requestAnimationFrame(step);
  };
  frame = requestAnimationFrame(step);
}
document.addEventListener('visibilitychange', () => { if (!document.hidden) { tick(); if (player.state?.playback?.status === 'playing') loop(); } });

/* ---------- Media Session ---------- */

function mediaMeta(t, artUrl) {
  if (!('mediaSession' in navigator)) return;
  try {
    navigator.mediaSession.metadata = t ? new MediaMetadata({
      title: t.title || '', artist: t.artist || '', album: t.album || '',
      artwork: artUrl ? [96, 192, 384, 768].map((s) => ({ src: new URL(`${artUrl}${artUrl.includes('?') ? '&' : '?'}s=${s}`, location.href).href, sizes: `${s}x${s}`, type: 'image/jpeg' })) : [],
    }) : null;
  } catch { /* not this browser */ }
}

// Also sent again every few seconds by lockscreen.js for a paused song: with its silence playing,
// the phone moves the bar on.
export function mediaState(s) {
  if (!('mediaSession' in navigator)) return;
  try {
    navigator.mediaSession.playbackState = s?.playback?.status === 'playing' ? 'playing' : s?.track ? 'paused' : 'none';
    const len = s?.playback?.lenMs;
    if (len) navigator.mediaSession.setPositionState({ duration: len / 1000, position: Math.min(len, player.position()) / 1000, playbackRate: 1 });
  } catch { /* not this browser */ }
}

function mediaActions() {
  if (!('mediaSession' in navigator)) return;
  const set = (action, fn) => { try { navigator.mediaSession.setActionHandler(action, fn); } catch { /* unsupported action */ } };
  set('play', () => toggle());
  set('pause', () => toggle());
  set('nexttrack', () => next());
  set('previoustrack', () => prev());
  set('seekto', (d) => seek(d.seekTime * 1000));
  set('seekbackward', () => seek(player.position() - 10000));
  set('seekforward', () => seek(player.position() + 10000));
}

/* ---------- Now Playing ---------- */

// To a page from Now Playing: the page takes Now Playing's history entry, so Back returns to
// where Now Playing was opened from.
function beforeGo(hash) {
  if (!npOpen) return false;
  if (history.state?.np) {
    closeNP({ navigating: true });
    go(hash, { overlay: true });
    return true;
  }
  closeNP();
  return false;
}
const goFromNP = (hash) => go(hash);

export const isNpOpen = () => npOpen;

export function openNP(pane = null) {
  if (pane) setPane(pane);
  if (npOpen) return;
  npOpen = true;
  closeMenu(true);
  const np = $('np');
  const sheet = $('npSheet');
  np.hidden = false;
  document.body.classList.add('np-open');
  sheet.style.transition = 'none';
  sheet.style.transform = 'translateY(100%)';
  void sheet.offsetHeight;
  sheet.style.transition = '';
  sheet.style.transform = '';
  np.classList.add('open');
  history.pushState({ ...history.state, np: true }, '', location.hash);
  if (npPane === 'art' && split.matches) mountPane('queue');
  else if (npPane !== 'art') mountPane(npPane);
  requestAnimationFrame(() => $('npClose').focus({ preventScroll: true }));
}

export function closeNP({ fromHistory = false, navigating = false } = {}) {
  if (!npOpen) return;
  npOpen = false;
  closeMenu(true);
  const np = $('np');
  const sheet = $('npSheet');
  np.classList.remove('open');
  sheet.style.transform = 'translateY(100%)';
  document.body.classList.remove('np-open');
  const done = () => {
    if (npOpen) return;
    np.hidden = true;
    sheet.style.transform = '';
    unmountPane();
  };
  if (reducedMotion.matches) done();
  else setTimeout(done, 360);
  if (!fromHistory && !navigating && history.state?.np) history.back();
  ($('miniOpen').offsetParent ? $('miniOpen') : $('barArt')).focus({ preventScroll: true });
}

function setPane(pane) {
  npPane = pane;
  $('npBody').dataset.pane = pane;
  $('npLyrics').setAttribute('aria-pressed', String(pane === 'lyrics'));
  $('npQueue').setAttribute('aria-pressed', String(pane === 'queue'));
  $('npLyrics').classList.toggle('on', pane === 'lyrics');
  $('npQueue').classList.toggle('on', pane === 'queue');
  if (!npOpen) return;
  if (pane === 'art') {
    if (split.matches) mountPane('queue');
    else unmountPane();
  } else mountPane(pane);
}

function mountPane(kind) {
  if (paneKind === kind && paneCtl) return;
  unmountPane();
  const body = $('npPaneBody');
  paneKind = kind;
  $('npBody').dataset.showing = kind;
  paneCtl = kind === 'lyrics' ? lyricsPane(body, { scroller: body }) : queuePane(body, { scroller: body, compact: true });
  body.scrollTop = 0;
  if (kind === 'queue') requestAnimationFrame(() => paneCtl?.reveal?.());
}

function unmountPane() {
  paneCtl?.destroy();
  paneCtl = null;
  paneKind = null;
  delete $('npBody').dataset.showing;
}

export function togglePane(kind) {
  if (desktop.matches && !npOpen) {
    togglePanel(kind);
    return;
  }
  if (!npOpen) {
    openNP(kind);
    return;
  }
  setPane(npPane === kind ? 'art' : kind);
}

// A drag down on the sheet takes it away; quick or far enough, it goes, else it springs back.
function sheetDrag() {
  const sheet = $('npSheet');
  let d = null;
  sheet.addEventListener('pointerdown', (e) => {
    if (e.button > 0 || e.target.closest('.slider, .np-pane-body, .menu, input')) return;
    d = { y: e.clientY, x: e.clientX, id: e.pointerId, on: false, pts: [[e.timeStamp, e.clientY]] };
  });
  sheet.addEventListener('pointermove', (e) => {
    if (!d || e.pointerId !== d.id) return;
    const dy = e.clientY - d.y;
    if (!d.on) {
      if (dy > 8 && dy > Math.abs(e.clientX - d.x)) {
        d.on = true;
        sheet.setPointerCapture(e.pointerId);
        sheet.style.transition = 'none';
      } else if (Math.abs(e.clientX - d.x) > 10 || dy < -10) {
        d = null;
        return;
      } else return;
    }
    d.pts.push([e.timeStamp, e.clientY]);
    if (d.pts.length > 6) d.pts.shift();
    sheet.style.transform = `translateY(${Math.max(0, dy)}px)`;
  });
  const end = (e) => {
    if (!d || e.pointerId !== d.id) return;
    const { on, pts } = d;
    const dy = e.clientY - d.y;
    d = null;
    if (!on) return;
    const [t0, y0] = pts[0];
    const v = (e.clientY - y0) / Math.max(1, e.timeStamp - t0); // px per ms
    sheet.style.transition = '';
    // The click a drag ends on isn't a tap.
    const eat = (c) => { c.stopPropagation(); c.preventDefault(); };
    sheet.addEventListener('click', eat, true);
    setTimeout(() => sheet.removeEventListener('click', eat, true), 0);
    if (dy > innerHeight * 0.22 || v > 0.55) closeNP();
    else sheet.style.transform = '';
  };
  sheet.addEventListener('pointerup', end);
  sheet.addEventListener('pointercancel', () => {
    if (!d) return;
    d = null;
    sheet.style.transition = '';
    sheet.style.transform = '';
  });
}

function npMenu(anchor) {
  const s = player.state;
  const { t, album, artist, artUrl } = trackInfo(s);
  if (!t) return;
  const ti = t.id ? lib.trackById.get(t.id) : null;
  openMenu({
    anchor,
    head: menuHead(art(null, { url: artUrl, size: 48, id: album?.id || t.album, name: t.album || t.title, lazy: false }), t.title, t.artist),
    items: [
      album ? { label: 'Go to Album', icon: 'album', run: () => goFromNP(link('album', album.id)) } : null,
      artist ? { label: 'Go to Artist', icon: 'artist', run: () => goFromNP(link('artist', artist.id)) } : null,
      ti != null ? { label: 'Add to Queue Again', icon: 'add-queue', run: () => queueList([ti], 'end') } : null,
      { label: s?.heart ? 'Remove from My Favourites' : 'Add to My Favourites', icon: s?.heart ? 'heart-fill' : 'heart', run: () => setHeart(!s?.heart) },
    ],
  });
}

/* ---------- The desktop's side panel ---------- */

export function togglePanel(kind) {
  if (!desktop.matches) {
    togglePane(kind);
    return;
  }
  if (panel.kind === kind) setPanel(null);
  else setPanel(kind);
}

function setPanel(kind) {
  panel.ctl?.destroy();
  panel = { kind, ctl: null };
  $('app').classList.toggle('with-panel', !!kind);
  $('panel').hidden = !kind;
  try { localStorage.setItem('deck-panel', kind || ''); } catch { /* for this visit */ }
  for (const b of $('panel').querySelectorAll('[data-panel]')) b.setAttribute('aria-checked', String(b.dataset.panel === kind));
  $('barLyrics').setAttribute('aria-pressed', String(kind === 'lyrics'));
  $('barQueue').setAttribute('aria-pressed', String(kind === 'queue'));
  $('barLyrics').classList.toggle('on', kind === 'lyrics');
  $('barQueue').classList.toggle('on', kind === 'queue');
  if (!kind) return;
  const body = $('panelBody');
  body.replaceChildren();
  body.scrollTop = 0;
  panel.ctl = kind === 'lyrics' ? lyricsPane(body, { scroller: body }) : queuePane(body, { scroller: body, compact: true });
}

/* ---------- Setting it up ---------- */

export function initPlayerUI() {
  const posText = (v) => `${clock(v)} of ${clock(player.state?.playback?.lenMs || 0)}`;
  const scrub = (el) => new Slider(el, {
    min: 0, max: 1, step: 5000, bigStep: 30000, text: posText,
    onInput: () => tick(),
    onChange: (v) => seek(v),
  });
  const sendVol = throttle((v) => setVolume(v), 100);
  const vol = (el) => new Slider(el, {
    min: 0, max: 100, step: 2, bigStep: 10, text: (v) => `${Math.round(v)}`,
    onInput: (v) => { sendVol(v); syncVol(el, v); },
    onChange: (v) => { sendVol(v); sendVol.flush(); },
  });
  sliders = { barScrub: scrub($('barScrub')), npScrub: scrub($('npScrub')), barVol: vol($('barVol')), npVol: vol($('npVol')) };
  // The other volume slider follows a drag at once.
  function syncVol(el, v) {
    const other = el === $('barVol') ? sliders.npVol : sliders.barVol;
    other.set(v);
  }

  for (const id of ['barPlay', 'miniPlay', 'npPlay']) $(id).addEventListener('click', () => toggle());
  for (const id of ['barNext', 'miniNext', 'npNext']) $(id).addEventListener('click', () => next());
  for (const id of ['barPrev', 'npPrev']) $(id).addEventListener('click', () => prev());
  for (const id of ['barHeart', 'npHeart']) $(id).addEventListener('click', () => setHeart(!player.state?.heart));
  wireMode($('barShuffle'), 'shuffle');
  wireMode($('barRepeat'), 'repeat');
  wireMode($('npShuffle'), 'shuffle');
  wireMode($('npRepeat'), 'repeat');

  const toAlbum = () => {
    const { album } = trackInfo(player.state);
    if (album) goFromNP(link('album', album.id));
  };
  const toArtist = () => {
    const { artist, album } = trackInfo(player.state);
    if (artist) goFromNP(link('artist', artist.id));
    else if (album) goFromNP(link('album', album.id));
  };
  $('barTitle').addEventListener('click', toAlbum);
  $('barArtist').addEventListener('click', toArtist);
  $('npTitle').addEventListener('click', toAlbum);
  $('npArtist').addEventListener('click', toArtist);

  $('barArt').addEventListener('click', () => openNP());
  $('miniOpen').addEventListener('click', () => openNP());
  $('npClose').addEventListener('click', () => closeNP());
  $('npMore').addEventListener('click', (e) => npMenu(e.currentTarget));
  $('npLyrics').addEventListener('click', () => setPane(npPane === 'lyrics' ? 'art' : 'lyrics'));
  $('npQueue').addEventListener('click', () => setPane(npPane === 'queue' ? 'art' : 'queue'));
  $('npMiniHead').addEventListener('click', () => setPane('art'));
  $('barLyrics').addEventListener('click', () => togglePane('lyrics'));
  $('barQueue').addEventListener('click', () => togglePane('queue'));
  $('panelClose').addEventListener('click', () => setPanel(null));
  for (const b of $('panel').querySelectorAll('[data-panel]')) b.addEventListener('click', () => setPanel(b.dataset.panel));

  // Swipe up on the mini player opens Now Playing.
  let sy = null;
  $('mini').addEventListener('pointerdown', (e) => { sy = e.clientY; });
  $('mini').addEventListener('pointermove', (e) => {
    if (sy != null && sy - e.clientY > 24) {
      sy = null;
      openNP();
    }
  });
  $('mini').addEventListener('pointerup', () => { sy = null; });

  // "Nothing playing" in Now Playing: a way to start.
  const startBtn = h('button.btn.np-start', { type: 'button', onclick: () => { if (lib.tracks.length) shuffleTracks(idsOf(lib.tracks.map((_, i) => i))); } }, icon('shuffle'), 'Shuffle Library');
  $('npArtWrap').append(startBtn);

  sheetDrag();
  hooks.beforeGo = beforeGo;
  addEventListener('popstate', (e) => {
    if (npOpen && !e.state?.np) closeNP({ fromHistory: true });
  });
  split.addEventListener('change', () => { if (npOpen) setPane(npPane); });
  desktop.addEventListener('change', () => {
    if (!desktop.matches) setPanel(null);
    else restorePanel();
  });
  restorePanel();
  mediaActions();

  player.subscribe(render);
  render(player.state);
}

function restorePanel() {
  if (!desktop.matches) return;
  let kind = null;
  try { kind = localStorage.getItem('deck-panel') || null; } catch { /* none */ }
  if (kind === 'lyrics' || kind === 'queue') setPanel(kind);
}

