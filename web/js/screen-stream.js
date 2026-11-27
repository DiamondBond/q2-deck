// The Q2's screen, live: /api/screen read as it comes, its frames drawn into a 375 × 320 canvas.
// Stopped (the fetch aborted) while nobody's looking, to spare the Q2; a dropped stream is opened
// again, waiting 1 s, then 2, 4… to 15.

import { request } from './api.js';
import { FrameReader, rgb565ToRgba, KIND, SCREEN_W, SCREEN_H } from './screen-core.js';

async function inflate(bytes) {
  const stream = new Blob([bytes]).stream().pipeThrough(new DecompressionStream('deflate-raw'));
  return new Uint8Array(await new Response(stream).arrayBuffer());
}

export class ScreenStream {
  // onState('connecting' | 'live' | 'off' | 'lost' | 'busy' | 'unsupported'), onDraw(): the canvas
  // changed. In 'busy', `message` is the server's reason.
  constructor({ onState, onDraw, fps = 20 }) {
    this.onState = onState;
    this.onDraw = onDraw;
    this.fps = fps;
    this.canvas = document.createElement('canvas');
    this.canvas.width = SCREEN_W;
    this.canvas.height = SCREEN_H;
    this.ctx = this.canvas.getContext('2d');
    this.hasFrame = false;
    this.running = false;
    this.delay = 1000;
    this.stats = { frames: 0, bytes: 0, fps: 0, bps: 0, latency: null, since: performance.now() };
    this.inputAt = 0;
    this.state = null;
  }

  set(state) {
    if (state === this.state) return;
    this.state = state;
    this.onState(state);
  }

  // An input just went: the next frame's delay after it is the latency shown in the debug overlay.
  markInput() {
    this.inputAt = performance.now();
  }

  start() {
    if (this.running) return;
    this.running = true;
    this.open();
  }

  stop() {
    this.running = false;
    clearTimeout(this.timer);
    clearTimeout(this.watchdog);
    this.abort?.abort();
    this.abort = null;
  }

  async open() {
    if (!this.running) return;
    clearTimeout(this.timer);
    this.abort?.abort();
    const abort = new AbortController();
    this.abort = abort;
    if (!this.hasFrame) this.set('connecting');
    let response;
    try {
      response = await fetch(`/api/screen?fps=${this.fps}`, { signal: abort.signal, cache: 'no-store', credentials: 'same-origin' });
    } catch {
      if (!abort.signal.aborted) this.retry();
      return;
    }
    if (response.status === 401) {
      await request('GET', '/api/info').catch(() => {}); // the PIN screen, then again
      this.retry(0);
      return;
    }
    if (response.status === 404 || response.status === 501) {
      this.set('unsupported');
      this.running = false;
      return;
    }
    // The screen can't be read now, or four pages already watch it: why, and again in a while.
    if (response.status === 503) {
      let why = "The Q2's screen can't be shown right now.";
      try { why = (await response.json()).error || why; } catch { /* as it is */ }
      this.message = why;
      this.set('busy');
      this.timer = setTimeout(() => this.open(), 10000);
      return;
    }
    if (!response.ok || !response.body) {
      this.retry();
      return;
    }
    const reader = response.body.getReader();
    const frames = new FrameReader();
    let chain = Promise.resolve();
    this.kick();
    try {
      for (;;) {
        const { value, done } = await reader.read();
        if (done) break;
        this.kick();
        this.stats.bytes += value.length;
        for (const f of frames.push(value)) chain = chain.then(() => this.frame(f));
      }
    } catch {
      // Aborted, or the connection went: below.
    }
    if (this.abort === abort && !abort.signal.aborted) this.retry();
  }

  // Nothing for 12 s, not even a keep-alive: the stream is dead though it didn't say.
  kick() {
    clearTimeout(this.watchdog);
    this.watchdog = setTimeout(() => { if (this.running) this.open(); }, 12000);
  }

  retry(wait = this.delay) {
    if (!this.running) return;
    this.set('lost');
    this.timer = setTimeout(() => this.open(), wait);
    this.delay = Math.min(this.delay * 2, 15000);
  }

  async frame(f) {
    if (f.kind === KIND.ALIVE) return;
    if (f.kind === KIND.OFF) {
      this.set('off');
      return;
    }
    if (f.kind !== KIND.KEY && f.kind !== KIND.RECT) return;
    if (!f.w || !f.h) return;
    let px = f.payload;
    if (f.flags === 1) {
      try { px = await inflate(px); } catch { return; }
    }
    const img = this.ctx.createImageData(f.w, f.h);
    rgb565ToRgba(px, img.data);
    this.ctx.putImageData(img, f.x, f.y);
    this.hasFrame = true;
    this.delay = 1000;
    this.stats.frames++;
    if (this.inputAt) {
      this.stats.latency = Math.round(performance.now() - this.inputAt);
      this.inputAt = 0;
    }
    this.set('live');
    this.onDraw();
  }

  // Frames and bytes a second since it was last asked.
  measure() {
    const now = performance.now();
    const s = (now - this.stats.since) / 1000;
    if (s >= 1) {
      this.stats.fps = this.stats.frames / s;
      this.stats.bps = this.stats.bytes / s;
      this.stats.frames = 0;
      this.stats.bytes = 0;
      this.stats.since = now;
    }
    return this.stats;
  }
}
