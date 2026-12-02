// Where the page is, for the Home Screen: an address the next network changes (the Q2's IP on this
// Wi-Fi), its .local name, which every Wi-Fi the Q2 joins answers, or a tailnet's, which reaches it
// from anywhere Tailscale does. No DOM: web-test checks it.

const octets = (host) => {
  const m = /^(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})$/.exec(host);
  if (!m) return null;
  const n = m.slice(1).map(Number);
  return n.every((x) => x <= 255) ? n : null;
};

// 'lan' for a private IPv4 address (what the QR code holds), 'local' for a .local name, 'tailnet'
// for Tailscale's addresses and names, 'localhost', else 'other'.
export function placeOf(host) {
  const h = String(host || '').toLowerCase().replace(/\.$/, '');
  if (h === 'localhost' || h === '127.0.0.1' || h === '[::1]') return 'localhost';
  if (h.endsWith('.local')) return 'local';
  if (h.endsWith('.ts.net')) return 'tailnet';
  const n = octets(h);
  if (!n) return 'other';
  if (n[0] === 100 && n[1] >= 64 && n[1] < 128) return 'tailnet'; // 100.64.0.0/10
  if (n[0] === 10 || (n[0] === 172 && n[1] >= 16 && n[1] < 32) || (n[0] === 192 && n[1] === 168) ||
      (n[0] === 169 && n[1] === 254)) return 'lan';
  return 'other';
}

// Whether a page at host should move to the .local name: only from a Wi-Fi address, only in a
// browser tab (an installed icon leaving its address would open outside the app), only when Deck
// answers there, and once per tab (Back to the old address stays there).
export function shouldMove({ host, standalone, local, tried }) {
  return placeOf(host) === 'lan' && !standalone && !!local && !tried;
}

// The address to move to: the sign-in one, the page's place in it kept.
export function moveTo(url, hash) {
  if (!url) return null;
  return hash && hash !== '#' ? url + hash : url;
}
