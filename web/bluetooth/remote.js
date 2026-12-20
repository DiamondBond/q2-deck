// One encrypted GATT characteristic. No HTTP requests for the player, and no sign-in key in
// this page. The chooser must open from a tap, even after the browser has seen this Q2 before.
const SERVICE = '036b6fd3-0010-489c-bbd8-59fd63bd101a';
const CONTROL = '036b6fd3-0011-489c-bbd8-59fd63bd101a';
const $ = (id) => document.getElementById(id);
const instructions = $('instructions').cloneNode(true);
const encoder = new TextEncoder();
const decoder = new TextDecoder();
let link = null;
let song = null;
let dragging = null;

function showSetup(heading, message) {
  $('heading').textContent = heading;
  $('instructions').textContent = message;
  $('player').hidden = true;
  $('setup').hidden = false;
  $('choose').hidden = !!link;
  $('pair').hidden = true;
  $('code').value = '';
  $('disconnect').hidden = !link;
  $('disconnect').textContent = 'Cancel';
  $('connection').textContent = link?.device?.name || 'Bluetooth Remote';
  $('connection').classList.remove('live');
  $('notice').textContent = '';
}

function reset(message = '') {
  const old = link;
  link = song = dragging = null;
  clearTimeout(old?.timer);
  if (old?.device?.gatt?.connected) old.device.gatt.disconnect();
  $('disconnect').disabled = false;
  showSetup('Connect your Q2', '');
  $('instructions').replaceWith(instructions.cloneNode(true));
  $('notice').textContent = message;
}

async function choose() {
  const current = link = { queue: Promise.resolve() };
  showSetup('Choose your Q2', 'Select the Deck name shown on your Q2.');
  try {
    const device = await navigator.bluetooth.requestDevice({ filters: [{ services: [SERVICE] }] });
    if (link !== current) return;
    current.device = device;
    device.addEventListener('gattserverdisconnected', () => {
      if (link === current) reset('Bluetooth disconnected. Choose your Q2 to connect again.');
    }, { once: true });
    showSetup('Connecting…', 'Keep your Q2 nearby. Accept the Bluetooth pairing prompt if it appears.');
    const server = await device.gatt.connect();
    if (link !== current) {
      if (link?.device !== device) server.disconnect();
      return;
    }
    const service = await server.getPrimaryService(SERVICE);
    current.control = await service.getCharacteristic(CONTROL);
    if (link !== current) return;
    showSetup('Enter the code', 'Use the six digits under Bluetooth Remote on the Q2. Accept pairing if your phone asks.');
    $('pair').hidden = false;
    $('pair').querySelector('button').disabled = false;
    $('code').focus();
  } catch (error) {
    if (link !== current) return;
    if (error.name === 'NotFoundError' && !current.device) reset();
    else reset('Couldn’t connect. Check Bluetooth on both devices and turn on Bluetooth Remote in Deck.');
  }
}

// Older Web Bluetooth implementations call the write-with-response method writeValue.
function write(control, line) {
  const data = encoder.encode(line);
  return control.writeValueWithResponse ? control.writeValueWithResponse(data) : control.writeValue(data);
}

async function signIn(event) {
  event.preventDefault();
  const current = link;
  const submit = $('pair').querySelector('button');
  if (!current?.control || submit.disabled || !/^[0-9]{6}$/.test($('code').value)) return;
  submit.disabled = true;
  $('notice').textContent = '';
  try {
    await write(current.control, 'code ' + $('code').value);
    if (link !== current) return;
    $('code').value = '';
    $('pair').hidden = true;
    current.signedIn = true;
    update();
  } catch {
    if (link !== current) return;
    submit.disabled = false;
    $('code').value = '';
    $('notice').textContent = 'Couldn’t sign in. Check the Bluetooth code and allow pairing. After ten tries, wait a minute.';
    $('code').focus();
  }
}

function disconnect() {
  const old = link;
  if (!old?.signedIn) return reset();
  old.signedIn = false;
  clearTimeout(old.timer);
  $('disconnect').disabled = true;
  const finish = () => {
    if (link === old) reset();
  };
  // Give the Q2 a chance to forget this session even if the OS keeps the Bluetooth link open.
  const timer = setTimeout(finish, 1000);
  old.queue.then(() => { if (link === old) return write(old.control, 'bye'); })
    .catch(() => {}).finally(() => { clearTimeout(timer); finish(); });
}

// Only one GATT operation at a time. A queued command belongs to this connection alone.
// Read after each write and while visible, so a change at the wheel or on Wi-Fi shows here.
function update(line) {
  const current = link;
  if (!current?.signedIn) return;
  clearTimeout(current.timer);
  current.queue = current.queue.then(async () => {
    if (link !== current || !current.signedIn) return;
    if (line) await write(current.control, line);
    if (link !== current || !current.signedIn) return;
    const bytes = await current.control.readValue();
    if (link !== current || !current.signedIn) return;
    paint(JSON.parse(decoder.decode(bytes)));
    clearTimeout(current.timer);
    if (!document.hidden) current.timer = setTimeout(update, 2000);
  }).catch(() => {
    if (link === current && current.signedIn) reset('The Q2 stopped answering. Check Bluetooth Remote for a new code and reconnect.');
  });
}

