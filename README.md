![Deck on a computer: the library's albums, then Up Next open beside them, then the Q2's own screen above its click wheel, each fading into the next, the player bar below](docs/screens/screens.svg)

<p>
  <img src="docs/phone-album.jpg" width="32%" alt="Deck on a phone: an album, its song playing">
  <img src="docs/phone-q2.jpg" width="32%" alt="Deck on a phone: the Q2's own screen, live, above its click wheel">
  <img src="docs/phone-settings.jpg" width="32%" alt="Deck on a phone: Settings, following the Q2's Cobalt accent">
</p>

Play [Q2 Pod](https://github.com/DiamondBond/q2-pod) from your phone, tablet or computer: what's playing with its cover and lyrics, play and pause, the side buttons, a seek bar and the volume, the queue, and the whole library on the card to browse and search, by album, artist, folder or playlist.

A card app for the Shanling Q2. Install it from Q2 Pod's App Store, or unzip `deck.zip` at the card's root (it holds one folder, `.deck`). It then appears in Library → **Apps**.

## Using it

Open **Deck** on the Q2: it shows a QR code. Scan it with a phone on the same Wi-Fi as the Q2 and the remote opens, signed in. Or type the address under the code into a browser, a phone's or a computer's, and enter the PIN beside it. Return on the Q2 leaves the code; **Open on Your Phone** shows it again. Any number of phones and computers can be open at once, and each follows what the others do.

The first time, Deck reads the card's songs: their tags, length and format, and whether they hold a cover. That takes a while on a big card, and the Q2 shows how far it has got; after that, each start shows the library at once and reads only the songs that changed. A rescan from the page looks again after you copy music to the card.

The Q2 stays awake for two minutes after the phone last played, paused or turned something, and Deck turns itself off after 15 minutes with no page open.

| Q2's row | Says |
| --- | --- |
| Open on Your Phone | The address and PIN; shows the QR code |
| Library | How many songs and albums, or how far reading the card has got |
| No player control | This Q2 Pod can't take the phone's commands: update it |

### What plays

The page shows the song playing as Deck reads it from the card: its cover, its album and artist, and its format (FLAC 16/44.1, MP3 320 kbps…). The seek bar moves on the phone's clock between the Q2's updates, so it runs smoothly without the Q2 sending a message every second.

Lyrics come from a `.lrc` file beside the song with the same name (`03 Song.flac`, `03 Song.lrc`), timed lines following the song, or else from the song's lyrics tag.

### On the lock screen

**Settings → Lock Screen Controls** (experimental, off by default) puts the Q2's song, art and progress on a phone's lock screen, in Control Center and on a paired watch, with play/pause, next, previous and scrubbing, which go to the Q2. A web page gets those only while it plays sound, so Deck plays silence on the phone while they're on: unmuted, on a loop it never pauses (a Home Screen web app paused for a few seconds can't be started again from the lock screen), which also keeps the page following the Q2 with the phone locked. It starts on a tap (the switch, then any tap in Deck), and ends after 15 minutes with the Q2 paused, a minute out of reach, or when other audio takes over; a tap brings it back. While it's on, other audio on the phone stops, and it uses some battery. The phone may show Pause while the Q2 is paused (the silence plays on): the button plays it all the same.

### The library

