// The Q2's screen stream (docs/api.md, "The Q2's screen"): frames cut from the bytes as they come,
// RGB565 pixels made RGBA, and a click wheel's turning made ticks. Pure.

export const SCREEN_W = 375;
export const SCREEN_H = 320;
export const HEADER = 20;
const MAGIC = 0x43533251; // "Q2SC" little-endian

export const KIND = { KEY: 1, RECT: 2, OFF: 3, ALIVE: 4 };

// The header at `at`: { kind, flags, x, y, w, h, len }, or null when the magic isn't there.
//   u8[4] "Q2SC", u8 kind, u8 flags, u16 reserved, u16 x, y, w, h, u32 len (little-endian)
export function parseHeader(view, at = 0) {
  if (view.getUint32(at, true) !== MAGIC) return null;
  return {
    kind: view.getUint8(at + 4),
    flags: view.getUint8(at + 5),
    x: view.getUint16(at + 8, true),
    y: view.getUint16(at + 10, true),
    w: view.getUint16(at + 12, true),
    h: view.getUint16(at + 14, true),
    len: view.getUint32(at + 16, true),
  };
}

// Bytes in, whole frames out: push() each chunk the stream gives, take what it returns.
export class FrameReader {
  constructor() {
    this.buf = new Uint8Array(0);
  }

  push(chunk) {
    if (this.buf.length) {
      const joined = new Uint8Array(this.buf.length + chunk.length);
      joined.set(this.buf);
      joined.set(chunk, this.buf.length);
      this.buf = joined;
    } else this.buf = chunk;
    const frames = [];
    let at = 0;
    const view = new DataView(this.buf.buffer, this.buf.byteOffset, this.buf.byteLength);
    while (this.buf.length - at >= HEADER) {
      const header = parseHeader(view, at);
      if (!header) throw new Error('The screen stream is out of step');
      const start = at + HEADER;
      if (this.buf.length < start + header.len) break;
      frames.push({ ...header, payload: this.buf.subarray(start, start + header.len) });
      at = start + header.len;
    }
    // What's left starts the next frame; copied so the chunk it came in can go.
    this.buf = at ? this.buf.slice(at) : this.buf;
    return frames;
  }
}

// RGB565 (little-endian u16 per pixel) into RGBA, each channel widened with its top bits repeated
// so white is 255, not 248.
export function rgb565ToRgba(src, dst) {
  const n = Math.min(src.length >> 1, dst.length >> 2);
  for (let i = 0, s = 0, d = 0; i < n; i++, s += 2, d += 4) {
    const v = src[s] | (src[s + 1] << 8);
    const r = v >> 11;
    const g = (v >> 5) & 63;
    const b = v & 31;
    dst[d] = (r << 3) | (r >> 2);
    dst[d + 1] = (g << 2) | (g >> 4);
    dst[d + 2] = (b << 3) | (b >> 2);
    dst[d + 3] = 255;
  }
  return n;
}

// A pointer at (x, y) from the wheel's centre: its angle, degrees clockwise from the top.
export function angleOf(x, y) {
  return ((Math.atan2(x, -y) * 180) / Math.PI + 360) % 360;
}

// The click wheel's turning: angles fed in as a finger goes round, whole ticks out (positive
// clockwise), the fraction kept for the next move. `perTurn` ticks a full turn.
export class WheelTracker {
  constructor(perTurn = 28) {
    this.step = 360 / perTurn;
    this.last = null;
    this.rest = 0;
  }

  start(angle) {
    this.last = angle;
    this.rest = 0;
  }

  // Ticks for the move to `angle`.
  move(angle) {
    if (this.last == null) {
      this.start(angle);
      return 0;
    }
    let d = angle - this.last;
    if (d > 180) d -= 360;
    if (d < -180) d += 360;
    this.last = angle;
    this.rest += d / this.step;
    const ticks = this.rest > 0 ? Math.floor(this.rest + 1e-9) : Math.ceil(this.rest - 1e-9);
    this.rest -= ticks;
    return ticks;
  }
}

// A screen's point (client pixels in its box `rect`) as the Q2's pixel, held to the screen.
export function toScreen(clientX, clientY, rect) {
  const x = Math.floor(((clientX - rect.left) / rect.width) * SCREEN_W);
  const y = Math.floor(((clientY - rect.top) / rect.height) * SCREEN_H);
  return { x: Math.max(0, Math.min(SCREEN_W - 1, x)), y: Math.max(0, Math.min(SCREEN_H - 1, y)) };
}

// Wheel deltas (a mouse's or a trackpad's) summed into ticks: one per `per` pixels.
export class ScrollTicks {
  constructor(per = 50) {
    this.per = per;
    this.sum = 0;
  }

  add(deltaY, deltaMode = 0) {
    this.sum += deltaMode === 1 ? deltaY * (this.per / 3) : deltaMode === 2 ? deltaY * this.per * 4 : deltaY;
    const ticks = this.sum > 0 ? Math.floor(this.sum / this.per) : Math.ceil(this.sum / this.per);
    this.sum -= ticks * this.per;
    return ticks;
  }
}
