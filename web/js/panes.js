// Up Next and Lyrics: drawn in Now Playing, in the desktop's side panel and (Up Next) on the
// Queue page. Each pane lives in a scrolling element it's given.

import { h, icon, coarse, reducedMotion } from './dom.js';
import { art, setArt } from './ui/art.js';
import { openMenu, menuHead } from './ui/menu.js';
import { VirtualList } from './ui/virtual-list.js';
import { lib, albumArtById } from './library.js';
import { player, loadQueue, jump, playNextIndex, removeIndex, seek } from './player.js';
import { queueParts } from './state-core.js';
import { lineAt } from './lyrics-core.js';
import { getLyrics } from './lyrics.js';
import { go, link } from './router.js';
import { clock, count } from './format.js';

/* ---------- Up Next ---------- */

// Art for a queue item: the library's album when the song is in it, else its own URL.
function itemArt(it) {
  const ti = it.id ? lib.trackById.get(it.id) : null;
  const al = ti != null ? lib.albums[lib.tracks[ti].al] : null;
  if (al) return { url: albumArtById(al.id), id: al.id, name: al.title };
  return { url: it.art || null, id: it.album || it.title, name: it.album || it.title };
}

function itemMenu(it, anchor, isCurrent) {
  const ti = it.id ? lib.trackById.get(it.id) : null;
  const t = ti != null ? lib.tracks[ti] : null;
  const al = t ? lib.albums[t.al] : null;
  const a = itemArt(it);
  openMenu({
    anchor,
    head: menuHead(art(null, { ...a, size: 48, lazy: false }), it.title, it.artist),
    items: [
      isCurrent ? null : { label: 'Play Now', icon: 'play', run: () => jump(it.i) },
      isCurrent ? null : { label: 'Play Next', icon: 'play-next', run: () => playNextIndex(it.i) },
      al ? { label: 'Go to Album', icon: 'album', run: () => go(link('album', al.id)) } : null,
      isCurrent ? null : '-',
      isCurrent ? null : { label: 'Remove from Queue', icon: 'remove', danger: true, run: () => removeIndex(it.i) },
    ],
  });
}

