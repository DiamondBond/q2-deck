# Deck and Q2 Pod: the `player` interface

Deck reads what the Q2 plays and controls it through files in `/tmp`, as every card app talks to Q2 Pod. A Q2 Pod with this interface lists the word `player` in `/tmp/q2-addon.caps`. The firmware never names Deck: any card app whose `q2app` holds `player=1` gets the same.

Card paths are written as the firmware sees them, `/mnt/mmc/…`.

## State: `/tmp/q2-player`

While an app with `player=1` runs (launched, or restarting), the firmware keeps `/tmp/q2-player` up to date: written whole (temp file and rename) whenever its text changes, looked at every 100 ms on the UI thread, and once more right after a request is answered. With no such app running, the file is removed.

One `key=value` per line; a value's tabs, CRs and LFs are written as spaces. Keys a reader doesn't know are ignored, so the firmware may add more.

| Key | Value |
| --- | --- |
| `status` | `playing`, `paused` or `stopped` (`mclGetPlayStatus` 2, 3, else) |
| `owner` | who has the sound: `player` (Q2's own player), `radio`, `spotify`, `game`, `none` |
| `kind` | the queue's class, `MCL_TYPE`, in hex (`1` folder, `f001` song list, `ff10` album, `f1` online…) |
| `path` | the playing song's path, `/mnt/mmc/…`; empty when nothing is loaded or the song isn't on the card |
| `title`, `artist`, `album`, `albumartist`, `genre` | the playing song's tags (`now_tag`, as Now Playing shows them) |
| `track`, `disc` | numbers, 0 unknown |
| `cuestart`, `cueend` | a CUE track's start and end in its file, ms (whole seconds); 0 otherwise |
| `sec`, `len` | elapsed and length in whole seconds (`player_playtime_and_length`), -1 unknown |
| `volume`, `maxvolume` | 0–100, the level the Q2 shows, and Maximum Volume |
| `output` | `jack`, `bluetooth`, `usb`, or `airplay` while Q2 Pod casts to an AirPlay speaker |
| `shuffle` | 0–4: Off, All Songs, Songs in Album, Albums, Albums and Songs (`playback_option(0)`) |
| `repeat` | 0–5: One Song, One Album, All, Repeat Song, Repeat Album, Repeat All (`playback_option(1)`) |
| `group` | 0 albums, 1 folders (`playback_option(2)`) |
| `heart` | 1 when the playing song is in My Favourites; 0 outside a local queue |
| `pos`, `count` | the playing record's index in the queue (`MCL_POS`), and the queue's size |
| `queue` | the queue's hash in hex: it changes when the queue's songs or order change |
| `upnext` | up to 50 queue indices, comma-separated, in the order they will play (`playback_upcoming`); empty when that order is the queue's own from `pos` on |
| `accent` | the Q2's accent colour, `rrggbb` in hex (Graphite's and Ivory's are greys); missing on firmware before it |

`sec` moves once a second while playing, so the file changes about once a second; a reader takes the moment it saw `sec` change as that second's start.

## The queue: `/tmp/q2-player.queue`

Written whole whenever `queue` changes, while the state file is kept: its first line is the hash, then one line per record, in queue order, up to 5000:

```
<path>\t<title>\t<artist>\t<album>\t<albumartist>\t<track>\t<cuestart>\t<cueend>
```

A record's text is the record's own (a song not yet played may have only its file name as title). A queue longer than 5000 ends with a line `more\t<count>`.

## Requests: `/tmp/q2-<id>.player`

The app writes the file whole: a seq on the first line (1 to 23 bytes of `[0-9A-Za-z]`, new for every request), then up to 16 command lines. The firmware reads a new one within about 30 ms (every UI pass, at most every 30 ms), runs its commands in order and answers in `/tmp/q2-<id>.player.done`, written whole:

- `<seq> ok`
- `<seq> error <N>: <why>`: command line N (1 is the line after the seq) was refused; the lines before it took effect, none after it ran.

One at a time: a request replaced before it was read is never answered. A seq `.player.done` already answers is taken as done.

| Command | Does |
| --- | --- |
| `play`, `pause`, `toggle` | as Play/Pause (Require Output is asked before a start) |
| `next`, `prev` | as the side buttons (Previous past 10 s restarts the song) |
| `seek <ms>` | to that place in the song (a paused song stays paused) |
| `volume <0-100>` | the Q2's volume, held to Maximum Volume, saved |
| `shuffle <0-4>`, `repeat <0-5>` | the queue menu's Shuffle and Repeat (a local queue only) |
| `heart <0\|1>` | the playing song into or out of My Favourites |
| `jump <index>` | play that queue index (as an Up Next row) |
| `playnext <index>` | that queued song plays next (as Up Next's Play Next; turns on advanced play if it is off) |
| `remove <index>` | that song leaves the queue (not the playing one) |
| `load <index>` | a new queue from `/tmp/q2-<id>.list`, playing from the first song found at or after that line (non-empty lines counted), without opening Now Playing |
| `insert next`, `insert end` | `/tmp/q2-<id>.list`'s songs after the playing one, or at the end; into an empty queue they load without playing |

`/tmp/q2-<id>.list` is the app's: one card path per line (`/mnt/mmc/…`, no `..` segment), at most 5000 lines. A path that isn't there is skipped.

Command words are case-sensitive, one space before the argument; a missing, extra or non-numeric argument, the playing index for `playnext` and `remove`, and a 17th line are `Bad value`. A title is the file name when the tag is empty, and a path is empty for a song not on the card.

Errors the app shows as they are: `No output connected`, `Not a local queue`, `Nothing is playing`, `No such song in the queue`, `Unknown command`, `Bad value`.

## The Q2's screen and keys (caps word `input`)

A Q2 Pod with the word `input` also takes these commands in the same request file, for a card app that mirrors the Q2's screen and drives it. The app reads the screen itself from `/dev/fb0` (root:video, 660; a card app runs in the video group). Buttons Lock doesn't apply to them, as it doesn't to SyncLink's keys.

| Command | Does |
| --- | --- |
| `key <name>` | a press and release of `centre`, `return`, `play`, `next` or `prev`, as the hardware's |
| `key <name> down`, `key <name> up` | the two halves, for a hold (Centre held opens the hold menu) |
| `wheel <n>` | `n` ticks of the click wheel, positive clockwise (down a list), at most 50 |
| `touch d <x> <y>`, `touch m <x> <y>`, `touch u <x> <y>` | a finger down, moved, lifted, in the upright 375 × 320 view's pixels |
| `wake` | lights the screen if it is off (nothing else: no click) |

The state gains `screen=on|off`.

## The EQ (caps word `eq`)

A Q2 Pod with the word `eq` takes the EQ from any running card app, Deck's EQ among them (its code is EQ Studio's `studio` package, q2-pod's `patch/addon_eq.c` the firmware's side). The app writes `/tmp/q2-deck.eq` whole: a seq on its first line, then `get`, `on`, `off` or a preset in the card `EQ` folder's text, which plays at once as the EQ page's Apply does. The answer is `/tmp/q2-deck.eq.done`: `<seq> ok`, then `mode off|3eq|peq` and the PEQ as preset text; or `<seq> error <why>`, and nothing changed. The firmware reads a new seq on its 500 ms poll; one request at a time.

