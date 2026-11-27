// A stand-in for /api/screen until a server has it, in front of a running Deck: the page, every
// other route passed through, and a fake Q2 screen (a menu whose selection the wheel moves, a dot
// where it's touched) streamed in the documented frame format, with the key, wheel, touch and wake
// commands answered here.
//
//   node web-test/screen-mock.mjs [port 8040] [upstream http://localhost:8030]
import http from 'node:http';
import { deflateRawSync } from 'node:zlib';

const PORT = +(process.argv[2] || 8040);
const UP = new URL(process.argv[3] || 'http://localhost:8030');
const W = 375;
const H = 320;

const px = new Uint16Array(W * H);
const rgb = (r, g, b) => ((r >> 3) << 11) | ((g >> 2) << 5) | (b >> 3);
let sel = 0;
let pressed = false;
let off = false;
let dot = null;
const clients = new Set();

function rect(x, y, w, h, c) {
  for (let j = y; j < y + h; j++) px.fill(c, j * W + x, j * W + x + w);
}
function draw() {
  rect(0, 0, W, H, rgb(16, 16, 18));
  rect(0, 0, W, 36, rgb(40, 40, 46));
  rect(12, 14, 120, 8, rgb(230, 230, 230));
  for (let i = 0; i < 6; i++) {
    const y = 44 + i * 46;
    if (i === sel) rect(0, y, W, 44, pressed ? rgb(255, 255, 255) : rgb(68, 124, 221));
    rect(16, y + 17, 160 - i * 12, 10, i === sel && pressed ? rgb(20, 20, 20) : rgb(235, 235, 235));
  }
  if (dot) rect(Math.max(0, dot.x - 6), Math.max(0, dot.y - 6), 12, 12, rgb(255, 200, 0));
}

function frame(kind, x = 0, y = 0, w = 0, h = 0) {
  let payload = Buffer.alloc(0);
  if (kind <= 2) {
    const raw = Buffer.alloc(w * h * 2);
    for (let j = 0; j < h; j++) for (let i = 0; i < w; i++) raw.writeUInt16LE(px[(y + j) * W + x + i], (j * w + i) * 2);
    payload = deflateRawSync(raw);
  }
  const head = Buffer.alloc(20);
  head.write('Q2SC', 0, 'latin1');
  head.writeUInt8(kind, 4);
  head.writeUInt8(kind <= 2 ? 1 : 0, 5);
  head.writeUInt16LE(x, 8);
  head.writeUInt16LE(y, 10);
  head.writeUInt16LE(w, 12);
  head.writeUInt16LE(h, 14);
  head.writeUInt32LE(payload.length, 16);
  return Buffer.concat([head, payload]);
}

function push(full = false) {
  if (off) {
    for (const c of clients) c.write(frame(3));
    return;
  }
  draw();
  const f = full ? frame(1, 0, 0, W, H) : frame(2, 0, 36, W, H - 36);
  for (const c of clients) c.write(f);
}
setInterval(() => { for (const c of clients) c.write(frame(4)); }, 5000);

function command(body, res) {
  const c = JSON.parse(body || '{}');
  if (c.op === 'wheel') sel = Math.max(0, Math.min(5, sel + c.ticks));
  else if (c.op === 'key' && c.name === 'centre') pressed = c.action === 'down' ? true : c.action === 'up' ? false : !pressed;
  else if (c.op === 'key' && c.name === 'return') off = true;
  else if (c.op === 'wake') off = false;
  else if (c.op === 'touch') dot = c.phase === 'u' ? null : { x: c.x, y: c.y };
  else return false;
  const wasOff = off;
  setTimeout(() => push(!wasOff), 15);
  res.writeHead(200, { 'Content-Type': 'application/json' });
  res.end(JSON.stringify({ ok: true, v: 1 }));
  return true;
}

http.createServer((req, res) => {
  if (req.url.startsWith('/api/screen')) {
    res.writeHead(200, { 'Content-Type': 'application/octet-stream', 'Cache-Control': 'no-store' });
    clients.add(res);
    draw();
    res.write(off ? frame(3) : frame(1, 0, 0, W, H));
    req.on('close', () => clients.delete(res));
    return;
  }
  const chunks = [];
  req.on('data', (d) => chunks.push(d));
  req.on('end', () => {
    const body = Buffer.concat(chunks).toString();
    if (req.url === '/api/cmd' && req.method === 'POST' && command(body, res)) return;
    const up = http.request({ host: UP.hostname, port: UP.port, path: req.url, method: req.method, headers: req.headers }, (u) => {
      if (req.url === '/api/info' && u.statusCode === 200) {
        const parts = [];
        u.on('data', (d) => parts.push(d));
        u.on('end', () => {
          const info = JSON.parse(Buffer.concat(parts).toString());
          info.screen = true;
          res.writeHead(200, { 'Content-Type': 'application/json' });
          res.end(JSON.stringify(info));
        });
        return;
      }
      res.writeHead(u.statusCode, u.headers);
      u.pipe(res);
    });
    up.on('error', () => { res.writeHead(502); res.end(); });
    up.end(body);
  });
}).listen(PORT, () => console.log(`screen mock on :${PORT} → ${UP.href}`));
