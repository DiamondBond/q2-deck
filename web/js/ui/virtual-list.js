// A long list drawn only where it shows: rows (each of its own height, all known up front) laid out
// absolutely in a box as tall as the whole list, the ones on screen (and a few either side) made,
// and reused as the list scrolls. A grid is a list of rows of tiles.

export class VirtualList {
  // scroller: the element that scrolls. box: an element in it, where the rows go.
  // height: a row's height, a number or (i) => number. create(): a new row element.
  // render(el, i): row i into el.
  constructor({ scroller, box, count, height, create, render, overscan = 600 }) {
    this.scroller = scroller;
    this.box = box;
    this.create = create;
    this.render = render;
    this.overscan = overscan;
    this.rows = new Map(); // index → element
    this.pool = [];
    this.frame = 0;
    box.style.position = 'relative';
    this.onScroll = () => this.schedule();
    scroller.addEventListener('scroll', this.onScroll, { passive: true });
    this.ro = new ResizeObserver(() => this.schedule());
    this.ro.observe(scroller);
    this.setCount(count, height);
  }

  setCount(count, height = this.heightSpec) {
    this.count = count;
    this.heightSpec = height;
    const fixed = typeof height === 'number';
    this.fixed = fixed ? height : 0;
    if (!fixed) {
      const offsets = new Float64Array(count + 1);
      for (let i = 0; i < count; i++) offsets[i + 1] = offsets[i] + height(i);
      this.offsets = offsets;
    } else this.offsets = null;
    this.box.style.height = `${this.offsetOf(count)}px`;
    this.refresh();
  }

  offsetOf(i) {
    return this.fixed ? i * this.fixed : this.offsets[i];
  }

  indexAt(y) {
    if (this.fixed) return Math.max(0, Math.min(this.count - 1, Math.floor(y / this.fixed)));
    let lo = 0;
    let hi = this.count - 1;
    while (lo < hi) {
      const mid = (lo + hi + 1) >> 1;
      if (this.offsets[mid] <= y) lo = mid;
      else hi = mid - 1;
    }
    return lo;
  }

  // Every row drawn again (the data under them changed).
  refresh() {
    for (const [i, el] of this.rows) {
      if (i >= this.count) {
        el.remove();
        this.rows.delete(i);
        this.pool.push(el);
      } else el._at = -1;
    }
    this.update();
  }

  schedule() {
    if (!this.frame) this.frame = requestAnimationFrame(() => { this.frame = 0; this.update(); });
  }

  boxTop() {
    return this.box.getBoundingClientRect().top - this.scroller.getBoundingClientRect().top + this.scroller.scrollTop;
  }

  update() {
    if (!this.box.isConnected) return;
    if (!this.count) {
      for (const [, el] of this.rows) { el.remove(); this.pool.push(el); }
      this.rows.clear();
      return;
    }
    const top = this.boxTop();
    const viewTop = this.scroller.scrollTop - top - this.overscan;
    const viewBottom = this.scroller.scrollTop - top + this.scroller.clientHeight + this.overscan;
    const first = this.indexAt(Math.max(0, viewTop));
    let last = this.indexAt(Math.max(0, viewBottom));
    if (viewBottom < 0) last = -1;
    for (const [i, el] of this.rows) {
      if (i < first || i > last) {
        this.rows.delete(i);
        this.pool.push(el);
      }
    }
    for (let i = first; i <= last; i++) {
      let el = this.rows.get(i);
      if (!el) {
        el = this.pool.pop() || this.create();
        el._at = -1;
        this.rows.set(i, el);
      }
      if (el._at !== i) {
        el._at = i;
        el.style.position = 'absolute';
        el.style.left = '0';
        el.style.right = '0';
        el.style.top = '0';
        el.style.transform = `translateY(${this.offsetOf(i)}px)`;
        el.style.height = `${this.offsetOf(i + 1) - this.offsetOf(i)}px`;
        this.render(el, i);
      }
      if (el.parentNode !== this.box) this.box.append(el);
    }
    // Rows let go stay in the pool, out of the page.
    for (const el of this.pool) if (el.parentNode) el.remove();
  }

  // Row i brought on screen: 'start' puts it at the top (under a sticky header of `pad` px).
  scrollTo(i, pad = 0) {
    this.scroller.scrollTop = this.boxTop() + this.offsetOf(i) - pad;
    this.update();
  }

  // The row index at the top of the view.
  firstVisible(pad = 0) {
    return this.indexAt(Math.max(0, this.scroller.scrollTop - this.boxTop() + pad));
  }

  destroy() {
    cancelAnimationFrame(this.frame);
    this.scroller.removeEventListener('scroll', this.onScroll);
    this.ro.disconnect();
  }
}
