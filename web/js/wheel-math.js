// The click wheel's turning, as a finger's points (relative to the ring's centre) become ticks.
// Pure, so it's tested as it is.
//
// - Points inside the dead zone (the centre button and a margin) are ignored, and leaving it starts
//   afresh, so the angle never jumps across the middle.
// - Nothing turns until the finger has moved `startPx` from where it went down: a tap stays a tap.
// - The angle is unwrapped (no jump at ±180°) and smoothed a little (alpha) against touch noise.
// - A tick for each whole step of 360°/perTurn, the remainder kept: no drift however slow or fast.
// - Reversing needs `hysteresis` of a step more than going on, so a finger resting on a step's edge
//   doesn't tick back and forth.

const TAU = Math.PI * 2;
const wrap = (a) => (a > Math.PI ? a - TAU : a < -Math.PI ? a + TAU : a);

export class WheelMath {
  constructor({ perTurn = 20, deadZone = 0, startPx = 8, alpha = 0.5, hysteresis = 0.3 } = {}) {
    this.step = TAU / perTurn;
    this.deadZone = deadZone;
    this.startPx = startPx;
    this.alpha = alpha;
    this.hysteresis = hysteresis;
    this.reset();
  }

  reset() {
    this.down = null;     // where the finger went down
    this.turning = false; // past startPx
    this.raw = null;      // the last raw angle (wrapped), null after the dead zone
    this.unwrapped = 0;   // raw angle, unwrapped
    this.smooth = 0;      // smoothed, unwrapped
    this.base = 0;        // where the last tick was, in steps
    this.dir = 0;         // the last tick's direction
  }

  // A finger down at (x, y) from the centre.
  start(x, y) {
    this.reset();
    this.down = [x, y];
    // Counted from where it went down, once it's turning.
    if (Math.hypot(x, y) >= this.deadZone) this.raw = Math.atan2(y, x);
  }

  // Has the finger moved far enough to be turning the wheel?
  get started() {
    return this.turning;
  }

  // The finger at (x, y): the ticks it turned (positive clockwise, screen coordinates: y down).
  move(x, y) {
    if (!this.down) return 0;
    if (!this.turning) {
      if (Math.hypot(x - this.down[0], y - this.down[1]) < this.startPx) return 0;
      this.turning = true;
    }
    if (Math.hypot(x, y) < this.deadZone) {
      this.raw = null; // through the middle: start again from where it comes out
      return 0;
    }
    const a = Math.atan2(y, x); // clockwise on screen
    if (this.raw == null) {
      this.raw = a;
      return 0;
    }
    this.unwrapped += wrap(a - this.raw);
    this.raw = a;
    this.smooth += this.alpha * (this.unwrapped - this.smooth);
    return this.ticks();
  }

  ticks() {
    const pos = this.smooth / this.step + (this.smooth >= 0 ? 1e-9 : -1e-9); // a whole step is one
    let n = 0;
    for (;;) {
      const fwd = 1 + (this.dir < 0 ? this.hysteresis : 0);
      const back = 1 + (this.dir > 0 ? this.hysteresis : 0);
      if (pos - this.base >= fwd) {
        // Past a reversal's hysteresis, the step counted from there.
        this.base += this.dir < 0 ? 1 + this.hysteresis : 1;
        this.dir = 1;
        n++;
      } else if (this.base - pos >= back) {
        this.base -= this.dir > 0 ? 1 + this.hysteresis : 1;
        this.dir = -1;
        n--;
      } else return n;
    }
  }

  // The finger lifted: what the smoothing still held back, as ticks.
  end() {
    let n = 0;
    if (this.turning && this.raw != null) {
      this.smooth = this.unwrapped;
      n = this.ticks();
    }
    this.reset();
    return n;
  }
}

// Scroll deltas (a mouse wheel's or a trackpad's many small ones) summed into ticks: one per
// `per` pixels, lines and pages made pixels, at most `cap` a frame (take() empties it).
export class ScrollAccumulator {
  constructor({ per = 40, line = 16, page = 320, cap = 4 } = {}) {
    Object.assign(this, { per, line, page, cap });
    this.sum = 0;
  }

  add(deltaY, deltaMode = 0) {
    this.sum += deltaMode === 1 ? deltaY * this.line : deltaMode === 2 ? deltaY * this.page : deltaY;
    // A long fling isn't saved up to play out for seconds.
    const most = this.per * this.cap * 2;
    this.sum = Math.max(-most, Math.min(most, this.sum));
  }

  take() {
    let ticks = Math.trunc(this.sum / this.per);
    ticks = Math.max(-this.cap, Math.min(this.cap, ticks));
    this.sum -= ticks * this.per;
    return ticks;
  }
}
