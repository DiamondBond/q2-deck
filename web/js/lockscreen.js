// Lock Screen Controls (Settings, off by default, experimental): the Q2's song, art and progress on
// this phone's lock screen, in Control Center and on a paired watch, with play/pause, next, previous
// and scrubbing, which go to the Q2.
//
// The page always tells the browser what the Q2 plays, and takes its media buttons (playerui.js's
// Media Session part: a computer's media keys use it). A phone shows that only for a page that plays
// sound itself, so this plays silence here: unmuted (WebKit suspends muted playback in the
// background), on a loop it never pauses while the controls are on (a Home Screen web app paused for
// a few seconds can't be started again from the lock screen: WebKit bugs 243258 and 243256), its
// source set again before each start (iOS 26's Home Screen web apps can fail to play an element
// again otherwise: WebKit bug 295518). The silence also keeps the page running with the phone
// locked, so the lock screen follows the Q2's songs.
//
// It starts on a tap (a phone plays sound only after one): the switch, or any tap in Deck once it's
// on. It ends after 15 minutes with the Q2 idle or a minute out of reach, or when other audio takes
// over (a call, another app); a tap brings it back. While it plays, other audio on this phone stops
// (a playback session), and it costs some battery.

import { player } from './player.js';
import { positionFor, idleCheck, silenceWav } from './lockscreen-core.js';

const KEY = 'deck-lockscreen';
const TICK_MS = 5000;

export const lockScreenSupported = () => typeof navigator !== 'undefined' && 'mediaSession' in navigator && typeof MediaMetadata === 'function';

// off: not wanted. armed: wanted, waiting for a tap. on: the silence plays. stopped: it ended (the
// Q2 idle or out of reach, or other audio took over), and a tap brings it back.
let status = 'off';
let audio = null;
let silence = null;
let ours = false; // a pause of the silence is Deck's own, not another app's
let since = null;
let tick = 0;
const watchers = new Set();

export const lockScreen = {
  get status() { return status; },
  get wanted() {
    try { return localStorage.getItem(KEY) === '1'; } catch { return false; }
  },
  onChange(fn) {
    watchers.add(fn);
    return () => watchers.delete(fn);
  },
  // The switch: called from its change, a tap, so on starts at once.
  set(on) {
    try {
      if (on) localStorage.setItem(KEY, '1');
      else localStorage.removeItem(KEY);
    } catch { /* this visit only */ }
    if (on) start();
    else stop('off');
  },
};

function setStatus(s) {
  status = s;
  document.documentElement.dataset.lockscreen = s;
  for (const fn of watchers) fn(s);
}

// The next tap anywhere starts it.
function arm(s = 'armed') {
  setStatus(s);
  document.addEventListener('pointerdown', onTap, true);
  document.addEventListener('keydown', onTap, true);
}
function disarm() {
  document.removeEventListener('pointerdown', onTap, true);
  document.removeEventListener('keydown', onTap, true);
}
function onTap() {
  if (status === 'armed' || status === 'stopped') start();
}

function start() {
  if (!lockScreenSupported() || status === 'on') return;
  disarm();
  if (!silence) silence = URL.createObjectURL(new Blob([silenceWav()], { type: 'audio/wav' }));
  if (!audio) {
    audio = document.body.appendChild(document.createElement('audio'));
    audio.id = 'lockSilence';
    audio.hidden = true;
    audio.loop = true;
    audio.preload = 'auto';
    audio.addEventListener('pause', onSilencePaused);
  }
  try {
    if (navigator.audioSession) navigator.audioSession.type = 'playback';
  } catch { /* an element's default is playback */ }
  ours = false;
  audio.src = silence; // again each time (WebKit bug 295518)
  const playing = audio.play();
  since = null;
  setStatus('on');
  clearInterval(tick);
  tick = setInterval(check, TICK_MS);
  Promise.resolve(playing).catch(() => {
    // Not allowed yet (no tap counted): the next tap.
    end();
    arm();
  });
}

// `why`: off (the switch), or stopped (a tap brings it back).
function stop(why) {
  end();
  if (why === 'off') {
    disarm();
    setStatus('off');
  } else {
    arm('stopped');
  }
}

function end() {
  clearInterval(tick);
  tick = 0;
  if (audio) {
    ours = true;
    audio.pause();
    audio.removeAttribute('src');
    audio.load();
  }
}

// Paused by something else (a call, another app's audio, Siri): the next tap in Deck brings it back.
// Not by itself on coming back to Deck: that would stop the other audio again.
function onSilencePaused() {
  if (ours || status !== 'on') return;
  stop('stopped');
}

// Every few seconds while it plays: whether it goes on, and a paused song's place again (the phone
// moves the progress bar on while the silence plays).
function check() {
  if (status !== 'on') return;
  const state = player.state;
  const c = idleCheck(since, state, player.connection, Date.now());
  since = c.since;
  if (c.stop) {
    stop('stopped');
    return;
  }
  if (state?.playback?.status !== 'playing') {
    const pos = positionFor(state, player.position());
    try {
      if (pos) navigator.mediaSession.setPositionState(pos);
    } catch { /* not this browser */ }
  }
}

// At start: with the switch on, the first tap starts it.
export function initLockScreen() {
  if (!lockScreenSupported()) return;
  document.documentElement.dataset.lockscreen = 'off';
  // A lock screen button pressed is use: the idle clock starts again with the state it brings.
  player.subscribe((s) => { if (status === 'on' && s?.playback?.status === 'playing') since = null; });
  if (lockScreen.wanted) arm();
}
