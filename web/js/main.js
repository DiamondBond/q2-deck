// Deck's page: signs in, follows the Q2's player, keeps the library, and shows the page the hash
// names.

import { $, h, icon, phone, desktop } from './dom.js';
import { initSignin } from './signin.js';
import { player, startPlayer, toggle, next, prev, seekBy, setVolume } from './player.js';
import { initLockScreen } from './lockscreen.js';
import { lib, loadLibrary, getInfo } from './library.js';
import { startRouter, router, rememberScroll, scrollFor, go, link } from './router.js';
import { initPlayerUI, openNP, closeNP, isNpOpen, togglePane } from './playerui.js';
import { closeMenu, menuOpen } from './ui/menu.js';
import { markPlaying } from './views/common.js';
import { home, albums, artists, songs, genres, genre } from './views/library.js';
import { album, artist, artistSongs } from './views/album.js';
import { folders, playlists, playlist, fetchPlaylists } from './views/browse.js';
import { mixes, mixPick, mix, findMixtape } from './views/mixes.js';
import { searchView } from './views/search.js';
import { queueView } from './views/queue.js';
import { settingsView } from './views/settings.js';
import { setAccent } from './accent.js';
import { q2View } from './views/q2.js';
import { eqView, checkEQ } from './views/eq.js';
import { moveHome, keepOffline, learnTailnet } from './home.js';
import { initLost } from './views/hotspot.js';

const VIEWS = {
  mixes, mixPick, mix,
  home, albums, album, artists, artist, artistSongs, songs, genres, genre, folders, playlists, playlist,
  search: searchView, queue: queueView, settings: settingsView, q2: q2View,
  eq: eqView,
};

const NAV = {
  mixes: 'mixes', mixPick: 'mixes', mix: 'mixes',
  home: 'albums', albums: 'albums', album: 'albums', artists: 'artists', artist: 'artists', artistSongs: 'artists',
  songs: 'songs', genres: 'genres', genre: 'genres', folders: 'folders', playlists: 'playlists', playlist: 'playlists',
  search: 'search', queue: 'queue', settings: 'settings', q2: 'q2',
  eq: 'eq',
};
const TAB = { search: 'search', queue: 'queue', settings: 'settings', q2: 'q2', eq: 'settings' };

/* ---------- Pages ---------- */

let mounted = null;
let mountedKey = null;
const main = $('main');

function mount(route, direction = 'replace') {
  // Wider than a phone, the sidebar is the Library page: Albums opens first.
  if (route.name === 'home' && !phone.matches) {
    go('#/albums', { replace: true });
    return;
  }
  if (mountedKey) rememberScroll(mountedKey, main.scrollTop);
  mounted?.destroy?.();
  closeMenu(true);
  const make = VIEWS[route.name] || home;
  mounted = make(route) || { el: h('div') };
  mounted.route = route;
  mountedKey = router.key;
  const view = $('view');
  view.replaceChildren(mounted.el);
  view.dataset.route = route.name;
  if (direction !== 'replace') {
    mounted.el.classList.add(direction === 'back' ? 'enter-back' : 'enter');
  }
  const top = direction === 'back' ? scrollFor(router.key) ?? 0 : 0;
  main.scrollTop = top;
  // Lists that lay out after their first frame need it again.
  if (top) requestAnimationFrame(() => requestAnimationFrame(() => { main.scrollTop = top; }));

  const nav = NAV[route.name];
  for (const a of document.querySelectorAll('.sidebar [data-nav]')) {
    if (a.dataset.nav === nav) a.setAttribute('aria-current', 'page');
    else a.removeAttribute('aria-current');
  }
  for (const a of document.querySelectorAll('.side-pl a')) {
    if (route.name === 'playlist' && a.dataset.id === route.params.id) a.setAttribute('aria-current', 'page');
    else a.removeAttribute('aria-current');
  }
  const tab = TAB[route.name] || 'library';
  for (const a of $('tabs').querySelectorAll('[data-tab]')) {
    if (a.dataset.tab === tab) a.setAttribute('aria-current', 'page');
    else a.removeAttribute('aria-current');
  }
  if (route.name !== 'search') {
    $('sideSearch').value = '';
    // A result picked from the sidebar's box: the keys are the page's again.
    if (document.activeElement === $('sideSearch')) main.focus({ preventScroll: true });
  }
  const title = mounted.title || mounted.el.querySelector('.page-title, .hero-title')?.textContent;
  document.title = title && route.name !== 'home' ? `${title} — Deck` : 'Deck';
}

// The same page drawn again (the library changed): where it was scrolled to kept.
function remount() {
  if (!mounted) return;
  if (mounted.onLibrary) {
    mounted.onLibrary();
    return;
  }
  const top = main.scrollTop;
  mountedKey = null;
  mount(router.current, 'replace');
  main.scrollTop = top;
  requestAnimationFrame(() => { main.scrollTop = top; });
}

/* ---------- The library ---------- */

let lastLibState = null;
let scanTimer = 0;

function onLibraryEvent(data) {
  const info = player.info || {};
  player.info = { ...info, library: { ...(info.library || {}), ...data } };
  const state = data.state;
  if (state === 'ready' && (lastLibState !== 'ready' || (data.etag && data.etag !== lib.etag))) loadLibrary();
  // A page showing the scan's progress is drawn again, once a second at most.
  if (state === 'scanning' && !lib.tracks.length && !scanTimer) {
    scanTimer = setTimeout(() => { scanTimer = 0; remount(); }, 1000);
  }
  lastLibState = state;
}

async function loadPlaylistsSide() {
  try {
    const list = await fetchPlaylists();
    const box = $('sidePlaylists');
    box.replaceChildren(...list.slice(0, 100).map((pl) => h('a', { href: link('playlist', pl.id), dataset: { id: pl.id } }, icon('playlist'), pl.name)));
    $('sidePlLabel').hidden = !list.length;
  } catch {
    // The Playlists page says why.
  }
}

