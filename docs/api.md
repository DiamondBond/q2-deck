# Deck's HTTP API

The page (`web/`) talks to `q2-deck` on the Q2 over this API. It is plain HTTP and JSON on the LAN, open for other clients.

## Signing in

- `GET /?k=<key>`: the QR code's address. Sets the `q2deck` cookie (HttpOnly, SameSite=Strict) and redirects to `/`.
- `POST /api/login` `{"pin":"123456"}`: the PIN on the Q2's screen. Sets the cookie. Ten wrong PINs lock it for a minute (429).
- Every `/api/*` route but login answers 401 `{"error":"sign in"}` without the cookie.
- Every request that isn't GET or HEAD must carry the header `X-Q2: 1` (400 without it).

Errors are `{"error":"<sentence for a person>"}` with a 4xx/5xx status.

## Home Screen

- `GET /api/hello`, no sign-in, any origin (`Access-Control-Allow-Origin: *`): `{"app": "deck", "boot": "<this run's>", "id": "<this Deck's>"}`. A page asks it at another address (the `.local` name, a tailnet's) before going there, so it doesn't go to another device that has the name: `id` is kept in `config.json` across runs and isn't secret, so it doesn't stop a device that copies it. The page's `connect-src` allows `http://*:<port>` and `https://*:<port>` for this look.
- `GET /api/home`:

  ```json
  {"local": "q2deck.local:8030", "url": "http://q2deck.local:8030/?k=<key>", "boot": "…", "startWithWifi": false, "followsWifi": true, "keepWifi": false, "holdsWifi": true}
  ```

  `local` and `url` are null until the name is Deck's (probed, no other device answering for it), and with `-host off`. `followsWifi`: the firmware starts card apps with Wi-Fi (the word `wifi` in `/tmp/q2-addon.caps`). `keepWifi`: Keep Wi-Fi On; `holdsWifi`: the firmware keeps Wi-Fi on for an app that asks (the word `wifihold`).
  With Tailscale for Q2 Pod on the card, also `"tailscale"` (`none`, `installed`, or `sharing` with its Q2 Apps on Tailscale on), `"tailnet"` (Deck's address there, `https://q2-pod.tail1234.ts.net:8030` or `http://100.x.y.z:8030`: one a page has reached, else guessed from the Tailscale app's settings and search domain), `"tailnetConfirmed"`, `"tailscaleConnected"` (the Tailscale app's search domain is in the Q2's `/etc/resolv.conf`: signed in and up), `"tailnetUrl"` (its sign-in address) and `"prefer"` (`wifi` or `tailnet`).
  `"tailscale"` is `restart` after Use Tailscale turned the app's sharing on, until a request reaches Deck through the tailnet; `"tailnetTry"` lists every address to look at: `https://<name>.<tailnet>:<port>` (with Use HTTPS) first, as an icon there opens with the Q2 out of reach, then the one reached (`"tailnet"`, the one offered once a page has reached it), the MagicDNS short names `http://q2-pod:<port>`, `-1` and `-2` (the tailnet's DNS gives a second Q2 Pod `-1`; the app's own resolver doesn't answer for the Q2 itself, so these are found by the phone's Tailscale), its IP when known, and `http://<name>.<tailnet>:<port>`. The page looks at them all at once.
- `POST /api/home` with any of `{"startWithWifi": true}` (Start with Wi-Fi), `{"keepWifi": true}` (Keep Wi-Fi On, kept in `config.json` as `keep_wifi`: with Start with Wi-Fi on, Deck writes `wifi_hold=1` in its status file, and Q2 Pod's Smart Wi-Fi leaves Wi-Fi on while Deck runs and the Q2 is connected; off, the line says 0), `{"tailnet": "<origin>"}` (a Tailscale address a page reached Deck at, kept; 400 for one that isn't a ts.net name, a 100.64/10 address or one MagicDNS short name, on Deck's port) and `{"prefer": "tailnet"}` or `"wifi"` (Use Tailscale: with the Tailscale app installed but not sharing pages, `tailnet` with `"share": true` puts `apps=on` and `https=on` in its settings, which shares every card app's page on the tailnet; the page asks first) and `{"hotspotButton": true}` (the iPhone's `Deck Hotspot` shortcut is made, kept in `config.json` as `hotspot_button`, so a page at any address offers it; `/api/home` says `"hotspotButton"`); answers `{"ok": true, …}` with the state. Preferring Tailscale, the Q2's code and address are the tailnet's once an address is kept.
- `GET /api/home/qr`: an SVG QR code of the address that signs a phone in (the `.local` name's while it is answered, else the Q2's Wi-Fi address; with `?here=http` or `?here=https`, the address the request came to, a tailnet's). 404 with neither.
- `GET /manifest.webmanifest`: with the cookie, its `start_url` is `/?k=<key>`, so an icon added from a signed-in page signs itself in. The page is plain HTTP on the Wi-Fi, so the key crosses it unencrypted, and an icon's goes to whichever device answers at its address: on a Wi-Fi with someone untrusted on it, a device that takes the name can get the key. Turning Deck off, deleting `.deck/config.json` and opening Deck makes a new one. The page asks for it with `crossorigin="use-credentials"`; it is never cached.

## Info

`GET /api/info`

```json
{
  "name": "Deck", "version": "1.5.1",
  "player": true,
  "screen": true,
  "library": {"state": "ready", "tracks": 1987, "albums": 160, "artists": 90, "scanned": 1987, "total": 1987, "etag": "\"a1b2\""}
}
```

`player` is false when the firmware has no `player` interface (Deck then browses but can't play: the page says to update Q2 Pod). `library.state` is `scanning`, `ready` or `none` (no card).

## Live state: `GET /api/events`

Server-Sent Events. The first event is a full `state`; after that `patch` events carry only the top-level keys that changed. Every event's `id` is the state's version `v`, so a reconnect with `Last-Event-ID` gets the patches since, or a full `state` when that's simpler. A comment line every 15 s keeps proxies open.

```
event: state
id: 41
data: {"v":41, "connected":true, "playback":{...}, "track":{...}, ...}

event: patch
id: 42
data: {"v":42, "playback":{"status":"paused","posMs":61200,"lenMs":241000}}

event: library
data: {"state":"scanning","scanned":800,"total":1987}
```

The state:

```json
{
  "v": 42,
  "connected": true,
  "playback": {"status": "playing", "posMs": 61200, "lenMs": 241000, "owner": "player"},
  "track": {
    "id": "9f3c1a0b2d4e", "path": "Artist/Album/03 Song.flac",
    "title": "Song", "artist": "Artist", "album": "Album", "albumArtist": "Artist",
    "genre": "Rock", "track": 3, "disc": 1, "year": 2001,
    "albumId": "77aa01bc", "artistId": "1b2c3d4e",
    "art": "/api/art/album/77aa01bc",
    "format": {"codec": "FLAC", "sampleRate": 44100, "bits": 16, "channels": 2, "kbps": 912}
  },
  "volume": {"level": 42, "max": 100},
  "output": "jack",
  "modes": {"shuffle": 0, "repeat": 2, "group": 0},
  "heart": false,
  "accent": "#447cdd",
  "queue": {"hash": "c0ffee12", "pos": 2, "count": 14, "upNext": [3, 4, 5]}
}
```

- `connected` is false when the firmware's state file is missing or stale; the rest is then the last known.
- `posMs` is the position at the moment the event was sent. While `status` is `playing`, the page advances it on its own clock; any later event replaces it.
- `track` is null when nothing is loaded. `path` is relative to the card's root. `art` is null when the song has none.
- `upNext` is empty when the queue plays in its own order from `pos`.
- `accent` is the Q2's accent colour, `#rrggbb` (Graphite's and Ivory's are greys); it comes again as a patch when it changes. null: the page draws in black and white (a Q2 Pod that doesn't give it).
- A `library` event carries what `/api/info`'s `library` does (with `tracks`, `albums`, `artists` and `etag`); one comes first on every stream, then one as a scan counts (at most every half second) and as it ends. A new `etag` means the page reads `/api/library` again.

## Commands: `POST /api/cmd`

```json
{"op": "seek", "ms": 90000}
```

Answer: `{"ok": true, "v": 43}` once the Q2 has taken it, or `{"ok": false, "error": "No output connected"}`. A command the Q2 didn't answer within 3 s is `{"ok": false, "error": "The Q2 didn't answer"}`, and on a firmware without the `player` interface every command is `{"ok": false, "error": "Update Q2 Pod to play from the phone"}`. An unknown op or a field out of range is a 400. Track ids not in the library are left out of `tracks` (at most 5,000 are sent).

| `op` | Fields |
| --- | --- |
| `play`, `pause`, `toggle`, `next`, `prev` | |
| `seek` | `ms` |
| `volume` | `level` 0–100 |
| `shuffle` | `mode` 0–4 |
| `repeat` | `mode` 0–5 |
| `heart` | `on` bool |
| `jump` | `index`, a queue index |
| `playNext` | `index`, a queue index |
| `remove` | `index`, a queue index |
| `play` with tracks | `tracks` (track ids, in order), `start` (index into them, default 0) |
| `insert` | `tracks`, `where`: `next` or `end` |
| `key` | `name` (`centre`, `return`, `play`, `next`, `prev`), optional `action` `down` or `up` (default a press) |
| `wheel` | `ticks`, positive clockwise |
| `touch` | `phase` `d`, `m` or `u`, `x` 0–374, `y` 0–319 |
| `wake` | |

Volume and seek may be sent often (a slider being dragged): Deck sends the Q2 only the latest.

## The queue: `GET /api/queue`

```json
{"hash": "c0ffee12", "pos": 2, "count": 14, "items": [
  {"i": 0, "id": "9f3c1a0b2d4e", "title": "Song", "artist": "Artist", "album": "Album", "ms": 241000, "art": "/api/art/album/77aa01bc"}
]}
```

`count` is the queue's size, more than `items` holds when the firmware's list stops at 5,000. `id` is the library's track id, or null for a song outside the library. Titles come from the library when the song is in it. `ms` is 0 when unknown.

## The library: `GET /api/library`

The whole index, for the page to keep (IndexedDB) and search on its own. Sent gzipped, with an `ETag` that changes when the library does (`If-None-Match` gets a 304).

```json
{
  "etag": "\"a1b2\"",
  "artists": [{"id": "1b2c3d4e", "name": "Artist"}],
  "albums": [{"id": "77aa01bc", "title": "Album", "artist": "Artist", "artistId": "1b2c3d4e", "year": 2001, "genre": "Rock", "art": true}],
  "tracks": [{"id": "9f3c1a0b2d4e", "t": "Song", "a": "Artist", "al": 0, "n": 3, "d": 1, "ms": 241000, "y": 2001, "g": "Rock", "p": "Artist/Album/03 Song.flac", "c": "FLAC", "sr": 44100, "b": 16, "k": 912}]
}
```

`tracks[].al` is an index into `albums`. `c`, `sr`, `b` and `k` are the codec, sample rate, bits and kbps, as the live state's `track.format`; each is left out when unknown. Albums are by album artist and title (a folder's name for untagged songs), artists by album artist. Order: albums by artist then year then title, tracks by album, disc and track.

`POST /api/library/rescan` looks at the card again (only what changed is read again); it answers `{"ok": true}` at once, and `library` events follow.

## Pictures: `GET /api/art/album/<albumId>?s=<px>`

JPEG. `s` is 96, 192, 384 or 768 (a square that size or smaller, never larger than the picture); without it, the picture as it is on the card. `GET /api/art/track/<trackId>?s=` is a song's own (its embedded picture first). Answers carry an `ETag` and `Cache-Control: private, max-age=31536000, immutable` when the URL has `&v=<etag>`, else `no-cache`. 404 when there is none.

## Lyrics: `GET /api/lyrics/<trackId>`

```json
{"synced": true, "lines": [{"ms": 12300, "text": "First line"}]}
```

From the `.lrc` beside the song (`Song.lrc` or `Song.LRC`), else its lyrics tag. Unsynced lyrics are `{"synced": false, "lines": [{"ms": 0, "text": "…"}]}`, one line each. With none, `{"synced": false, "lines": []}`; 404 only for a song not in the library.

## Folders: `GET /api/folders?path=<rel>`

```json
{"path": "Artist", "dirs": [{"name": "Album", "path": "Artist/Album", "art": "/api/art/folder?path=Artist%2FAlbum"}], "tracks": ["9f3c1a0b2d4e"]}
```

## Playlists

- `GET /api/playlists`: `{"playlists": [{"id": "ab12", "name": "Road", "count": 31}]}`, the card's `.m3u` and `.m3u8` files.
- `GET /api/playlists/<id>`: `{"id": "ab12", "name": "Road", "tracks": ["9f3c1a0b2d4e"]}` (songs not in the library left out).

## Mixes

[Mixtape](https://github.com/DiamondBond/q2-mixtape)'s mixes, made by Mixtape: Deck runs the card's `.mixtape/q2-mixtape mix` (its README's For other apps; one at a time, at nice 10, for a minute at most) and passes on what it prints, each song with `track`, its id in the library (null for a song Deck hasn't read). They are there only while a Mixtape with the verb is installed (`.mixtape/q2-mixtape`, with `mix=1` in its `q2app`), looked for at each request. Without one, both routes answer 404 and the page shows no Mixes. The rest of the API is the same with Mixtape or without it.

- `GET /api/mixes` (`HEAD` runs nothing): Mixtape's menu.
  ```json
  {"today": {"name": "Your mix for Sunday", "sub": "Like Band", "key": "artist 1a2b3c4d"}, "recent": [{"name": "Deep Cuts", "sub": "12 songs · 2026-11-29", "key": "recent 0"}], "lastfm": true, "listenbrainz": false, "heard": 1830, "songs": 1987}
  ```
  `today` is null before any plays are counted. `listenbrainz` says whether Mixtape has that username (`lastfm` is always true: Similar Artists needs none), and `heard` how many songs Mixtape has heard (the mixes by sound need them).
- `POST /api/mix` `{"key": "deep"}`: a new mix, which goes into Recent Mixes.
  ```json
  {"key": "deep", "name": "Deep Cuts", "said": "", "songs": [{"id": 4123, "path": "/mnt/mmc/Band/Album/03 Song.flac", "title": "Song", "artist": "Band", "sec": 241, "track": "9f3c1a0b2d4e"}]}
  ```
  `key` is `shuffle`, `forgotten`, `never`, `deep`, `lastfm`, `listenbrainz`, `played` (Most Played, its songs with `plays`; no `op`), `recent 0` to `recent 4` (Recent Mixes' own), or a `key` a mix answered. `{"key": "song", "track": "<id>"}` (or `album`, `artist`) is a mix like a song of the library, its album or its artist. With no songs, `said` says why ("Play some music first").
- `POST /api/mix` `{"key": "deep", "op": "reroll", "ids": [4123, …]}`: that mix (its `key` and its songs' `id`s) made again with other songs, as Mixtape's **Re-roll**. It doesn't go into Recent Mixes.
- `POST /api/mix` `{"key": "deep", "op": "save", "ids": [4123, …]}`: that mix saved as Mixtape's **Save as Playlist** saves it, `_explaylist_data/Deep Cuts Mixtape 2026-11-29.m3u`, which Q2 Pod adds to its Playlists: `{"saved": true, "said": "“Deep Cuts Mixtape 2026-11-29” joins Playlists once nothing plays and you've left the Library"}`. Deck reads the card again, so `/api/playlists` lists it.
- Errors: 400 for a key or op not listed here, 404 without Mixtape or for a `track` not in the library, 502 when Mixtape didn't answer within the minute or answered nothing Deck could read.

The Similar Artists and ListenBrainz mixes ask the network, as on the Q2, and take as long as it does.

## The Q2's screen: `GET /api/screen`

A live copy of the Q2's 375 × 320 screen, for a page that shows it and drives it with the `key`, `wheel`, `touch` and `wake` commands. `/api/info` has `"screen": true` when Deck can read the screen and the firmware takes input (caps word `input`).

The answer is a stream (`application/octet-stream`, never ending) of frames, each a 20-byte header then `len` bytes of payload:

```
u8[4] "Q2SC", u8 kind, u8 flags, u16 reserved (0), u16 x, u16 y, u16 w, u16 h, u32 len  (little-endian)
```

| `kind` | Is |
| --- | --- |
| 1 | a key frame: the whole screen (x, y = 0, w × h = 375 × 320) |
| 2 | a changed rectangle; several may come back to back for changes far apart |
| 3 | the screen is off (`len` 0): show it dark until the next key frame |
| 4 | a keep-alive (`len` 0), after 10 s with nothing else |

A payload is the rectangle's pixels as RGB565, little-endian, row by row, compressed as `flags` says: 1 is raw deflate, each frame a stream of its own (`new DecompressionStream('deflate-raw')`); 0 would be uncompressed. The first frame is a key frame, and so is the first after a screen off and one every 10 s. Each rectangle is the difference from what this stream sent before, so a page that reads slowly gets fewer frames but never a wrong picture. At most `fps` frames a second (`?fps=`, 1–30, default 20), only when the screen changed; the screen is read only while a page watches. Errors: 400 for a bad `fps`, 503 when the screen can't be read or the firmware lacks `input`, or when four pages already watch.

Input goes to the Q2 through `POST /api/cmd`'s `key`, `wheel`, `touch` and `wake`. Wheel ticks waiting to be sent add up into one command (to ±50), and of a touch's moves waiting to be sent only the latest goes; their order with everything else holds. Without the caps word `input` they answer `{"ok": false, "error": "Update Q2 Pod to drive its screen from the phone"}`.

## EQ: EQ Studio's editor, under `/eq/`

There only while [EQ Studio](https://github.com/DiamondBond/q2-eq-studio) is installed on the card (`.eq-studio/q2-eq-studio`), looked for at each request.

`GET /api/eq`: `{"installed": true}`, or `false`. The page asks at each load and shows EQ only when it's true. Without EQ Studio, every path under `/eq/` answers 404.

`/eq/` is EQ Studio's page, for a frame in Deck's (its `Content-Security-Policy` lets it read squig.link and be framed by Deck's page alone), and its API is EQ Studio's own, the same paths with `/eq/` before them and the same JSON, behind Deck's sign-in: Deck's cookie, `X-Q2: 1` on a change, and `POST /eq/api/login` as `POST /api/login`.

- `GET /eq/api/state`: `{"live": true, "mode": "peq", "preset": "<the Q2's PEQ as preset text>", "error": null, "tone": {"q2": true, "up": false}}`. `live` is false (the rest null) on a Q2 Pod without the caps word `eq`; `mode` is `off`, `3eq` or `peq`; `error` is why the Q2 didn't answer. `tone.q2` is whether the Q2 can play the tone (Q2 Pod's caps word `screen`), `tone.up` whether EQ Studio's Tone Generator is open on the Q2.
- `PUT /eq/api/eq`, the body a preset as text (Equalizer APO's, as the card's `EQ` folder holds them, 16 KB at most, 413 over): it plays at once. `{"ok": true, "mode": "peq"}`, or `{"ok": false, "error": "line 2: <why>"}` when the Q2 refuses it.
- `PUT /eq/api/mode` `{"on": false}`: the EQ off, or on. `{"ok": true, "mode": "off"}`.
- `PUT /eq/api/tone` `{"on": true, "freq": 1000, "level": -20, "side": "all", "left": -20, "right": -20}`: the tone for the Q2's Tone Generator (Library → Apps → EQ Studio), `side` `all`, `L` or `R`, and each side's dBFS with the EQ's gain in, or `null` for silent. The page sends it every 2 s while it plays there; one not sent again for 20 s goes silent. `{"ok": true, "up": false}`; 400 for a body that isn't one, 503 when the Q2 can't play it.
- `DELETE /eq/api/tone`: the Tone Generator ends and the Q2 has its output back. `{"ok": true}`.
- Both answer 503 on a Q2 Pod without the live EQ.
- `GET /eq/api/card`: `{"files": [{"name": "HD 600", "file": "HD 600.txt", "size": 412, "mtime": 1795902914}]}`, the card's `EQ` folder.
- `GET`, `PUT` (the preset's text; 409 when there's one by that name, unless `&replace=1`) and `DELETE /eq/api/card/file?name=HD%20600.txt`: one of them. A name ends in `.txt`, without `/ \ : * ? " < > |` or a dot first (400). 503 while the card is away (USB storage).
- `GET /eq/presets.json`: AutoEq's presets, EQ Studio's `presets.json.gz` sent as it is (gzipped, with an `ETag`), signed in or not; 404 when it isn't on the card.

Deck sets and reads the Q2's EQ through `/tmp/q2-deck.eq` and `.eq.done`, as EQ Studio does through its own ([docs/firmware.md](firmware.md)).

## Bluetooth playback

The standalone page in `web/bluetooth/` uses Bluetooth LE directly. Deck advertises service
`036b6fd3-0010-489c-bbd8-59fd63bd101a` with characteristic `036b6fd3-0011-489c-bbd8-59fd63bd101a`.
Both reads and writes require an encrypted link.

- Write `code 012345` with the six digits from the Q2, preserving leading zeroes. Ten failures
  pause sign-in for one minute. Only that device can read or control playback until it writes
  `bye`, disconnects or goes idle for two minutes.
- Write one ASCII command with response, at most 20 bytes, without a newline. The commands are
  `play`, `pause`, `toggle`, `prev`, `next`, `volume N`, `seek N` (milliseconds), `shuffle N`,
  `repeat N` and `heart N` (0 or 1). The numeric limits match the HTTP player commands.
- Read after each command and every two seconds while visible. The UTF-8 JSON value fits in 512
  bytes. A read at offset zero takes a fresh snapshot. Read subsequent offsets from that snapshot.
  It returns `{"ready":false}` while waiting for the player. Otherwise it includes `ready`, `status`,
  `title`, `artist`, `album`, `posMs`, `lenMs`, `volume`, `max`, `output`, `shuffle`, `repeat`, `heart`
  and `error` (the previous command’s error, if any). Long tags are shortened to fit.
