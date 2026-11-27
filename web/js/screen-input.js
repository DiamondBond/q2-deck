// Input for the Q2's screen, sent one command at a time so they reach it in the order they were made
// (a key's down before its up, a touch's d before its m and u). While one is on its way, ticks
// waiting add up into one wheel command (to ±50) and only a touch's latest move waits. Pure: the
// send function is given.

export class InputQueue {
  // send(op, fields) → Promise<{ ok, error? }>; onError(message) for a refused one.
  constructor(send, onError = () => {}) {
    this.send = send;
    this.onError = onError;
    this.queue = [];
    this.busy = false;
    this.idle = Promise.resolve();
  }

  push(op, fields) {
    const last = this.queue[this.queue.length - 1];
    if (op === 'wheel' && last?.op === 'wheel' && Math.abs(last.fields.ticks + fields.ticks) <= 50) {
      last.fields.ticks += fields.ticks;
      if (!last.fields.ticks) this.queue.pop();
    } else if (op === 'touch' && fields.phase === 'm' && last?.op === 'touch' && last.fields.phase === 'm') {
      last.fields = fields;
    } else {
      this.queue.push({ op, fields: { ...fields } });
    }
    this.pump();
  }

  key(name, action) { this.push('key', action ? { name, action } : { name }); }
  wheel(ticks) { if (ticks) this.push('wheel', { ticks: Math.max(-50, Math.min(50, ticks)) }); }
  touch(phase, x, y) { this.push('touch', { phase, x, y }); }
  wake() { this.push('wake', {}); }

  async pump() {
    if (this.busy) return;
    this.busy = true;
    let done;
    this.idle = new Promise((r) => { done = r; });
    while (this.queue.length) {
      const { op, fields } = this.queue.shift();
      try {
        const a = await this.send(op, fields);
        if (a && !a.ok) this.onError(a.error);
      } catch (error) {
        this.onError(error.message);
      }
    }
    this.busy = false;
    done();
  }
}

// Keys held down: each name's up sent once, however the hold ends (release, cancel, the page
// hidden or left), so the Q2 is never left with a key held.
export class HeldKeys {
  constructor(queue) {
    this.queue = queue;
    this.held = new Set();
  }

  down(name) {
    if (this.held.has(name)) return false;
    this.held.add(name);
    this.queue.key(name, 'down');
    return true;
  }

  up(name) {
    if (!this.held.delete(name)) return false;
    this.queue.key(name, 'up');
    return true;
  }

  releaseAll() {
    for (const name of [...this.held]) this.up(name);
  }
}
