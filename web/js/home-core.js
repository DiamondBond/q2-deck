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
  if (/^[a-z0-9]([a-z0-9-]*[a-z0-9])?$/.test(h) && !/^\d+$/.test(h)) return 'tailnet'; // a short name: MagicDNS's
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

// Where a page in a browser tab moves, once looked at: to the tailnet's address when Deck prefers it
// and this phone reaches it there; else from a Wi-Fi IP to the .local name when the phone reaches
// that; else nowhere (null). An installed icon, and a tab that moved once already, stay.
export function moveTarget({ place, standalone, tried, prefer, tailnetOk, localOk }) {
  if (standalone || tried) return null;
  if (prefer === 'tailnet' && tailnetOk && place !== 'tailnet') return 'tailnet';
  if (place === 'lan' && localOk) return 'local';
  return null;
}

// The sign-in address at origin, with the key from one Deck gave (url, "…/?k=<key>").
export function signInAt(origin, url) {
  try {
    const k = new URL(url).searchParams.get('k');
    return k ? `${origin}/?k=${encodeURIComponent(k)}` : null;
  } catch { return null; }
}

// The address to move to: the sign-in one, the page's place in it kept.
export function moveTo(url, hash) {
  if (!url) return null;
  return hash && hash !== '#' ? url + hash : url;
}

// The phone or computer and browser, for the steps that add Deck: 'iphone' (Safari on an iPhone or
// iPad), 'ios-other' (another browser there), 'android-chrome', 'android-samsung', 'android-firefox',
// 'android-other', 'mac-safari', 'desktop-chromium', 'desktop-firefox' or 'other'.
export function deviceOf(ua = '', touchPoints = 0) {
  const ios = /iPhone|iPad|iPod/.test(ua) || (/Macintosh/.test(ua) && touchPoints > 1); // iPadOS says Mac
  if (ios) return /CriOS|FxiOS|EdgiOS|OPiOS|GSA\//.test(ua) ? 'ios-other' : 'iphone';
  if (/Android/.test(ua)) {
    if (/SamsungBrowser/.test(ua)) return 'android-samsung';
    if (/Firefox/.test(ua)) return 'android-firefox';
    if (/Chrome\//.test(ua)) return 'android-chrome';
    return 'android-other';
  }
  if (/Macintosh/.test(ua) && /Safari\//.test(ua) && !/Chrome|Chromium|Edg\//.test(ua)) return 'mac-safari';
  if (/Firefox\//.test(ua)) return 'desktop-firefox';
  if (/Chrome\/|Chromium\/|Edg\//.test(ua)) return 'desktop-chromium';
  return 'other';
}

export const isPhone = (device) => /^(iphone|ios-|android)/.test(device);

// The steps that put Deck on the Home Screen (or a computer's Dock or app list): each an icon from the
// sprite and its text, **bold** for what's on the button.
export function addSteps(device) {
  switch (device) {
    case 'iphone':
      return [
        { icon: 'more', text: 'Tap **⋯** beside the address bar, then **Share** (or **Share** right away, if Safari shows it)' },
        { icon: 'add-square', text: 'Scroll down and tap **Add to Home Screen**' },
        { icon: 'check', text: 'Leave **Open as Web App** on, if it’s there, and tap **Add**' },
      ];
    case 'ios-other':
      return [
        { icon: 'share', text: 'Tap **Share** (in Chrome, at the right of the address bar)' },
        { icon: 'add-square', text: 'Tap **Add to Home Screen**' },
        { icon: 'check', text: 'Tap **Add**' },
      ];
    case 'android-chrome':
    case 'android-other':
      return [
        { icon: 'kebab', text: 'Tap **⋮** at the top right' },
        { icon: 'add-square', text: 'Tap **Add to Home screen**' },
        { icon: 'check', text: 'Tap **Add** (or **Install**)' },
      ];
    case 'android-samsung':
      return [
        { icon: 'menu', text: 'Tap **☰** at the bottom right' },
        { icon: 'add-square', text: 'Tap **Add page to**, then **Home screen**' },
        { icon: 'check', text: 'Tap **Add**' },
      ];
    case 'android-firefox':
      return [
        { icon: 'kebab', text: 'Tap **⋮**' },
        { icon: 'add-square', text: 'Tap **Add to Home screen**' },
        { icon: 'check', text: 'Tap **Add**' },
      ];
    case 'mac-safari':
      return [
        { icon: 'share', text: 'Choose **File**, then **Add to Dock**' },
        { icon: 'check', text: 'Click **Add**' },
      ];
    case 'desktop-chromium':
      return [
        { icon: 'kebab', text: 'Open the browser’s menu, **⋮** (or **…** in Edge)' },
        { icon: 'add-square', text: 'Choose **Cast, save, and share**, then **Install page as app** or **Create shortcut** (in Edge, **Apps**, then **Install this site as an app**)' },
        { icon: 'check', text: 'Tick **Open as window**, if it asks, and click **Install** or **Create**' },
      ];
    default:
      return [];
  }
}

// The hotspot button (iPhone and iPad): a shortcut the person makes once, one action, Set Personal
// Hotspot On, which a page can run by its name; and the steps to make it.
export const HOTSPOT_SHORTCUT = 'Deck Hotspot';
export const runShortcut = (name) => `shortcuts://run-shortcut?name=${encodeURIComponent(name)}`;
export const NEW_SHORTCUT = 'shortcuts://create-shortcut';

export function hotspotSteps() {
  return [
    { icon: 'add-square', text: 'Tap **Open Shortcuts**: it opens a new shortcut' },
    { icon: 'search', text: 'Search for **Set Personal Hotspot** and tap it, so it reads **Turn Personal Hotspot On**' },
    { icon: 'pencil', text: `Rename the shortcut **${HOTSPOT_SHORTCUT}** at the top, and tap **Done**` },
    { icon: 'check', text: 'Come back here and tap **Test**' },
  ];
}

// What the Q2 needs to join the hotspot: joined once, and looking for it (Smart Wi-Fi off).
// smartWifi: Q2 Pod's setting, null where Deck can't read it.
export function q2HotspotSteps(smartWifi) {
  const steps = [{ icon: 'device', text: 'Join your iPhone’s hotspot on the Q2 once: **System settings → Wi-Fi**' }];
  if (smartWifi === true) steps.push({ icon: 'warn', text: 'Turn off **Smart Wi-Fi** in **System settings → Power**: while it’s on, the Q2 stops looking for Wi-Fi after 5 minutes' });
  else if (smartWifi === null || smartWifi === undefined) steps.push({ icon: 'device', text: 'Keep **Smart Wi-Fi** off (**System settings → Power**), so the Q2 keeps looking for Wi-Fi' });
  return steps;
}

// The steps' text as runs: [text, bold] pairs, for **bold** marked words.
export function runs(text) {
  return String(text).split('**').map((t, i) => [t, i % 2 === 1]).filter(([t]) => t);
}