Albums are grouped by album artist and title, so a two-disc album in two folders is one album; songs with no album artist stay with their folder (a compilation's songs together, its artist **Various Artists**), and untagged songs make an album of their folder. Lists sort as the Q2's do, ignoring case and a leading "The". Covers are `cover.jpg`, `folder.jpg`, `front.jpg` or `album.jpg` in the album's folder (or `.png`, or any picture there), else the first song's own picture; the phone gets them made small, and they're kept in `.deck/art` for the next time. Playlists are the card's `.m3u` and `.m3u8` files, the Q2's own among them.

Songs Deck reads: FLAC, MP3, M4A (AAC and ALAC), Ogg Vorbis, Opus, WAV, AIFF, APE, WavPack, DSF, DFF and WMA.

### Mixes

With [Mixtape](https://github.com/DiamondBond/q2-mixtape) on the card, the page has **Mixes** too, in the sidebar and, on a phone, on the Library page. They are Mixtape's own, made by Mixtape: **Your mix for** the day, **Shuffle**, **Most Played**, **Forgotten Favourites**, **Never Played** and **Deep Cuts**; **From a Song**, **From an Album** and **From an Artist**, picked from the library; **Similar Artists**, made from your plays with no account needed, and **Recommendations** once Mixtape has a ListenBrainz username; and **Recent Mixes**. A mix lists its songs with their covers. **Play** plays it on the Q2, **Re-roll** makes it again with other songs, and **Save as Playlist** saves it as Mixtape does, as `Deep Cuts Mixtape 2026-11-29.m3u` in `_explaylist_data`: the Q2 adds it to its Playlists, and Deck lists it with the others.

Mixes shows only while a Mixtape that makes them for other apps is installed (its `q2app` has `mix=1`). Deck looks at each page load, so a Mixtape installed from the App Store shows them the next time the page opens. Without one, the page has no Mixes and is otherwise the same.

### The Q2's screen

On a Q2 Pod that takes input from card apps (the word `input` in `/tmp/q2-addon.caps`), the page can also show the Q2's own screen, live, and drive it: its buttons, the click wheel and touches, for anything the page itself doesn't do. Deck reads the screen only while a page shows it, at up to 20 frames a second, and sends only the parts that changed, compressed. Up to four pages can show it at once. Firmware without `input` shows no screen and takes no keys from the page; the rest works as before.

### EQ

With [EQ Studio](https://github.com/DiamondBond/q2-eq-studio) installed on the card, the page has an **EQ** too, in the sidebar and, on a phone, under Settings: EQ Studio's own editor, its presets, its Response tab and the card's EQ folder, beside the player. On a Q2 Pod that takes the EQ from card apps (the word `eq` in `/tmp/q2-addon.caps`) what you set plays at once; on one that doesn't, the EQ says so, and saves presets to the card's `EQ` folder for the Q2's EQ page to import. EQ Studio needn't be running. Deck looks for it each time the page opens, so one installed from the App Store shows at the next visit; without it, the page has no EQ.

### The player interface

Deck plays through Q2 Pod's player interface for card apps ([docs/firmware.md](docs/firmware.md)): a Q2 Pod with it (1.9.6 or later) lists the word `player` in `/tmp/q2-addon.caps`. Without it Deck still browses the library and shows covers and lyrics, but can't play, and the page says to update Q2 Pod.

### For other apps

The page talks to Deck over a plain HTTP and JSON API, described in [docs/api.md](docs/api.md): a live state as Server-Sent Events, commands, the queue, the library, pictures and lyrics. Another client signs in the same way, with the QR code's key or the PIN.

## Files

The EQ reads and writes the card as EQ Studio does: its presets are EQ Studio's `.eq-studio/presets.json.gz`, and those saved go to `EQ/`.

On the card: `.deck/config.json` holds the code's key and the PIN, made the first time and kept, so a phone signed in once stays signed in (delete the file for new ones). `.deck/library.cache` is what Deck read from each song, and `.deck/art/` the small covers; both may be deleted at any time and are made again.

## Building

`./build.sh` builds `dist/deck.zip` (and `dist/.deck/`, what it holds): static Go for the Q2 (32-bit little-endian MIPS, soft float), the nan2008 ELF flag set and the binary checked by `tools/package.py`, the zip byte-identical from build to build. It needs Go 1.22 or later and Python 3. Outside Go's standard library it uses one module, EQ Studio's editor (its `studio` package), pinned in `go.mod` and kept in `vendor/`, so a build needs no network (`go mod vendor` after changing the pin); the tag readers (`internal/tags`) and the picture scaler (`internal/art`) are Deck's own. `go test ./...` runs the checks; `internal/tags/testdata/make.sh` makes their songs again with ffmpeg.

On a computer, `-sim` plays a stand-in for Q2 Pod's player, with the songs of a folder of your own ([DEV.md](DEV.md)):

```
go run . -sim -card ~/Music -dir /tmp/deckdev/.deck -tmp /tmp/deckdev -port 8030
```

It prints the address with the key. With `-sim` the screen mirror shows a stand-in Q2 screen, drawn over two of Q2 Pod's screenshots, that answers the keys, the wheel and touches. `python3 tools/icons.py` draws `card/icon.png` and `card/icon-40.png` (needs Pillow).

## Credits

- **File Browser** by group-a-study ([q2-filebrowser](https://github.com/group-a-study/q2-filebrowser)), MIT: the Q2 glue (`internal/q2`, `internal/q2spot`, `internal/qr`, `build.sh`, `tools/package.py`, `card/run`) and the sign-in. Its licence is `internal/LICENSE`.
- **Q2 Pod**'s screenshots (its `assets/screenshots`, GPL-3.0): the simulator's screen (`internal/sim/screens`).
- **EQ Studio** ([q2-eq-studio](https://github.com/DiamondBond/q2-eq-studio)), GPL-3.0: Deck is built the way it is, and the EQ is its editor (`vendor/`), with what EQ Studio credits for it (tyleree's Q2 Theme Studio's EQ tab).

## Licence

GPL-3.0-only (`LICENSE`), with an added permission to offer it, or an app based on it, through app stores such as Apple's App Store and TestFlight ([APP-STORE-EXCEPTION.md](APP-STORE-EXCEPTION.md)). The files from File Browser keep their MIT licence.
