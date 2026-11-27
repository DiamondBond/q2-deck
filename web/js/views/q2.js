// The Q2 itself: its screen, live, in a flat drawing of the player, driven from here. Turn the wheel
// (drag round the ring), press its centre (hold it for the hold menu) and its four buttons, touch the
// screen. Keys while it has focus: ↑/↓ the wheel, Enter the centre (held, the hold), Esc or
// Backspace Return, Space Play/Pause, ←/→ Previous/Next. D shows the stream's numbers.

import { h, icon, setText, coarse, throttle } from '../dom.js';
import { cmd } from '../api.js';
import { player } from '../player.js';
import { toast } from '../ui/toast.js';
import { ScreenStream } from '../screen-stream.js';
import { angleOf, WheelTracker, toScreen, ScrollTicks, SCREEN_W, SCREEN_H } from '../screen-core.js';
import { page } from './common.js';

const HOLD_MS = 600;
const TICKS_PER_TURN = 28;
const BUTTONS = [
  { key: 'return', label: 'Return', icon: 'back', at: 'top' },
  { key: 'next', label: 'Next', icon: 'next', at: 'right' },
  { key: 'play', label: 'Play/Pause', icon: 'playpause', at: 'bottom' },
  { key: 'prev', label: 'Previous', icon: 'prev', at: 'left' },
];

