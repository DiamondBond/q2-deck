// The player: the Q2's live state, and commands that show on screen at once. Each command lays an
// overlay over the server's state until the server shows it (state-core's settle); a refused one is
// taken off again and its reason shown.

import { cmd, connectEvents, getJSON } from './api.js';
import { reduce, view, settle, position } from './state-core.js';
import { toast } from './ui/toast.js';

const listeners = new Set();
let server = null;
let overlays = [];
let current = null;
let conn = 'connecting';
let info = null;
const libraryListeners = new Set();

export const player = {
  get state() { return current; },
  get connection() { return conn; },
  get info() { return info; },
  set info(value) { info = value; emit(); },
  // Can this Q2 play? Its firmware may lack the player interface: then the page only browses.
  get canPlay() { return info ? info.player !== false : true; },
  subscribe(fn) {
    listeners.add(fn);
    return () => listeners.delete(fn);
  },
  onLibrary(fn) { libraryListeners.add(fn); },
  position(now = performance.now()) { return position(current?.playback, now); },
};

function emit() {
  current = view(server, overlays);
  for (const fn of listeners) fn(current);
}

function recompute() {
  overlays = settle(overlays, server, performance.now());
  emit();
}

let events = null;

// Look for the Q2 often for ms, not backing off: it should be back soon.
export const hurry = (ms) => events?.hurry(ms);

export function startPlayer() {
  events = connectEvents({
    on(type, data) {
      if (type === 'library') {
        for (const fn of libraryListeners) fn(data);
        return;
      }
      server = reduce(server, type, data, performance.now());
      recompute();
    },
    status(s) {
      conn = s;
      emit();
    },
  });
  return events;
}

// An overlay is re-checked now and then too: one answered whose server state never came.
setInterval(() => { if (overlays.length) recompute(); }, 500);

async function send(op, fields, overlay) {
  let o = null;
  if (overlay && server) {
    o = { ...overlay, sentAt: performance.now(), v: null, ackAt: 0 };
    overlays = overlays.filter((x) => x.key !== o.key).concat(o);
    emit();
  }
  const answer = await cmd(op, fields);
  if (o) {
    if (answer.ok) {
      o.v = answer.v ?? (server?.v ?? 0) + 1;
      o.ackAt = performance.now();
    } else {
      overlays = overlays.filter((x) => x !== o);
    }
    recompute();
  }
  if (!answer.ok) toast(answer.error, 'warn');
  return answer;
}

const at = () => performance.now();

export function toggle() {
  const s = current;
  const playing = s?.playback?.status === 'playing';
  if (!s?.track && !playing) return send('play', {});
  const pos = player.position();
  const status = playing ? 'paused' : 'playing';
  return send('toggle', {}, {
    key: 'status',
    apply: (x) => ({ ...x, playback: { ...x.playback, status, posMs: x.playback.status === status ? x.playback.posMs : pos, at: x.playback.status === status ? x.playback.at : at() } }),
    done: (x) => x.playback?.status === status,
  });
}

export const play = () => send('play', {});
export const pause = () => send('pause', {});
export const next = () => send('next', {});
export const prev = () => send('prev', {});

export function seek(ms) {
  ms = Math.max(0, Math.round(ms));
  const len = current?.playback?.lenMs;
  if (len) ms = Math.min(ms, len - 250);
  const stamp = at();
  return send('seek', { ms }, {
    key: 'seek',
    apply: (x) => ({ ...x, playback: { ...x.playback, posMs: ms, at: stamp } }),
    done: (x) => x.playback?.at > stamp && Math.abs(position(x.playback, at()) - (ms + (at() - stamp))) < 1500,
  });
}

export function seekBy(delta) {
  return seek(player.position() + delta);
}

export function setVolume(level) {
  const max = current?.volume?.max ?? 100;
  level = Math.max(0, Math.min(max, Math.round(level)));
  return send('volume', { level }, {
    key: 'volume',
    apply: (x) => ({ ...x, volume: { ...x.volume, level } }),
    done: (x) => x.volume?.level === level,
  });
}

export function setShuffle(mode) {
  return send('shuffle', { mode }, {
    key: 'shuffle',
    apply: (x) => ({ ...x, modes: { ...x.modes, shuffle: mode } }),
    done: (x) => x.modes?.shuffle === mode,
  });
}

export function setRepeat(mode) {
  return send('repeat', { mode }, {
    key: 'repeat',
    apply: (x) => ({ ...x, modes: { ...x.modes, repeat: mode } }),
    done: (x) => x.modes?.repeat === mode,
  });
}

export function setHeart(on) {
  return send('heart', { on }, {
    key: 'heart',
    apply: (x) => ({ ...x, heart: on }),
    done: (x) => x.heart === on,
  });
}

export const jump = (index) => send('jump', { index });
export async function playNextIndex(index) {
  const a = await send('playNext', { index });
  if (a.ok) toast('Plays next', 'ok');
  return a;
}
export const removeIndex = (index) => send('remove', { index });

const MAX_LIST = 5000;

// A list of the library's songs played, from `start`; a list longer than the Q2 takes is cut to
// the 5,000 around the start.
export function playTracks(ids, start = 0) {
  if (!ids.length) return null;
  if (ids.length > MAX_LIST) {
    const from = Math.max(0, Math.min(start - 500, ids.length - MAX_LIST));
    ids = ids.slice(from, from + MAX_LIST);
    start -= from;
  }
  return send('play', { tracks: ids, start });
}

export function shuffleTracks(ids) {
  const list = ids.slice();
  for (let i = list.length - 1; i > 0; i--) {
    const j = Math.floor(Math.random() * (i + 1));
    [list[i], list[j]] = [list[j], list[i]];
  }
  return playTracks(list.slice(0, MAX_LIST), 0);
}

export async function insertTracks(ids, where) {
  if (!ids.length) return null;
  const answer = await send('insert', { tracks: ids.slice(0, MAX_LIST), where });
  if (answer.ok) {
    const what = ids.length === 1 ? 'Song' : `${ids.length.toLocaleString()} songs`;
    toast(where === 'next' ? `${what} will play next` : `${what} added to the queue`, 'ok');
  }
  return answer;
}

// The queue's items, fetched again when its hash changes.
let queueCache = { hash: null, data: null, pending: null };
export async function loadQueue(force = false) {
  const hash = current?.queue?.hash ?? null;
  if (!force && queueCache.data && queueCache.hash === hash) return queueCache.data;
  if (queueCache.pending && queueCache.hash === hash) return queueCache.pending;
  queueCache.hash = hash;
  queueCache.pending = getJSON('/api/queue').then((data) => {
    queueCache = { hash: data.hash ?? hash, data, pending: null };
    return data;
  }, (error) => {
    queueCache.pending = null;
    throw error;
  });
  return queueCache.pending;
}
export const queueData = () => queueCache.data;
