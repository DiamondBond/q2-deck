# Working on Deck on a computer

`-sim` plays a stand-in for Q2 Pod's player in the `-tmp` folder (the caps, state and queue files of
[docs/firmware.md](docs/firmware.md), and answers to `.player` requests), on a real clock, with the
songs of the `-card` folder. The whole API of [docs/api.md](docs/api.md) answers.

```
go run . -sim -card ~/Music -dir /tmp/deckdev/.deck -tmp /tmp/deckdev -port 8030 -web web
```

- It prints the sign-in address: `http://<ip>:8030/?k=<key>` (and the PIN). Open it once and the
  cookie keeps the browser signed in; `http://localhost:8030/?k=<key>` works too. The key and PIN stay
  in `/tmp/deckdev/.deck/config.json`.
- `-web web` serves the page from the `web/` folder as it is on disk, so a reload shows an edit with no
  rebuild. Without it the page built into the binary serves.
- The first scan reads the whole card (a few seconds for 2,000 songs); its cache,
  `/tmp/deckdev/.deck/library.cache`, makes the next start's index serve at once. Thumbnails are kept
  in `/tmp/deckdev/.deck/art/`.
- `-accent 447cdd` (Cobalt; any `rrggbb`) gives the simulated Q2 an accent colour. Without it the
  state's `accent` is null, as from a Q2 Pod that doesn't give one, and the page draws in black and white.
- The simulator also has a screen for `/api/screen`: Home (the wheel moves the selection, Centre or a
  tap opens a row), a list of the library's albums (Centre or a tap plays one) and Now Playing (the
  wheel turns the volume, a tap on the bar seeks), Return or a tap on the title bar going back. It goes
  dark after 2 minutes without input, as the Q2's does; `wake` or any input lights it.
- The simulator answers the live EQ too (`/tmp/deckdev/q2-deck.eq`), keeping what's set. The EQ shows
  once EQ Studio is in the `-card` folder: an empty `.eq-studio/q2-eq-studio` does, with EQ Studio's
  `data/presets.json.gz` beside it for the presets.
- The simulator starts paused on the album in the middle of the library. It never stops by itself
  (`-idle 15m` to try the idle stop).
- Without `-sim` (and no firmware writing `-tmp`), `player` is false and the page browses only.
- The simulator answers mDNS as `q2deck-sim.local` (not the Q2's `q2deck`, which it would take from a Q2 on
  the same network); `-host <name>` for another, `-host off` for none. A page opened at the computer's LAN
  IP moves there, as on a phone. Its caps include `wifi` and `switch`, so Start with Wi-Fi shows; with no
  `q2app` in `-dir` it is kept in `config.json` only.
- Q2 Pod's settings are `-tmp`'s `config.ini` with `-sim` (`/mnt/data/config.ini` on the Q2): `[Q2POD]` then
  `SMARTWIFI=1` shows Settings' Smart Wi-Fi warning. `-tmp`'s `resolv.conf` stands for the Q2's: a line
  `search tail1234.ts.net # q2-tailscale` is a Tailscale app signed in and connected.
- `node web-test/home.mjs` checks the move to the `.local` name, the manifest's `start_url`, Settings'
  Home Screen group and Start with Wi-Fi, through two proxies it starts, so neither a LAN IP nor mDNS is
  needed. On `localhost` the page registers its service worker (as on a tailnet's HTTPS address), so
  stopping the simulator under an open page shows the kept page and its banner.
- `node web-test/bluetooth.mjs` opens `http://localhost:8030/bluetooth/` in Chromium, goes offline,
  then uses a stand-in Web Bluetooth device for sign-in, playback and disconnect. Set `DECK_URL` to
  use another port. The page can also run from a static HTTPS directory with no Deck web server.
  `go test ./...` exercises the Q2 menu and GATT callbacks on a private bus when `dbus-daemon` is
  installed. Turning on Bluetooth Remote through the simulator’s menu uses the real system BlueZ.
- With `-sim`, Mixes answer from a stand-in for Mixtape (`internal/sim/mixtape.go`): songs of the
  `-card` folder at random, and **Save as Playlist** writes the `.m3u` into its `_explaylist_data`.
  Without `-sim`, Deck runs the folder's `.mixtape/q2-mixtape`, as on the Q2.

Try it with curl:

```
K=<key>; C="Cookie: q2deck=$K"
curl -H "$C" localhost:8030/api/info
curl -N -H "$C" localhost:8030/api/events
curl -H "$C" -H 'X-Q2: 1' -X POST localhost:8030/api/cmd -d '{"op":"toggle"}'
curl -H "$C" localhost:8030/eq/api/state
curl -H "$C" -H 'X-Q2: 1' -X PUT localhost:8030/eq/api/eq --data-binary $'Filter 1: ON PK Fc 1000 Hz Gain -3 dB Q 1.41\n'
```