function time(ms) {
  const s = Math.floor(ms / 1000);
  return Math.floor(s / 60) + ':' + String(s % 60).padStart(2, '0');
}

function progress() {
  if (!song?.ready || document.hidden) return;
  const elapsed = song.posMs + (song.status === 'playing' ? performance.now() - song.at : 0);
  if (dragging !== 'seek') $('seek').value = elapsed;
  $('elapsed').textContent = time(song.lenMs ? Number($('seek').value) : elapsed);
  $('seek').setAttribute('aria-valuetext', $('elapsed').textContent);
}

const outputs = { jack: 'Headphones', bluetooth: 'Bluetooth', usb: 'USB', airplay: 'AirPlay' };

function paint(s) {
  const playing = s.status === 'playing';
  song = { ...s, at: performance.now() };
  $('setup').hidden = true;
  $('player').hidden = false;
  $('connection').textContent = 'Connected · ' + (link.device.name || 'Q2');
  $('connection').classList.add('live');
  $('disconnect').textContent = 'Disconnect';
  $('player').querySelector('fieldset').disabled = !s.ready;
  $('title').textContent = s.ready ? s.title || 'Nothing playing' : 'Waiting for the player…';
  $('artist').textContent = s.artist || '';
  $('album').textContent = s.album || '';
  $('heart').disabled = !s.ready || !s.title;
  $('heart').setAttribute('aria-pressed', String(!!s.heart));
  $('toggle').setAttribute('aria-label', playing ? 'Pause' : 'Play');
  $('playIcon').setAttribute('d', playing ? 'M6 5h4v14H6zM14 5h4v14h-4z' : 'M6 4v16l14-8z');
  $('seek').disabled = !s.lenMs;
  $('seek').max = s.lenMs || 0;
  $('length').textContent = s.lenMs ? time(s.lenMs) : '–:––';
  if (!s.ready) $('elapsed').textContent = '–:––';
  progress();
  if (dragging !== 'volume') {
    $('volume').max = s.max || 100;
    $('volume').value = s.volume ?? 0;
    $('level').value = s.volume ?? '–';
  }
  $('shuffle').selectedIndex = s.shuffle ?? 0;
  $('repeat').selectedIndex = s.repeat ?? 2;
  $('output').textContent = s.output ? 'Q2 audio · ' + (outputs[s.output] || s.output) : '';
  $('notice').textContent = s.error || '';
}

$('choose').onclick = choose;
$('disconnect').onclick = disconnect;
$('pair').onsubmit = signIn;
for (const op of ['prev', 'toggle', 'next']) $(op).onclick = () => update(op);
$('heart').onclick = () => update('heart ' + (song.heart ? 0 : 1));
for (const mode of ['shuffle', 'repeat']) $(mode).onchange = () => update(mode + ' ' + $(mode).selectedIndex);
for (const id of ['seek', 'volume']) {
  const input = $(id);
  input.oninput = () => {
    dragging = id;
    if (id === 'volume') $('level').value = input.value;
    else progress();
  };
  input.onchange = () => {
    dragging = null;
    update(id + ' ' + input.value);
  };
  input.onpointercancel = input.onblur = () => { dragging = null; };
}

setInterval(progress, 400);
document.addEventListener('visibilitychange', () => {
  if (!document.hidden) update();
  else clearTimeout(link?.timer);
});
addEventListener('pagehide', () => { if (link) reset(); });

async function keepOffline() {
  $('offline').textContent = 'Keep this tab open when you leave Wi-Fi.';
  if (!navigator.serviceWorker) return;
  try {
    const reg = await navigator.serviceWorker.register('./sw.js');
    const ready = () => { $('offline').textContent = 'Ready offline. Bookmark this page in this browser.'; };
    if (reg.active?.state === 'activated') ready();
    else {
      const worker = reg.installing || reg.waiting || reg.active;
      worker?.addEventListener('statechange', () => { if (worker.state === 'activated') ready(); });
    }
  } catch { /* A browser without offline storage can still use the open page. */ }
}

if (!window.isSecureContext || !navigator.bluetooth?.requestDevice) {
  $('choose').hidden = true;
  $('heading').textContent = window.isSecureContext ? 'Use a Bluetooth browser' : 'Open over HTTPS';
  $('instructions').textContent = (window.isSecureContext ? '' :
    'This address can’t use Bluetooth. Open the remote once from Deck’s Tailscale HTTPS address or a trusted HTTPS site. ') +
    'Use Chrome on Android or a Web Bluetooth browser such as Bluefy on iPhone.';
} else {
  keepOffline();
}
