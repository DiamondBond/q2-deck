// The player's state as the page keeps it, pure: the server's events folded in, what the page has
// asked for and not yet seen laid over it, the position between events, and the queue's order.

// The server's state after an SSE event. `at` (the page's clock, ms) is when it came: the position is
// counted on from there while playing.
export function reduce(server, type, data, at) {
  if (type === 'state') return stamp({ ...data }, at);
  if (type === 'patch') {
    if (!server) return null; // a patch with nothing to patch: the next state event sets it
    return stamp({ ...server, ...data }, at, 'playback' in data);
  }
  return server;
}

function stamp(state, at, moved = true) {
  if (moved && state.playback) state.playback = { ...state.playback, at };
  return state;
}

// Overlays: { key, apply(state) → state, done(state) → bool, v, ackAt }. One per key, the latest
// replacing the one before. The view is the server's state with each still-pending overlay applied.
export function view(server, overlays) {
  let s = server;
  if (!s) return s;
  for (const o of overlays) s = o.apply(s);
  return s;
}

// The overlays still standing once the server's state is `server` at time `now`: an overlay goes
// when the server shows what it asked for, or (answered) once the server's version has reached the
// answer's and `grace` ms have gone by: then the server's word is final.
export function settle(overlays, server, now, grace = 1500) {
  if (!server) return overlays;
  return overlays.filter((o) => {
    if (o.done(server)) return false;
    if (o.v != null && server.v >= o.v && now - o.ackAt > grace) return false;
    return now - o.sentAt < 8000; // never answered at all: give up on it
  });
}

// Where the song is at `now`: posMs, counted on while playing, held to its length.
export function position(playback, now) {
  if (!playback) return 0;
  let pos = playback.posMs || 0;
  if (playback.status === 'playing' && playback.at != null) pos += Math.max(0, now - playback.at);
  return playback.lenMs > 0 ? Math.min(pos, playback.lenMs) : pos;
}

// The queue split for showing: what played before, the playing song, and what comes next in the
// order it will play. With upNext the play order isn't the queue's own (shuffle): next is those, and
// `rest` the queue's other songs. items: the /api/queue items, each { i, … }.
export function queueParts(items, queue) {
  const pos = queue?.pos ?? -1;
  const byIndex = new Map(items.map((it) => [it.i, it]));
  const current = byIndex.get(pos) || null;
  const upNext = queue?.upNext || [];
  if (upNext.length) {
    const next = upNext.map((i) => byIndex.get(i)).filter(Boolean);
    const taken = new Set(upNext);
    taken.add(pos);
    const rest = items.filter((it) => !taken.has(it.i));
    return { history: [], current, next, rest };
  }
  return {
    history: items.filter((it) => it.i < pos),
    current,
    next: items.filter((it) => it.i > pos),
    rest: [],
  };
}

// The firmware's modes, with the short names the menus show.
export const SHUFFLE = [
  { value: 0, label: 'Off' },
  { value: 1, label: 'Songs' },
  { value: 2, label: 'Songs in Album' },
  { value: 3, label: 'Albums' },
  { value: 4, label: 'Albums & Songs' },
];
export const REPEAT = [
  { value: 0, label: 'One Song', note: 'Stops after this song' },
  { value: 1, label: 'One Album', note: 'Stops after this album' },
  { value: 2, label: 'Play All', note: 'Stops at the end' },
  { value: 3, label: 'Repeat Song' },
  { value: 4, label: 'Repeat Album' },
  { value: 5, label: 'Repeat All' },
];
