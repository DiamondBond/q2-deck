// The Q2 itself: its screen, live, in a flat drawing of the player, driven from here. Drag round the
// ring to turn the wheel; its buttons (Return, Play/Pause, Previous, Next) and its centre go down when
// pressed and up when let go, so the Q2 tells a press from a hold as it does under a finger. Touch
// the screen to touch it; scroll over it to turn the wheel. Keys while it has focus are in the ?
// sheet. D shows the stream's numbers.

import { h, icon, setText } from '../dom.js';
import { cmd } from '../api.js';
import { player } from '../player.js';
import { toast } from '../ui/toast.js';
import { ScreenStream } from '../screen-stream.js';
import { toScreen, SCREEN_W, SCREEN_H } from '../screen-core.js';
import { WheelMath, ScrollAccumulator } from '../wheel-math.js';
import { InputQueue, HeldKeys } from '../screen-input.js';

const PER_TURN = 20;      // ticks a turn: one each 18°
const DECIDE_MS = 120;    // a press on the ring waits this long to see if it's a turn
const KEYS = { Enter: 'centre', Escape: 'return', Backspace: 'return', ' ': 'play', ArrowLeft: 'prev', ArrowRight: 'next' };

// Which of the ring's buttons is at (x, y) from its centre: the quarter it's in.
function buttonAt(x, y) {
  if (Math.abs(y) >= Math.abs(x)) return y < 0 ? 'return' : 'play';
  return x < 0 ? 'prev' : 'next';
}

