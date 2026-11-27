// Synced lyrics: which line is being sung.

// The line playing at `ms`: the last whose time has come, -1 before the first. `lead` ms early, so
// the line lights as it starts rather than just after.
export function lineAt(lines, ms, lead = 200) {
  let lo = 0;
  let hi = lines.length - 1;
  let found = -1;
  const t = ms + lead;
  while (lo <= hi) {
    const mid = (lo + hi) >> 1;
    if (lines[mid].ms <= t) {
      found = mid;
      lo = mid + 1;
    } else hi = mid - 1;
  }
  return found;
}

// Lines as shown: blank lines (an instrumental gap) kept as one "♪" line, untimed lyrics as they are.
export function tidy(lyrics) {
  if (!lyrics?.lines?.length) return [];
  const out = [];
  for (const line of lyrics.lines) {
    const text = String(line.text ?? '').trim();
    if (!text) {
      if (lyrics.synced && out.length && out[out.length - 1].text !== '♪') out.push({ ms: line.ms, text: '♪', gap: true });
      continue;
    }
    out.push({ ms: line.ms || 0, text });
  }
  while (out.length && out[out.length - 1].gap) out.pop();
  return out;
}