// opts.scroller: the element that scrolls; opts.compact: smaller rows (the side panel).
export function queuePane(box, { scroller, compact = false, header = null } = {}) {
  const root = h('div.queue-pane');
  const listBox = h('div.qlist', { role: 'list', 'aria-label': 'Queue' });
  const note = h('div.pane-note');
  root.append(...(header ? [header] : []), note, listBox);
  box.append(root);

  let rows = [];
  let open = { history: false, rest: false };
  let data = null;
  let lastHash = null;
  let lastPos = null;
  let lastUpNext = '';
  let alive = true;
  let tries = 0;
  const rowH = compact ? 56 : coarse.matches ? 62 : 58;

  const vl = new VirtualList({
    scroller,
    box: listBox,
    count: 0,
    height: 1,
    create: () => h('div.qrow'),
    render: (el, i) => drawRow(el, rows[i]),
  });

  function drawRow(el, r) {
    el.className = `qrow ${r.kind}`;
    el.replaceChildren();
    delete el.dataset.i;
    el.removeAttribute('role');
    el._item = null;
    if (r.kind === 'empty' || r.kind === 'foot') {
      el.append(h('p', null, r.text));
      return;
    }
    if (r.kind === 'head') {
      el.setAttribute('role', 'presentation');
      if (r.toggle) {
        el.append(h('button.qhead-btn', { type: 'button', 'aria-expanded': String(!!open[r.toggle]), onclick: () => { open[r.toggle] = !open[r.toggle]; build(); } },
          h('span', null, r.text), h('span.qhead-n', null, r.sub || ''), icon('down', open[r.toggle] ? 'flip' : '')));
      } else {
        el.append(h('span.qhead-t', null, r.text, r.sub ? h('span.qhead-n', null, r.sub) : null));
      }
      return;
    }
    const it = r.it;
    el.setAttribute('role', 'listitem');
    el.dataset.i = String(it.i);
    if (r.cls) el.classList.add(r.cls);
    const a = h('span.art');
    setArt(a, { ...itemArt(it), size: 44, lazy: false });
    const main = h('button.q-main', { type: 'button', 'aria-label': r.current ? `${it.title}, playing` : `Play ${it.title}` },
      a, h('span.row-text', null, h('span.row-title', null, it.title || 'Unknown'), h('span.row-sub', null, [it.artist, it.album].filter(Boolean).join(' — '))),
      h('span.row-dur.tnum', null, r.current ? '' : it.ms ? clock(it.ms) : ''));
    if (r.current) main.prepend(h('span.eq-bars', { 'aria-hidden': 'true' }, h('i'), h('i'), h('i')));
    el.append(h('div.q-slide', null, main,
      h('button.row-more.icon-btn', { type: 'button', 'aria-label': `More for ${it.title}`, 'aria-haspopup': 'menu' }, icon('more'))));
    if (!r.current) el.append(h('div.q-remove', { 'aria-hidden': 'true' }, icon('remove'), 'Remove'));
    el._item = it;
    el._current = !!r.current;
  }

  function build() {
    if (!alive) return;
    const s = player.state;
    if (!data || !s) {
      rows = [];
      vl.setCount(0, () => rowH);
      return;
    }
    const parts = queueParts(data.items || [], s.queue);
    const out = [];
    if (parts.history.length) {
      out.push({ kind: 'head', text: 'History', sub: count(parts.history.length, 'song'), toggle: 'history' });
      if (open.history) for (const it of parts.history) out.push({ kind: 'item', it, cls: 'past' });
    }
    if (parts.current) {
      out.push({ kind: 'head', text: 'Now Playing' });
      out.push({ kind: 'item', it: parts.current, current: true, cls: 'now' });
    }
    out.push({ kind: 'head', text: 'Up Next', sub: parts.next.length ? count(parts.next.length, 'song') : '' });
    if (!parts.next.length) out.push({ kind: 'empty', text: 'Nothing after this song.' });
    for (const it of parts.next) out.push({ kind: 'item', it });
    if (parts.rest.length) {
      out.push({ kind: 'head', text: 'Also in This Queue', sub: count(parts.rest.length, 'song'), toggle: 'rest' });
      if (open.rest) for (const it of parts.rest) out.push({ kind: 'item', it, cls: 'past' });
    }
    const more = data.items?.length ? (s.queue?.count || 0) - data.items.length : 0;
    if (more > 0) out.push({ kind: 'foot', text: `${count(more, 'more song')} not shown` });
    rows = out;
    vl.setCount(rows.length, (i) => (rows[i].kind === 'head' ? 48 : rows[i].kind === 'empty' || rows[i].kind === 'foot' ? 52 : rowH));
  }

  async function refresh(force = false) {
    const s = player.state;
    if (!player.canPlay) {
      note.replaceChildren(h('p', null, 'Update Q2 Pod to see and change the queue from here.'));
      return;
    }
    if (!s?.queue?.count && !s?.track) {
      data = null;
      note.replaceChildren(h('div.pane-empty', null, icon('queue'), h('p.t', null, 'Nothing Queued'), h('p', null, 'Play an album or a song and what comes next shows here.')));
      build();
      return;
    }
    note.replaceChildren();
    try {
      const d = await loadQueue(force);
      if (!alive) return;
      data = d;
      build();
      // The queue's songs can lag its state by a moment: asked again, a few times.
      if (!d.items?.length && player.state?.queue?.count > 0 && tries < 4) {
        tries++;
        setTimeout(() => { if (alive) refresh(true); }, 1500 * tries);
      } else if (d.items?.length) tries = 0;
    } catch (error) {
      if (!alive) return;
      note.replaceChildren(h('div.pane-empty', null, icon('warn'), h('p', null, error.message)));
    }
  }

  function onState(s) {
    const hash = s?.queue?.hash ?? null;
    const pos = s?.queue?.pos ?? null;
    const un = (s?.queue?.upNext || []).join(',');
    if (hash !== lastHash) {
      lastHash = hash;
      lastPos = pos;
      lastUpNext = un;
      refresh();
    } else if (pos !== lastPos || un !== lastUpNext) {
      lastPos = pos;
      lastUpNext = un;
      build();
    }
  }

  listBox.addEventListener('click', (e) => {
    const row = e.target.closest('.qrow');
    const it = row?._item;
    if (!it) return;
    if (row.dataset.swiped) return;
    if (e.target.closest('.row-more')) itemMenu(it, e.target.closest('.row-more'), row._current);
    else if (e.target.closest('.q-main') && !row._current) jump(it.i);
  });
  listBox.addEventListener('contextmenu', (e) => {
    const row = e.target.closest('.qrow');
    if (!row?._item) return;
    e.preventDefault();
    itemMenu(row._item, e, row._current);
  });
  swipeToRemove(listBox);

  const unsub = player.subscribe(onState);
  onState(player.state);
  return {
    destroy() {
      alive = false;
      unsub();
      vl.destroy();
      root.remove();
    },
    // The playing row brought into view.
    reveal() {
      const at = rows.findIndex((r) => r.current);
      if (at >= 0) vl.scrollTo(Math.max(0, at - 1));
    },
  };
}