export function q2View() {
  const p = page({ title: 'Q2', large: false, cls: 'q2-page' });
  p.bar.classList.add('scrolled', 'flat');

  /* ---------- What's drawn ---------- */

  const canvas = h('canvas.screen-canvas', { width: SCREEN_W, height: SCREEN_H, 'aria-label': "The Q2's screen. Tap or drag on it to touch it." , role: 'img' });
  const veilText = h('p.veil-t');
  const veilSub = h('p.veil-s');
  const wakeBtn = h('button.btn.veil-btn', { type: 'button', hidden: true }, icon('power'), 'Wake');
  const veil = h('div.screen-veil', null, h('div.veil-box', null, veilText, veilSub, wakeBtn));
  const debug = h('pre.screen-debug', { hidden: true, 'aria-hidden': 'true' });
  const screen = h('div.screen', null, canvas, veil, debug);

  const tickRing = h('div.wheel-ticks', { 'aria-hidden': 'true' },
    Array.from({ length: TICKS_PER_TURN }, (_, i) => {
      const d = h('i');
      d.style.transform = `rotate(${(360 / TICKS_PER_TURN) * i}deg)`;
      return d;
    }));
  const centre = h('button.wheel-centre', { type: 'button', 'aria-label': 'Centre button (hold for the hold menu)' });
  const ringButtons = BUTTONS.map((b) => {
    const el = h('button.wheel-btn', { type: 'button', class: b.at, 'aria-label': b.label, title: b.label, dataset: { key: b.key } },
      b.icon === 'playpause' ? h('span.pp', null, icon('play'), icon('pause')) : icon(b.icon));
    return el;
  });
  const wheel = h('div.wheel', { role: 'group', 'aria-label': 'Click wheel' }, tickRing, ringButtons, centre);
  const device = h('div.device', null, h('div.bezel', null, screen), h('div.wheel-wrap', null, wheel));

  const hint = h('p.q2-hint', null, coarse.matches
    ? 'Turn the wheel by dragging round it. Tap the screen to touch it.'
    : 'Drag round the wheel or scroll over the screen to turn it. Keys: ↑ ↓ wheel · Enter centre · Esc return · Space play · ← → previous, next.');
  const wrap = h('div.q2-wrap', { tabindex: '0', 'aria-label': 'The Q2. Arrow keys turn the wheel, Enter presses its centre, Escape is Return.' }, device, hint);
  p.el.append(wrap);

  /* ---------- The stream ---------- */

  let state = 'connecting';
  const display = canvas.getContext('2d');
  let frame = 0;
  const stream = new ScreenStream({
    onState: (s) => { state = s; paintVeil(); },
    onDraw: () => {
      if (!frame) frame = requestAnimationFrame(() => { frame = 0; blit(); });
    },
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
    const hh = Math.round((w * SCREEN_H) / SCREEN_W);
    if (canvas.width !== w) {
      canvas.width = w;
      canvas.height = hh;
      if (stream.hasFrame) blit();
    }
  });
  ro.observe(canvas);

  function paintVeil() {
    const info = player.info;
    const unsupported = state === 'unsupported' || info?.screen === false;
    screen.dataset.state = unsupported ? 'unsupported' : state;
    wakeBtn.hidden = state !== 'off' || unsupported;
    if (unsupported) {
      setText(veilText, 'Update Q2 Pod to see the Q2 here');
      setText(veilSub, 'This Q2 Pod can’t share its screen yet. Update it, and its screen shows here to drive from this page.');
    } else if (state === 'off') {
      setText(veilText, 'The screen is off');
      setText(veilSub, '');
    } else if (state === 'busy') {
      setText(veilText, 'The screen isn’t available');
      setText(veilSub, stream.message || '');
    } else if (state === 'lost') {
      setText(veilText, 'Reconnecting…');
      setText(veilSub, '');
    } else {
      setText(veilText, '');
      setText(veilSub, '');
    }
    device.classList.toggle('dim', unsupported);
  }
  paintVeil();

  /* ---------- Sending input ---------- */

  const send = (op, fields) => {
    stream.markInput();
    cmd(op, fields).then((a) => { if (!a.ok) toast(a.error, 'warn'); });
  };
  const key = (name, action) => send('key', action ? { name, action } : { name });

  // Wheel ticks gathered and sent at most every 40 ms.
  let pending = 0;
  const flush = throttle(() => {
    if (!pending) return;
    const ticks = pending;
    pending = 0;
    send('wheel', { ticks });
  }, 40);
  let ringAngle = 0;
  const turn = (ticks) => {
    if (!ticks) return;
    pending += ticks;
    flush();
    ringAngle += ticks * (360 / TICKS_PER_TURN);
    tickRing.style.transform = `rotate(${ringAngle}deg)`;
    wheel.classList.remove('tick');
    void wheel.offsetWidth;
    wheel.classList.add('tick');
    navigator.vibrate?.(3);
  };

  wakeBtn.addEventListener('click', () => send('wake', {}));

  // The ring: a drag round it turns the wheel; a tap on one of its buttons presses that button.
  const tracker = new WheelTracker(TICKS_PER_TURN);
  let drag = null;
  wheel.addEventListener('pointerdown', (e) => {
    if (e.button > 0 || e.target.closest('.wheel-centre')) return;
    e.preventDefault();
    wheel.setPointerCapture(e.pointerId);
    const r = wheel.getBoundingClientRect();
    const cx = r.left + r.width / 2;
    const cy = r.top + r.height / 2;
    const a = angleOf(e.clientX - cx, e.clientY - cy);
    tracker.start(a);
    drag = { id: e.pointerId, cx, cy, start: a, moved: 0, button: e.target.closest('.wheel-btn') };
    drag.button?.classList.add('down');
    wrap.focus({ preventScroll: true });
  });
  wheel.addEventListener('pointermove', (e) => {
    if (!drag || e.pointerId !== drag.id) return;
    const a = angleOf(e.clientX - drag.cx, e.clientY - drag.cy);
    const before = tracker.last;
    const ticks = tracker.move(a);
    let d = a - before;
    if (d > 180) d -= 360;
    if (d < -180) d += 360;
    drag.moved += Math.abs(d);
    if (drag.moved > 10) {
      drag.button?.classList.remove('down');
      drag.button = null;
      wheel.classList.add('turning');
    }
    turn(ticks);
  });
  const endDrag = (e, cancel) => {
    if (!drag || e.pointerId !== drag.id) return;
    const { button } = drag;
    drag = null;
    wheel.classList.remove('turning');
    button?.classList.remove('down');
    if (button && !cancel) key(button.dataset.key);
  };
  wheel.addEventListener('pointerup', (e) => endDrag(e, false));
  wheel.addEventListener('pointercancel', (e) => endDrag(e, true));
  // A ring button pressed from the keyboard (a pointer's press is the drag's, above).
  for (const b of ringButtons) b.addEventListener('click', (e) => { if (e.detail === 0) key(b.dataset.key); });

  // The centre: a tap presses; held 600 ms, it goes down until let go (the hold menu).
  let hold = null;
  const centreDown = () => {
    if (hold) return;
    centre.classList.add('down');
    hold = { held: false, timer: setTimeout(() => {
      if (!hold) return;
      hold.held = true;
      centre.classList.add('held');
      navigator.vibrate?.(12);
      key('centre', 'down');
    }, HOLD_MS) };
  };
  const centreUp = (cancel = false) => {
    if (!hold) return;
    clearTimeout(hold.timer);
    centre.classList.remove('down', 'held');
    if (hold.held) key('centre', 'up');
    else if (!cancel) key('centre');
    hold = null;
  };
  centre.addEventListener('pointerdown', (e) => {
    if (e.button > 0) return;
    e.preventDefault();
    centre.setPointerCapture(e.pointerId);
    wrap.focus({ preventScroll: true });
    centreDown();
  });
  centre.addEventListener('pointerup', () => centreUp(false));
  centre.addEventListener('pointercancel', () => centreUp(true));
  centre.addEventListener('click', (e) => { if (e.detail === 0) key('centre'); });

  // The screen: touches in its own pixels; a mouse wheel or trackpad over it turns the wheel.
  let touching = null;
  const moveTouch = throttle((x, y) => { if (touching) send('touch', { phase: 'm', x, y }); }, 33);
  canvas.addEventListener('pointerdown', (e) => {
    if (e.button > 0 || screen.dataset.state === 'unsupported') return;
    e.preventDefault();
    canvas.setPointerCapture(e.pointerId);
    wrap.focus({ preventScroll: true });
    const pt = toScreen(e.clientX, e.clientY, canvas.getBoundingClientRect());
    touching = { id: e.pointerId, ...pt };
    send('touch', { phase: 'd', ...pt });
  });
  canvas.addEventListener('pointermove', (e) => {
    if (!touching || e.pointerId !== touching.id) return;
    const pt = toScreen(e.clientX, e.clientY, canvas.getBoundingClientRect());
    if (pt.x === touching.x && pt.y === touching.y) return;
    Object.assign(touching, pt);
    moveTouch(pt.x, pt.y);
  });
  const endTouch = (e) => {
    if (!touching || e.pointerId !== touching.id) return;
    moveTouch.flush();
    const pt = toScreen(e.clientX, e.clientY, canvas.getBoundingClientRect());
    touching = null;
    send('touch', { phase: 'u', ...pt });
  };
  canvas.addEventListener('pointerup', endTouch);
  canvas.addEventListener('pointercancel', endTouch);
  const scroll = new ScrollTicks(50);
  screen.addEventListener('wheel', (e) => {
    e.preventDefault();
    turn(scroll.add(e.deltaY, e.deltaMode));
  }, { passive: false });

  // Keys while the Q2 has focus.
  let enter = null;
  wrap.addEventListener('keydown', (e) => {
    if (e.target !== wrap || e.altKey || e.ctrlKey || e.metaKey) return;
    let done = true;
    switch (e.key) {
      case 'ArrowUp': turn(-1); break;
      case 'ArrowDown': turn(1); break;
      case 'ArrowLeft': key('prev'); break;
      case 'ArrowRight': key('next'); break;
      case 'Escape': case 'Backspace': key('return'); break;
      case ' ': if (!e.repeat) key('play'); break;
      case 'Enter':
        if (!enter) {
          enter = true;
          centreDown();
        }
        break;
      case 'd': case 'D': toggleDebug(); break;
      default: done = false;
    }
    if (done) {
      e.preventDefault();
      e.stopPropagation();
    }
  });
  wrap.addEventListener('keyup', (e) => {
    if (e.key === 'Enter' && enter) {
      enter = null;
      centreUp(false);
    }
  });
  wrap.addEventListener('blur', () => { if (enter) { enter = null; centreUp(true); } });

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
    if (document.hidden) stream.stop();
    else if (player.info?.screen !== false) stream.start();
  };
  document.addEventListener('visibilitychange', onVisible);
  onVisible();
  requestAnimationFrame(() => { if (!coarse.matches) wrap.focus({ preventScroll: true }); });

  return {
    el: p.el,
    onInfo: () => { paintVeil(); onVisible(); },
    destroy() {
      stream.stop();
      ro.disconnect();
      clearInterval(debugTimer);
      cancelAnimationFrame(frame);
      document.removeEventListener('visibilitychange', onVisible);
      centreUp(true);
    },
  };
}
