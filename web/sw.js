// Deck's service worker, registered only on a secure address (home.js: a tailnet's HTTPS name, or
// localhost): the page's own files come from the Q2 as always, and are kept as they come, so with the
// Q2 out of reach an icon still opens the page, which says so and reconnects by itself. The API, EQ
// Studio's editor and the manifest always go to the Q2, never kept.

const KEPT = 'deck-page-1';
const WAIT_MS = 4000; // a Q2 that doesn't answer by then: the kept page, the Q2's answer if it comes first

self.addEventListener('install', () => self.skipWaiting());

self.addEventListener('activate', (event) => {
  event.waitUntil((async () => {
    for (const name of await caches.keys()) if (name.startsWith('deck-page-') && name !== KEPT) await caches.delete(name);
    await self.clients.claim();
  })());
});

const pageFile = (url) => url.origin === self.location.origin && !url.pathname.startsWith('/api/') &&
  !url.pathname.startsWith('/bluetooth/') && !url.pathname.startsWith('/eq/') && url.pathname !== '/sw.js' && url.pathname !== '/manifest.webmanifest';

self.addEventListener('fetch', (event) => {
  const request = event.request;
  if (request.method !== 'GET') return;
  const url = new URL(request.url);
  if (!pageFile(url)) return;
  // Every page load is the one page, the icon's /?k=… sign-in among them.
  const key = request.mode === 'navigate' ? '/' : url.pathname;
  event.respondWith(fresh(request, key));
});

async function fresh(request, key) {
  const kept = await caches.open(KEPT);
  const network = fetch(request).then((response) => {
    // A redirect (the sign-in's) or an error isn't the page: only a whole answer is kept.
    if (response.ok && response.type === 'basic') kept.put(key, response.clone()).catch(() => {});
    return response;
  });
  network.catch(() => {}); // answered from what's kept instead
  const late = new Promise((resolve) => { setTimeout(resolve, WAIT_MS); }).then(async () => (await kept.match(key)) || network);
  try {
    return await Promise.race([network, late]);
  } catch {
    return (await kept.match(key)) || Response.error();
  }
}
