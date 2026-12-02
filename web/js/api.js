// Talking to Deck on the Q2: requests with the header every change needs and a time limit, the PIN
// screen on a 401 (after which the request goes again), commands, and the live state over SSE.

import { askPin } from './signin.js';

const TIMEOUT_MS = 12000;

export class ApiError extends Error {
  constructor(message, status = 0) {
    super(message);
    this.status = status;
  }
}

const UNREACHABLE = "The Q2 can't be reached.";

let signingIn = null;

export async function request(method, path, body, { timeout = TIMEOUT_MS, headers = {}, signal } = {}) {
  for (;;) {
    const h = { 'X-Q2': '1', ...headers };
    let data;
    if (body !== undefined) {
      h['Content-Type'] = 'application/json';
      data = JSON.stringify(body);
    }
    let response;
    try {
      const signals = [AbortSignal.timeout(timeout)];
      if (signal) signals.push(signal);
      response = await fetch(path, {
        method, headers: h, body: data, cache: 'no-store', credentials: 'same-origin',
        signal: AbortSignal.any ? AbortSignal.any(signals) : signals[0],
      });
    } catch (error) {
      if (signal?.aborted) throw error;
      throw new ApiError(error?.name === 'TimeoutError' ? "The Q2 didn't answer in time." : UNREACHABLE);
    }
    if (response.status !== 401 || path === '/api/login') return response;
    signingIn ??= askPin().finally(() => { signingIn = null; });
    await signingIn;
  }
}

async function words(response) {
  try {
    const body = await response.json();
    if (body?.error) return body.error;
  } catch {
    // Not JSON: the status says it.
  }
  if (response.status === 429) return 'Too many tries. Wait a minute and try again.';
  if (response.status >= 500) return 'Something went wrong on the Q2.';
  return `The Q2 answered ${response.status}.`;
}

export async function getJSON(path, options) {
  const response = await request('GET', path, undefined, options);
  if (!response.ok) throw new ApiError(await words(response), response.status);
  return response.json();
}

export async function postJSON(path, body, options) {
  const response = await request('POST', path, body, options);
  let data = {};
  try { data = await response.json(); } catch { /* empty answer */ }
  if (!response.ok && data.ok === undefined) throw new ApiError(data.error || await words(response), response.status);
  return data;
}

// A player command: { ok, v } or { ok: false, error }. Never throws.
export async function cmd(op, fields = {}) {
  try {
    const answer = await postJSON('/api/cmd', { op, ...fields }, { timeout: 6000 });
    if (answer.ok) return answer;
    return { ok: false, error: answer.error || "The Q2 didn't take it." };
  } catch (error) {
    return { ok: false, error: error.message };
  }
}

export async function login(pin) {
  const response = await request('POST', '/api/login', { pin });
  if (response.ok) return null;
  return words(response);
}

// The live state: `on(type, data, id)` for each event, `status('connecting' | 'live' | 'offline')` as
// the connection goes. EventSource retries on its own (with Last-Event-ID, so it gets what it
// missed); when it gives up (an error status) this opens a new one, waiting 1 s, then 2, 4… to 20.
export function connectEvents({ on, status }) {
  let es = null;
  let delay = 1000;
  let timer = 0;
  let downSince = 0;
  let downTimer = 0;
  let stopped = false;
  let hurryUntil = 0; // looking every 1.5 s, not backing off, till then: the Q2 should be back soon

  const markDown = () => {
    if (!downSince) downSince = Date.now();
    clearTimeout(downTimer);
    // A blip under 2.5 s isn't worth a banner.
    downTimer = setTimeout(() => status('offline'), 2500);
  };
  const markUp = () => {
    clearTimeout(downTimer);
    downSince = 0;
    delay = 1000;
    status('live');
  };

  function open() {
    if (stopped) return;
    clearTimeout(timer);
    es?.close();
    es = new EventSource('/api/events');
    for (const type of ['state', 'patch', 'library']) {
      es.addEventListener(type, (e) => {
        let data;
        try { data = JSON.parse(e.data); } catch { return; }
        if (type === 'state') markUp();
        on(type, data, e.lastEventId);
      });
    }
    es.onopen = () => markUp();
    es.onerror = () => {
      markDown();
      if (es.readyState === EventSource.CLOSED) retry();
    };
  }

  async function retry() {
    es?.close();
    es = null;
    clearTimeout(timer);
    timer = setTimeout(async () => {
      // A 401 shows the PIN screen here; a dead Q2 throws and we wait longer.
      try {
        await request('GET', '/api/info', undefined, { timeout: 5000 });
        open();
      } catch {
        delay = Math.min(delay * 2, Date.now() < hurryUntil ? 1500 : 20000);
        retry();
      }
    }, delay);
  }

  // Back to a page left in the background: look at once rather than wait out the backoff.
  document.addEventListener('visibilitychange', () => {
    if (document.visibilityState === 'visible' && !es && !stopped) {
      delay = 1000;
      clearTimeout(timer);
      retry();
    }
  });
  addEventListener('online', () => { if (!es) { delay = 500; retry(); } });

  status('connecting');
  open();
  return {
    reconnect() { delay = 1000; open(); },
    stop() { stopped = true; es?.close(); clearTimeout(timer); },
    // Look often for ms: something should bring the Q2 back soon (a hotspot turned on).
    hurry(ms) {
      hurryUntil = Date.now() + ms;
      delay = 1000;
      if (!es && !stopped) retry();
    },
  };
}
