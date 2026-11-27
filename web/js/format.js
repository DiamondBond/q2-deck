// Numbers and words for the page: times, durations, counts, initials.

const nf = new Intl.NumberFormat();

// 61200 → "1:01", 3725000 → "1:02:05".
export function clock(ms) {
  if (!Number.isFinite(ms) || ms < 0) ms = 0;
  const s = Math.floor(ms / 1000);
  const h = Math.floor(s / 3600);
  const m = Math.floor((s % 3600) / 60);
  const ss = String(s % 60).padStart(2, '0');
  return h ? `${h}:${String(m).padStart(2, '0')}:${ss}` : `${m}:${ss}`;
}

// What's left, as Apple shows it: "-3:00". Whole seconds rounded up so it reaches -0:00 at the end.
export function remaining(pos, len) {
  if (!len) return '--:--';
  const left = Math.max(0, len - pos);
  return `-${clock(Math.ceil(left / 1000) * 1000)}`;
}

// 2_880_000 → "48 minutes", 4_320_000 → "1 hour, 12 minutes".
export function duration(ms) {
  const min = Math.round((ms || 0) / 60000);
  if (min < 60) return count(Math.max(min, ms ? 1 : 0), 'minute');
  const h = Math.floor(min / 60);
  const m = min % 60;
  return m ? `${count(h, 'hour')}, ${count(m, 'minute')}` : count(h, 'hour');
}

export function count(n, word, words = `${word}s`) {
  return `${nf.format(n)} ${n === 1 ? word : words}`;
}

export const number = (n) => nf.format(n);

// "The Dark Side" → "DS", "Ödön" → "Ö", "" → "♪".
export function initials(name) {
  const words = String(name || '').replace(/^the\s+/i, '').split(/[\s\-_/.]+/u)
    .map((w) => w.replace(/[^\p{L}\p{N}]/gu, '')).filter(Boolean);
  if (!words.length) return '♪';
  const first = [...words[0]][0];
  const second = words.length > 1 ? [...words[words.length - 1]][0] : '';
  return (first + second).toUpperCase();
}

// A stable hue from an id: the placeholder of an album without a picture.
export function hue(id) {
  let h = 2166136261;
  for (const c of String(id)) {
    h ^= c.codePointAt(0);
    h = Math.imul(h, 16777619);
  }
  return (h >>> 0) % 360;
}

// The sample rate and depth as a badge says them: "FLAC 16/44.1".
export function quality(format) {
  if (!format) return '';
  const parts = [];
  if (format.codec) parts.push(format.codec);
  if (format.bits && format.sampleRate) parts.push(`${format.bits}/${+(format.sampleRate / 1000).toFixed(1)}`);
  else if (format.kbps) parts.push(`${format.kbps} kbps`);
  return parts.join(' ');
}