/* ---------- The connection ---------- */

let bannerTimer = 0;
let wasOffline = false;

function connectionBanner() {
  const banner = $('banner');
  const off = player.connection === 'offline';
  if (off) {
    clearTimeout(bannerTimer);
    wasOffline = true;
    banner.classList.remove('ok');
    $('bannerText').textContent = "The Q2 can't be reached — reconnecting…";
    banner.hidden = false;
  } else if (wasOffline && player.connection === 'live') {
    wasOffline = false;
    banner.classList.add('ok');
    $('bannerText').textContent = 'Connected to the Q2';
    clearTimeout(bannerTimer);
    bannerTimer = setTimeout(() => { banner.hidden = true; }, 1800);
  }
}

/* ---------- Keys ---------- */

function typing(el) {
  return el && (el.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(el.tagName));
}

function focusSearch() {
  if (phone.matches) {
    if (router.current.name !== 'search') go('#/search');
    else document.querySelector('.search-in')?.focus();
    return;
  }
  if (isNpOpen()) closeNP();
  $('sideSearch').focus();
  $('sideSearch').select();
}

function onKey(e) {
  if (e.defaultPrevented || menuOpen() || !$('pin').hidden || $('keysDlg').open) return;
  const el = document.activeElement;
  if ((e.key === 'k' || e.key === 'K') && (e.ctrlKey || e.metaKey)) {
    e.preventDefault();
    focusSearch();
    return;
  }
  if (e.key === 'Escape') {
    if (isNpOpen()) {
      e.preventDefault();
      closeNP();
    } else if (el === $('sideSearch')) {
      el.blur();
    }
    return;
  }
  if (typing(el) || e.altKey || e.ctrlKey || e.metaKey) return;
  const onControl = el && el !== document.body && el.closest('button, a, [role=slider]');
  switch (e.key) {
    case ' ':
      if (onControl && !el.matches('[role=slider]')) return; // Space presses the focused button
      e.preventDefault();
      toggle();
      break;
    case 'ArrowLeft':
    case 'ArrowRight':
      if (el?.matches('[role=slider]')) return;
      e.preventDefault();
      if (e.shiftKey) (e.key === 'ArrowLeft' ? prev : next)();
      else seekBy(e.key === 'ArrowLeft' ? -10000 : 10000);
      break;
    case 'ArrowUp':
    case 'ArrowDown': {
      if (el?.matches('[role=slider]') || el?.closest('.menu, .search-results')) return;
      const vol = player.state?.volume;
      if (!vol) return;
      e.preventDefault();
      setVolume(vol.level + (e.key === 'ArrowUp' ? 5 : -5));
      break;
    }
    case '/':
      e.preventDefault();
      focusSearch();
      break;
    case 'l': case 'L':
      togglePane('lyrics');
      break;
    case 'q': case 'Q':
      togglePane('queue');
      break;
    case 'n': case 'N':
      if (isNpOpen()) closeNP();
      else openNP();
      break;
    case '?':
      $('keysDlg').showModal();
      break;
    default:
  }
}

/* ---------- Start ---------- */

function wireSidebarSearch() {
  const input = $('sideSearch');
  input.addEventListener('input', () => {
    if (router.current.name !== 'search') go(`#/search${input.value ? `?q=${encodeURIComponent(input.value)}` : ''}`);
  });
  input.addEventListener('focus', () => {
    if (input.value && router.current.name !== 'search') go(`#/search?q=${encodeURIComponent(input.value)}`);
  });
}

async function start() {
  initSignin();
  initPlayerUI();
  wireSidebarSearch();
  document.addEventListener('keydown', onKey);
  const eqChecked = checkEQ(); // known before the first page, which may be EQ's

  keepOffline();
  // Asks for the PIN first, when it's needed: nothing else goes until it's in.
  try {
    player.info = await getInfo();
    lastLibState = player.info?.library?.state ?? null;
    learnTailnet(); // opened through Tailscale: Deck keeps the address
    moveHome(); // to q2deck.local, from the QR code's IP, when the phone reaches it there (or the tailnet's)
  } catch {
    // The banner says the Q2 is out of reach; the events reconnect when it's back.
  }
  findMixtape();
  player.onLibrary(onLibraryEvent);
  player.subscribe(connectionBanner);
  initLost(); // on a phone, the Q2 out of reach: the hotspot
  // A page that shows what /api/info says (the Q2 page, Settings) hears when it changes.
  let infoSeen = player.info;
  player.subscribe(() => {
    if (player.info !== infoSeen) {
      infoSeen = player.info;
      mounted?.onInfo?.();
    }
  });
  // The Q2's accent, as it comes and as it changes there. A Q2 Pod that doesn't send one: none.
  player.subscribe((s) => { if (s) setAccent(s.accent ?? null); });
  player.subscribe((s) => {
    const id = s?.track?.id ?? null;
    if (id !== start.lastId) {
      start.lastId = id;
      markPlaying();
    }
  });
  startPlayer();
  initLockScreen();

  let libVersion = lib.version;
  lib.onChange(() => {
    if (lib.version !== libVersion) {
      libVersion = lib.version;
      remount();
      loadPlaylistsSide();
    }
  });
  await eqChecked;
  startRouter(mount);
  loadLibrary().then(() => {
    // Not loaded at all (an error): the page shows why.
    if (!lib.loaded) remount();
  });
  loadPlaylistsSide();

  // Row heights differ between a phone and a wider screen: lists are drawn again across the line.
  phone.addEventListener('change', () => remount());
  desktop.addEventListener('change', () => remount());
}

start();