export function q2View() {
  const el = h('div.page.q2-page');

  /* ---------- What's drawn ---------- */

  const canvas = h('canvas.screen-canvas', { width: SCREEN_W, height: SCREEN_H, role: 'img', 'aria-label': "The Q2's screen. Tap or drag on it to touch it." });
  const veilText = h('p.veil-t');
  const veilSub = h('p.veil-s');
  const wakeBtn = h('button.btn.veil-btn', { type: 'button', hidden: true }, icon('power'), 'Wake');
  const veil = h('div.screen-veil', null, h('div.veil-box', null, veilText, veilSub, wakeBtn));
  const debug = h('pre.screen-debug', { hidden: true, 'aria-hidden': 'true' });
  const screen = h('div.screen', null, canvas, veil, debug);

  const labels = {};
  for (const [name, at, label, glyph] of [['return', 'top', 'Return', 'back'], ['next', 'right', 'Next', 'next'], ['play', 'bottom', 'Play/Pause', null], ['prev', 'left', 'Previous', 'prev']]) {
    labels[name] = h('button.wheel-btn', { type: 'button', class: at, 'aria-label': label, title: label, dataset: { key: name } },
      glyph ? icon(glyph) : h('span.pp', null, icon('play'), icon('pause')));
  }
  const centre = h('button.wheel-centre', { type: 'button', 'aria-label': 'Centre button', dataset: { key: 'centre' } });
  labels.centre = centre;
  const wheel = h('div.wheel', { role: 'group', 'aria-label': 'Click wheel' }, Object.values(labels));
  const device = h('div.device', null, h('div.bezel', null, screen), h('div.wheel-wrap', null, wheel));
  const wrap = h('div.q2-wrap', { tabindex: '0', 'aria-label': 'The Q2. Arrow keys turn the wheel; Enter is the centre button, Escape Return. Press ? for all keys.' }, device);
  el.append(wrap);

  /* ---------- The stream ---------- */

  let state = 'connecting';
  const display = canvas.getContext('2d');
  let frame = 0;
  const stream = new ScreenStream({
    onState: (s) => { state = s; paintVeil(); },
    onDraw: () => { if (!frame) frame = requestAnimationFrame(() => { frame = 0; blit(); }); },
  });

  function blit() {
    display.imageSmoothingEnabled = true;
    display.imageSmoothingQuality = 'high';
    display.drawImage(stream.canvas, 0, 0, canvas.width, canvas.height);
  }

  // The canvas as many pixels as the screen shows it at, so its upscale is the browser's best.
  const ro = new ResizeObserver(() => {
    const r = canvas.getBoundingClientRect();
    const dpr = Math.min(3, devicePixelRatio || 1);
    const w = Math.max(SCREEN_W, Math.round(r.width * dpr));
    if (canvas.width !== w) {
      canvas.width = w;
      canvas.height = Math.round((w * SCREEN_H) / SCREEN_W);
      if (stream.hasFrame) blit();
    }
  });
  ro.observe(canvas);

  function paintVeil() {
    const unsupported = state === 'unsupported' || player.info?.screen === false;
    screen.dataset.state = unsupported ? 'unsupported' : state;
    wakeBtn.hidden = state !== 'off' || unsupported;
    const [t, sub] = unsupported ? ['Update Q2 Pod to see the Q2 here', 'This Q2 Pod can’t share its screen yet. Update it, and its screen shows here to drive from this page.']
      : state === 'off' ? ['The screen is off', '']
        : state === 'busy' ? ['The screen isn’t available', stream.message || '']
          : state === 'lost' ? ['Reconnecting…', ''] : ['', ''];
    setText(veilText, t);
    setText(veilSub, sub);
    device.classList.toggle('dim', unsupported);
  }
  paintVeil();

  /* ---------- Input: in order, keys held as long as they're held ---------- */

  const queue = new InputQueue((op, fields) => {
    stream.markInput();
    return cmd(op, fields);
  }, (error) => toast(error, 'warn'));
  const held = new HeldKeys(queue);
  const press = (name) => { labels[name]?.classList.add('down'); held.down(name); };
  const release = (name) => { labels[name]?.classList.remove('down'); held.up(name); };
  const releaseAll = () => {
    for (const b of Object.values(labels)) b.classList.remove('down');
    held.releaseAll();
  };

  // Ticks from the ring and from scrolling, summed and sent once a frame.
  let ticks = 0;
  let tickFrame = 0;
  const scroll = new ScrollAccumulator({ per: 40, cap: 4 });
  const flushTicks = () => {
    tickFrame = 0;
    const n = ticks + scroll.take();
    ticks = 0;
    if (n) queue.wheel(n);
    if (scroll.sum && Math.abs(scroll.sum) >= scroll.per) tickFrame = requestAnimationFrame(flushTicks);
  };
  const addTicks = (n) => {
    ticks += n;
    if (!tickFrame) tickFrame = requestAnimationFrame(flushTicks);
  };

  wakeBtn.addEventListener('click', () => queue.wake());

  // The ring: a turn, or a press of the button under the finger. A press waits DECIDE_MS (or until
  // the finger lifts) to be sure it isn't the start of a turn; once down, the gesture is a hold and
  // doesn't turn.
  let math = null;
  let g = null;
  wheel.addEventListener('pointerdown', (e) => {
    if (e.button > 0 || e.target.closest('.wheel-centre') || g) return;
    e.preventDefault();
    wheel.setPointerCapture(e.pointerId);
    wrap.focus({ preventScroll: true });
    const r = wheel.getBoundingClientRect();
    const cx = r.left + r.width / 2;
    const cy = r.top + r.height / 2;
    const cr = centre.getBoundingClientRect().width / 2;
    math = new WheelMath({ perTurn: PER_TURN, deadZone: cr + 6, startPx: 8, alpha: 0.5, hysteresis: 0.3 });
    const x = e.clientX - cx;
    const y = e.clientY - cy;
    math.start(x, y);
    g = { id: e.pointerId, cx, cy, key: buttonAt(x, y), down: false };
    g.timer = setTimeout(() => {
      if (!g || math.started) return;
      g.down = true;
      press(g.key);
    }, DECIDE_MS);
  });
  wheel.addEventListener('pointermove', (e) => {
    if (!g || e.pointerId !== g.id || g.down) return;
    const n = math.move(e.clientX - g.cx, e.clientY - g.cy);
    if (math.started) clearTimeout(g.timer);
    if (n) addTicks(n);
  });
  const endRing = (e, cancelled) => {
    if (!g || e.pointerId !== g.id) return;
    clearTimeout(g.timer);
    const { key, down } = g;
    if (down) release(key);
    else if (math.started) addTicks(math.end());
    else if (!cancelled) {
      // A tap quicker than the wait: down, then up, in order.
      labels[key].classList.add('down');
      setTimeout(() => labels[key].classList.remove('down'), 120);
      held.down(key);
      held.up(key);
    }
    g = null;
  };
  wheel.addEventListener('pointerup', (e) => endRing(e, false));
  wheel.addEventListener('pointercancel', (e) => endRing(e, true));
  wheel.addEventListener('lostpointercapture', (e) => endRing(e, true));

  // The centre: down while pressed.
  let centreId = null;
  centre.addEventListener('pointerdown', (e) => {
    if (e.button > 0) return;
    e.preventDefault();
    e.stopPropagation();
    centre.setPointerCapture(e.pointerId);
    wrap.focus({ preventScroll: true });
    centreId = e.pointerId;
    press('centre');
  });
  const endCentre = (e) => {
    if (e.pointerId !== centreId) return;
    centreId = null;
    release('centre');
  };
  centre.addEventListener('pointerup', endCentre);
  centre.addEventListener('pointercancel', endCentre);
  centre.addEventListener('lostpointercapture', endCentre);

  // The screen: touches in its own pixels, moves once a frame; scrolling over it turns the wheel.
  let touching = null;
  let moveFrame = 0;
  canvas.addEventListener('pointerdown', (e) => {
    if (e.button > 0 || screen.dataset.state === 'unsupported') return;
    e.preventDefault();
    canvas.setPointerCapture(e.pointerId);
    wrap.focus({ preventScroll: true });
    const pt = toScreen(e.clientX, e.clientY, canvas.getBoundingClientRect());
    touching = { id: e.pointerId, ...pt };
    queue.touch('d', pt.x, pt.y);
  });
  canvas.addEventListener('pointermove', (e) => {
    if (!touching || e.pointerId !== touching.id) return;
    const pt = toScreen(e.clientX, e.clientY, canvas.getBoundingClientRect());
    if (pt.x === touching.x && pt.y === touching.y) return;
    Object.assign(touching, pt);
    if (!moveFrame) moveFrame = requestAnimationFrame(() => {
      moveFrame = 0;
      if (touching) queue.touch('m', touching.x, touching.y);
    });
  });
  const endTouch = (e) => {
    if (!touching || e.pointerId !== touching.id) return;
    const { x, y } = touching;
    touching = null;
    cancelAnimationFrame(moveFrame);
    moveFrame = 0;
    queue.touch('u', x, y);
  };
  canvas.addEventListener('pointerup', endTouch);
  canvas.addEventListener('pointercancel', endTouch);
  canvas.addEventListener('lostpointercapture', endTouch);
  screen.addEventListener('wheel', (e) => {
    e.preventDefault();
    scroll.add(e.deltaY, e.deltaMode);
    if (!tickFrame) tickFrame = requestAnimationFrame(flushTicks);
  }, { passive: false });

  // Keys while the Q2 has focus: down once (a key's auto-repeat ignored), up when let go. A focused
  // ring button's own Enter or Space is that button.
  const keyFor = (e) => {
    const own = e.target.closest?.('.wheel-btn, .wheel-centre');
    if (own && (e.key === 'Enter' || e.key === ' ')) return own.dataset.key;
    return KEYS[e.key];
  };
  const onTab = (e) => { if (e.key === 'Tab') wrap.classList.add('kbd'); };
  document.addEventListener('keydown', onTab);
  wrap.addEventListener('pointerdown', () => wrap.classList.remove('kbd'));
  wrap.addEventListener('keydown', (e) => {
    if (e.altKey || e.ctrlKey || e.metaKey) return;
    if (e.key === 'ArrowUp' || e.key === 'ArrowDown') {
      addTicks(e.key === 'ArrowUp' ? -1 : 1);
    } else if (e.key === 'd' || e.key === 'D') {
      toggleDebug();
    } else {
      const name = keyFor(e);
      if (!name) return;
      if (!e.repeat) press(name);
    }
    e.preventDefault();
    e.stopPropagation();
  });
  wrap.addEventListener('keyup', (e) => {
    const name = keyFor(e);
    if (name) release(name);
  });
  // A hold the page can no longer see the end of is let go now.
  wrap.addEventListener('focusout', (e) => { if (!wrap.contains(e.relatedTarget)) releaseAll(); });
  addEventListener('blur', releaseAll);
  addEventListener('pagehide', releaseAll);

  /* ---------- The debug overlay (D) ---------- */

  let debugTimer = 0;
  function toggleDebug() {
    debug.hidden = !debug.hidden;
    clearInterval(debugTimer);
    if (debug.hidden) return;
    const show = () => {
      const s = stream.measure();
      debug.textContent = `${s.fps.toFixed(1)} fps\n${(s.bps / 1024).toFixed(1)} KB/s\n${s.latency == null ? '–' : `${s.latency} ms`} input→frame\n${state}`;
    };
    show();
    debugTimer = setInterval(show, 1000);
  }

  /* ---------- Running only while it shows ---------- */

  const onVisible = () => {
    if (document.hidden) {
      releaseAll();
      stream.stop();
    } else if (player.info?.screen !== false) stream.start();
  };
  document.addEventListener('visibilitychange', onVisible);
  onVisible();
  requestAnimationFrame(() => { if (matchMedia('(hover: hover) and (pointer: fine)').matches && el.isConnected) wrap.focus({ preventScroll: true }); });

  return {
    el,
    title: 'Q2',
    onInfo: () => { paintVeil(); onVisible(); },
    destroy() {
      releaseAll();
      stream.stop();
      ro.disconnect();
      clearInterval(debugTimer);
      cancelAnimationFrame(frame);
      cancelAnimationFrame(tickFrame);
      cancelAnimationFrame(moveFrame);
      clearTimeout(g?.timer);
      document.removeEventListener('visibilitychange', onVisible);
      document.removeEventListener('keydown', onTab);
      removeEventListener('blur', releaseAll);
      removeEventListener('pagehide', releaseAll);
    },
  };
}
