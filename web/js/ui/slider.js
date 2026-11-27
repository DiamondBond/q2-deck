// A slider: the scrubber and the volume. role=slider with its value said, arrow keys, and a drag
// that the player's own updates don't fight (set() is ignored while it's held).

export class Slider {
  constructor(el, { min = 0, max = 100, step = 1, bigStep = 10, text = (v) => String(Math.round(v)), onInput, onChange }) {
    this.el = el;
    this.min = min;
    this.max = max;
    this.step = step;
    this.bigStep = bigStep;
    this.text = text;
    this.onInput = onInput;
    this.onChange = onChange;
    this.value = min;
    this.dragging = false;
    this.disabled = false;
    el.setAttribute('role', 'slider');
    el.tabIndex = 0;
    el.addEventListener('pointerdown', (e) => this.down(e));
    el.addEventListener('pointermove', (e) => this.move(e));
    el.addEventListener('pointerup', (e) => this.up(e));
    el.addEventListener('pointercancel', (e) => this.up(e, true));
    el.addEventListener('lostpointercapture', (e) => this.up(e, true));
    el.addEventListener('keydown', (e) => this.key(e));
    this.paint();
  }

  set(value) {
    if (this.dragging) return;
    this.value = value;
    this.paint();
  }

  setRange(min, max) {
    if (this.min === min && this.max === max) return;
    this.min = min;
    this.max = max;
    this.paint();
  }

  setDisabled(off) {
    if (this.disabled === off) return;
    this.disabled = off;
    this.el.classList.toggle('disabled', off);
    this.el.setAttribute('aria-disabled', String(off));
    this.el.tabIndex = off ? -1 : 0;
  }

  ratio() {
    const span = this.max - this.min;
    return span > 0 ? Math.max(0, Math.min(1, (this.value - this.min) / span)) : 0;
  }

  paint() {
    const r = this.ratio();
    this.el.style.setProperty('--v', r.toFixed(4));
    const now = String(Math.round(this.value));
    if (this.el.getAttribute('aria-valuenow') !== now) {
      this.el.setAttribute('aria-valuemin', String(this.min));
      this.el.setAttribute('aria-valuemax', String(this.max));
      this.el.setAttribute('aria-valuenow', now);
      this.el.setAttribute('aria-valuetext', this.text(this.value));
    }
  }

  at(e) {
    const r = this.el.getBoundingClientRect();
    const f = Math.max(0, Math.min(1, (e.clientX - r.left) / r.width));
    return this.min + f * (this.max - this.min);
  }

  down(e) {
    if (this.disabled || e.button > 0) return;
    e.preventDefault();
    this.el.setPointerCapture(e.pointerId);
    this.dragging = true;
    this.pointer = e.pointerId;
    this.el.classList.add('dragging');
    this.el.focus({ preventScroll: true });
    this.value = this.at(e);
    this.paint();
    this.onInput?.(this.value);
  }

  move(e) {
    if (!this.dragging || e.pointerId !== this.pointer) return;
    this.value = this.at(e);
    this.paint();
    this.onInput?.(this.value);
  }

  up(e, cancel = false) {
    if (!this.dragging || e.pointerId !== this.pointer) return;
    this.dragging = false;
    this.el.classList.remove('dragging');
    if (!cancel) this.value = this.at(e);
    this.paint();
    this.onChange?.(this.value);
  }

  key(e) {
    if (this.disabled) return;
    let v = this.value;
    switch (e.key) {
      case 'ArrowRight': case 'ArrowUp': v += this.step; break;
      case 'ArrowLeft': case 'ArrowDown': v -= this.step; break;
      case 'PageUp': v += this.bigStep; break;
      case 'PageDown': v -= this.bigStep; break;
      case 'Home': v = this.min; break;
      case 'End': v = this.max; break;
      default: return;
    }
    e.preventDefault();
    e.stopPropagation();
    this.value = Math.max(this.min, Math.min(this.max, v));
    this.paint();
    this.onInput?.(this.value);
    this.onChange?.(this.value);
  }
}