// Touch: a row dragged left shows Remove; far enough, it goes.
function swipeToRemove(listBox) {
  let drag = null;
  listBox.addEventListener('pointerdown', (e) => {
    if (e.pointerType === 'mouse') return;
    const row = e.target.closest('.qrow');
    if (!row?._item || row._current) return;
    drag = { row, x: e.clientX, y: e.clientY, dx: 0, on: false, id: e.pointerId };
  });
  listBox.addEventListener('pointermove', (e) => {
    if (!drag || e.pointerId !== drag.id) return;
    const dx = e.clientX - drag.x;
    const dy = e.clientY - drag.y;
    if (!drag.on) {
      if (Math.abs(dy) > 10) { drag = null; return; }
      if (dx < -12 && Math.abs(dx) > Math.abs(dy) * 1.5) {
        drag.on = true;
        drag.row.setPointerCapture(e.pointerId);
        drag.row.classList.add('swiping');
      } else return;
    }
    drag.dx = Math.min(0, dx);
    drag.row.querySelector('.q-slide').style.transform = `translateX(${drag.dx}px)`;
    drag.row.classList.toggle('armed', drag.dx < -drag.row.clientWidth * 0.35);
  });
  const end = () => {
    if (!drag) return;
    const { row, dx, on } = drag;
    drag = null;
    if (!on) return;
    row.dataset.swiped = '1';
    setTimeout(() => delete row.dataset.swiped, 50);
    const slide = row.querySelector('.q-slide');
    row.classList.remove('swiping');
    if (dx < -row.clientWidth * 0.35) {
      slide.style.transform = 'translateX(-100%)';
      removeIndex(row._item.i).then((a) => {
        if (!a.ok) slide.style.transform = '';
      });
    } else slide.style.transform = '';
    row.classList.remove('armed');
  };
  listBox.addEventListener('pointerup', end);
  listBox.addEventListener('pointercancel', end);
}

/* ---------- Lyrics ---------- */

export function lyricsPane(box, { scroller } = {}) {
  const root = h('div.lyrics-pane');
  box.append(root);
  let id;
  let lines = [];
  let synced = false;
  let els = [];
  let current = -2;
  let userScrollAt = -Infinity;
  let alive = true;
  let programmatic = 0;

  const markUser = () => {
    if (performance.now() - programmatic > 400) userScrollAt = performance.now();
  };
  scroller.addEventListener('wheel', markUser, { passive: true });
  scroller.addEventListener('touchmove', markUser, { passive: true });
  scroller.addEventListener('keydown', markUser);

  function message(iconName, title, text) {
    root.replaceChildren(h('div.pane-empty', null, icon(iconName), h('p.t', null, title), text ? h('p', null, text) : null));
    lines = [];
    els = [];
  }

  async function load(trackId) {
    id = trackId;
    current = -2;
    if (!trackId) {
      message('lyrics', 'No Lyrics', player.state?.track ? 'This song isn’t in the library, so Deck has no lyrics for it.' : 'Nothing is playing.');
      return;
    }
    root.replaceChildren(h('div.lyrics-loading', { 'aria-hidden': 'true' }, h('span'), h('span'), h('span.short')));
    let l;
    try {
      l = await getLyrics(trackId);
    } catch (error) {
      if (alive && id === trackId) message('warn', "Lyrics Didn't Load", error.message);
      return;
    }
    if (!alive || id !== trackId) return;
    if (!l) {
      message('lyrics', 'No Lyrics', 'Put a .lrc file beside the song on the card, with the same name, to see its words here.');
      return;
    }
    lines = l.lines;
    synced = l.synced;
    els = lines.map((line) => synced
      ? h('button.lyric', { type: 'button', class: line.gap ? 'gap' : null, onclick: () => { userScrollAt = -Infinity; seek(line.ms); } }, line.text)
      : h('p.lyric', null, line.text));
    root.replaceChildren(h('div.lyrics', { class: synced ? 'synced' : 'plain' }, els, h('p.lyrics-src', null, synced ? '' : 'These lyrics aren’t timed.')));
    scroller.scrollTop = 0;
    tick(true);
  }

  function tick(force = false) {
    if (!synced || !els.length) return;
    const at = lineAt(lines, player.position());
    if (at === current && !force) return;
    if (current >= 0) els[current]?.classList.remove('now');
    current = at;
    els.forEach((el, i) => el.classList.toggle('past', i < at));
    if (at >= 0) els[at].classList.add('now');
    if (performance.now() - userScrollAt < 3500) return;
    const target = els[Math.max(0, at)];
    const top = target.offsetTop - scroller.clientHeight * 0.32;
    programmatic = performance.now();
    scroller.scrollTo({ top: Math.max(0, top), behavior: reducedMotion.matches || force ? 'auto' : 'smooth' });
  }

  const unsub = player.subscribe((s) => {
    const tid = s?.track?.id ?? null;
    if (tid !== id) load(tid);
  });
  load(player.state?.track?.id ?? null);
  return {
    tick: () => tick(),
    destroy() {
      alive = false;
      unsub();
      scroller.removeEventListener('wheel', markUser);
      scroller.removeEventListener('touchmove', markUser);
      scroller.removeEventListener('keydown', markUser);
      root.remove();
    },
  };
}

