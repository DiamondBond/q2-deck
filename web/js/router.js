// Pages by hash (#/album/<id>), so back and forward work and a page can be bookmarked; the server
// serves the page only at /. Each history entry has a key and a depth: the scroll is kept per key,
// and the depth says whether a change goes forward or back.

const PATTERNS = [
  ['', 'home'],
  ['albums', 'albums'],
  ['album/:id', 'album'],
  ['artists', 'artists'],
  ['artist/:id', 'artist'],
  ['artist/:id/songs', 'artistSongs'],
  ['songs', 'songs'],
  ['genres', 'genres'],
  ['genre/:key', 'genre'],
  ['folders', 'folders'],
  ['playlists', 'playlists'],
  ['playlist/:id', 'playlist'],
  ['mixes', 'mixes'],
  ['mixes/:what', 'mixPick'],
  ['mix/:key', 'mix'],
  ['search', 'search'],
  ['queue', 'queue'],
  ['settings', 'settings'],
  ['q2', 'q2'],
  ['eq', 'eq'],
];

export function parse(hash) {
  const raw = hash.replace(/^#\/?/, '');
  const [pathPart, queryPart = ''] = raw.split('?');
  const query = Object.fromEntries(new URLSearchParams(queryPart));
  const parts = pathPart.split('/').filter(Boolean).map((p) => { try { return decodeURIComponent(p); } catch { return p; } });
  for (const [pattern, name] of PATTERNS) {
    const want = pattern.split('/').filter(Boolean);
    if (want.length !== parts.length) continue;
    const params = {};
    let ok = true;
    want.forEach((w, i) => {
      if (w.startsWith(':')) params[w.slice(1)] = parts[i];
      else if (w !== parts[i]) ok = false;
    });
    if (ok) return { name, params, query, path: `/${pathPart}` };
  }
  return { name: 'home', params: {}, query, path: '/' };
}

export function link(...parts) {
  return `#/${parts.map((p) => encodeURIComponent(p)).join('/')}`;
}

let onRoute = null;
let depth = 0;
let keyN = 0;
const scrolls = new Map();
export const router = { current: parse(location.hash), key: null };

function stateKey() {
  return `${Date.now().toString(36)}${(keyN++).toString(36)}`;
}

// Before leaving a page: where it was scrolled to.
export function rememberScroll(key, top) {
  if (key) scrolls.set(key, top);
}
export const scrollFor = (key) => scrolls.get(key);

// beforeGo(hash): an overlay's chance to take the navigation (true: it did).
export const hooks = { beforeGo: null };

// overlay: the entry shown is an overlay's (Now Playing's): the page takes its place, one deeper.
export function go(hash, { replace = false, overlay = false } = {}) {
  if (!hash.startsWith('#')) hash = `#${hash}`;
  if (!overlay && !replace && hooks.beforeGo?.(hash)) return;
  if (overlay) {
    depth++;
    history.replaceState({ key: stateKey(), depth }, '', hash);
    fire('forward');
    return;
  }
  if (hash === location.hash && !replace) return;
  if (replace) {
    history.replaceState({ ...history.state, key: history.state?.key ?? stateKey(), depth }, '', hash);
    fire('replace');
  } else {
    depth++;
    history.pushState({ key: stateKey(), depth }, '', hash);
    fire('forward');
  }
}

// The query of the page shown changed (the search box): no new history entry, no new page.
export function setQuery(query) {
  const r = router.current;
  const q = new URLSearchParams(query).toString();
  const hash = `#${r.path}${q ? `?${q}` : ''}`;
  history.replaceState(history.state, '', hash);
  router.current = parse(hash);
}

export function back(fallback = '#/') {
  if (depth > 0 && history.state?.depth > 0) history.back();
  else go(fallback, { replace: true });
}

export const canGoBack = () => depth > 0 && history.state?.depth > 0;

function fire(direction) {
  router.current = parse(location.hash);
  router.key = history.state?.key;
  onRoute?.(router.current, direction);
}

export function startRouter(fn) {
  onRoute = fn;
  if (!history.state?.key) history.replaceState({ key: stateKey(), depth: 0 }, '', location.hash || '#/');
  depth = history.state.depth || 0;
  addEventListener('popstate', (e) => {
    if (!e.state?.key) {
      // A hash typed in the address bar: a new entry the browser made.
      depth++;
      history.replaceState({ key: stateKey(), depth }, '', location.hash);
      fire('forward');
      return;
    }
    // Now Playing's own entry (the same page, the same key) opening or closing: not a new page.
    if (e.state.key === router.key) return;
    const d = e.state.depth ?? 0;
    const direction = d < depth ? 'back' : 'forward';
    depth = d;
    fire(direction);
  });
  // Links within the page go through go(), so each entry gets its key.
  document.addEventListener('click', (e) => {
    const a = e.target.closest?.('a[href^="#/"]');
    if (!a || e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
    e.preventDefault();
    go(a.getAttribute('href'));
  });
  fire('replace');
}
