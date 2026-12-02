// Lock Screen Controls, the parts with no browser in them (lockscreen.js has the rest): when the
// silence that keeps them there ends, and the silence itself.

// Paused, or nothing loaded, this long: the silence ends and the controls go, as the phone's battery
// matters more than a lock screen nobody is using. A tap in Deck brings them back.
export const IDLE_MS = 15 * 60 * 1000;
// The Q2 out of reach this long: the same.
export const AWAY_MS = 60 * 1000;

// The lock screen's progress bar (setPositionState's) for a paused song, sent again now and then:
// its rate can't be 0, and with the silence playing, the phone moves it on. null without a length.
export function positionFor(state, posMs) {
  const len = state?.playback?.lenMs;
  if (!state?.track || !(len > 0)) return null;
  const duration = len / 1000;
  return { duration, position: Math.min(Math.max((posMs || 0) / 1000, 0), duration), playbackRate: 1 };
}

// Whether the silence goes on. `since` says when the Q2 went idle and out of reach (0: it isn't);
// the answer has them as of `now`, and stop once either has lasted long enough.
export function idleCheck(since, state, connection, now) {
  const idle = !state?.track || state.playback?.status !== 'playing';
  const away = connection !== 'live';
  const next = { idle: idle ? since?.idle || now : 0, away: away ? since?.away || now : 0 };
  const stop = (next.idle > 0 && now - next.idle >= IDLE_MS) || (next.away > 0 && now - next.away >= AWAY_MS);
  return { since: next, stop };
}

// The silence: a WAV, 16-bit mono at 8 kHz, of `seconds`. Not quite zero: a ±1 step here and there
// (−90 dB, nothing anyone hears), in case a route sleeps on digital silence. Fixed, so it's the same
// every time.
export function silenceWav(seconds = 10, rate = 8000) {
  const samples = Math.round(seconds * rate);
  const bytes = new Uint8Array(44 + samples * 2);
  const v = new DataView(bytes.buffer);
  const text = (at, s) => { for (let i = 0; i < s.length; i++) bytes[at + i] = s.charCodeAt(i); };
  text(0, 'RIFF');
  v.setUint32(4, 36 + samples * 2, true);
  text(8, 'WAVE');
  text(12, 'fmt ');
  v.setUint32(16, 16, true); // the fmt chunk's size
  v.setUint16(20, 1, true); // PCM
  v.setUint16(22, 1, true); // mono
  v.setUint32(24, rate, true);
  v.setUint32(28, rate * 2, true); // bytes a second
  v.setUint16(32, 2, true); // bytes a frame
  v.setUint16(34, 16, true); // bits
  text(36, 'data');
  v.setUint32(40, samples * 2, true);
  let seed = 12345;
  for (let i = 0; i < samples; i++) {
    seed = (seed * 1103515245 + 12345) >>> 0;
    const step = (seed >>> 16) % 64; // mostly zero
    v.setInt16(44 + i * 2, step === 0 ? 1 : step === 1 ? -1 : 0, true);
  }
  return bytes;
}
