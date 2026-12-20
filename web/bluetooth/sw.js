// Preload just this remote. It can live below Deck's own service worker or on any HTTPS site.
const files = ['./', 'index.html', 'remote.css', 'remote.js', 'icon.svg', 'manifest.webmanifest'];
const urls = files.map((file) => new URL(file, self.registration.scope).href);
const cacheName = 'deck-bluetooth-1-' + self.registration.scope;

self.addEventListener('install', (event) => {
  event.waitUntil((async () => {
    const cache = await caches.open(cacheName);
    await cache.addAll(urls.map((url) => new Request(url, { cache: 'reload' })));
    await self.skipWaiting();
  })());
});
self.addEventListener('activate', (event) => event.waitUntil(self.clients.claim()));
self.addEventListener('fetch', (event) => {
  if (event.request.method !== 'GET' || !urls.includes(event.request.url)) return;
  event.respondWith(caches.open(cacheName).then(async (cache) => (await cache.match(event.request)) || fetch(event.request)));
});
