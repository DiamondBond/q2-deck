![Deck on a computer: the library's albums, then Up Next open beside them, then the Q2's own screen above its click wheel, each fading into the next, the player bar below](docs/screens/screens.svg)

<p>
  <img src="docs/phone-album.jpg" width="32%" alt="Deck on a phone: an album, its song playing">
  <img src="docs/phone-q2.jpg" width="32%" alt="Deck on a phone: the Q2's own screen, live, above its click wheel">
  <img src="docs/phone-settings.jpg" width="32%" alt="Deck on a phone: Settings, following the Q2's Cobalt accent">
</p>

Play [Q2 Pod](https://github.com/DiamondBond/q2-pod) from your phone, tablet or computer: what's playing with its cover and lyrics, play and pause, the side buttons, a seek bar and the volume, the queue, and the whole library on the card to browse and search, by album, artist, folder or playlist.

A card app for the Shanling Q2. Install it from Q2 Pod's App Store, or unzip `deck.zip` at the card's root (it holds one folder, `.deck`). It then appears in Library → **Apps**.

After Q2 Pod moves Deck, look in `.q2/apps/deck/` for the files listed under `.deck/` below, including `config.json` and the `art/` folder.

## Using it

For playback without Wi-Fi, use [Bluetooth Remote](#bluetooth-remote).

Open **Deck** on the Q2: it shows a QR code. Scan it with a phone on the same Wi-Fi as the Q2 and the remote opens, signed in. Or type the address under the code into a browser, a phone's or a computer's, and enter the PIN beside it. Return on the Q2 leaves the code; **Open on Your Phone** shows it again. Any number of phones and computers can be open at once, and each follows what the others do.

The first time, Deck reads the card's songs: their tags, length and format, and whether they hold a cover. That takes a while on a big card, and the Q2 shows how far it has got; after that, each start shows the library at once and reads only the songs that changed. A rescan from the page looks again after you copy music to the card.

The Q2 stays awake for two minutes after the phone last played, paused or turned something, and Deck turns itself off after 15 minutes with no page open (unless it starts with Wi-Fi, below).

| Q2's row | Says |
| --- | --- |
| Open on Your Phone | The address and PIN; shows the QR code |
| Bluetooth Remote | Let a nearby phone control playback and show its one-time code |
| Start with Wi-Fi | Q2 Pod starts Deck as the Q2 joins Wi-Fi (on a Q2 Pod that can) |
| Keep Wi-Fi On | With Start with Wi-Fi on: Smart Wi-Fi leaves Wi-Fi on while Deck runs (Q2 Pod 2.0.0 or later) |
| Library | How many songs and albums, or how far reading the card has got |
| No player control | This Q2 Pod can't take the phone's commands: update it |

### Bluetooth Remote

Leave Wi-Fi and the hotspot off. The phone shows the track, artist and album, with play/pause, previous and next, seek, volume, shuffle, repeat and favourite. Sound stays on the Q2’s selected output. Use the full Wi-Fi page for library browsing, covers, the queue and screen control.

1. **Once while online**, open **Settings → Away From Wi-Fi → Bluetooth Remote** on Deck’s Tailscale HTTPS address, or serve the files in [web/bluetooth/](web/bluetooth/) together in a folder on a trusted HTTPS site and open that folder. Use [Chrome on Android](https://developer.chrome.com/docs/capabilities/bluetooth) or a Web Bluetooth browser such as [Bluefy on iPhone](https://apps.apple.com/us/app/bluefy-web-ble-browser/id1492822055). Safari and the Q2’s plain HTTP address can’t open the Bluetooth chooser.
2. When the page says **Ready offline**, bookmark it in that browser. If the browser can’t save the page, keep the tab open. The controls work without a network once the page is loaded.
3. Turn on Bluetooth on the Q2 and phone. Open **Library → Apps → Deck** on the Q2, press Return to leave the Wi-Fi screen and switch **Bluetooth Remote** on. If Deck started with Wi-Fi and stopped when you turned Wi-Fi off, open it again from Apps.
4. Tap **Choose Q2** on the phone, select the Deck name on the Q2, enter the six digits under **Bluetooth Remote** and accept any Bluetooth pairing prompt. The Bluetooth code is separate from the Wi-Fi PIN.

One phone can control Deck over Bluetooth at a time. **Disconnect** gives the Q2 a new code, as does losing the link or going two minutes without a request. Bluetooth Remote is off each time Deck starts. If the switch is missing, check that Q2 Pod offers both `bt` and `player` in `/tmp/q2-addon.caps`. If the Q2 can’t advertise, turn off SyncLink and try again.

### On your Home Screen

The QR code holds the Q2's address on this Wi-Fi, which the next network changes. So Deck also answers at **q2deck.local:8030**, on whatever Wi-Fi the Q2 joins, and the page opened from the code moves there by itself when the phone reaches it. An icon added from there opens Deck, signed in, on any Wi-Fi the phone shares with the Q2: home, work, or the phone's own hotspot.

**Settings → Home Screen → Add to Home Screen** does it. It goes to q2deck.local first if the page isn't there yet, then shows the browser's own Install where there is one (Chrome and Edge, on a secure address such as Tailscale's HTTPS), or else the steps for that phone and browser: Safari on an iPhone or iPad (⋯, Share, Add to Home Screen, Add, as iOS 26 has it), Chrome, Samsung Internet and Firefox on Android, and other browsers on iOS. On a computer it shows a code to scan with the phone, which opens Deck there, signed in, and the computer's own steps. The group also says where the address in use works.

Turn on **Start with Wi-Fi** (on the Q2's Deck page, or in Settings) and Q2 Pod starts Deck whenever the Q2 joins Wi-Fi, so the icon finds it with no visit to Library → Apps. Deck then stays on while Wi-Fi is, rather than stopping when unused; with **Smart Wi-Fi** on (System settings → Power), Wi-Fi itself still goes off after 5 minutes with nothing using it, and Deck with it. Smart Wi-Fi counts only what the Q2 itself uses, so a phone using Deck doesn't keep the Wi-Fi on, unless you also turn on **Keep Wi-Fi On** (Q2 Pod 2.0.0 or later): Smart Wi-Fi then leaves Wi-Fi on while the Q2 is connected, so Deck can be reached, at the cost of battery; Standby and Auto Power-Off still apply. It is off at first, so Smart Wi-Fi wins until you turn it on, and it doesn't turn Wi-Fi back on or keep the Q2 looking for a network it has lost. After an App Store update, Deck starts with Wi-Fi again once it has been opened on the Q2.

- The name is `.local`, which iOS, macOS, Windows and current Android look up on the Wi-Fi itself (multicast DNS). An Android phone sharing its own hotspot looks up nothing there, nor does an older Android or a network that blocks multicast: the page then stays at the code's address, which works as before.
- Another device already called q2deck makes Deck take q2deck-2, and keep it (`.deck/config.json`'s `host`).
- The icon holds Deck's key, so it opens without the PIN, and Deck's page isn't encrypted on Wi-Fi: on a Wi-Fi with someone you don't trust, a device that takes the name q2deck.local can get the key. For a new key, turn Deck off, delete `.deck/config.json` and open Deck again: that also makes a new PIN, and turns Start with Wi-Fi and Use Tailscale off.
- Two Q2s on one Wi-Fi: the second takes q2deck-2, so an icon made before may open the other one. Add it again from the right one.
- An icon added at the code's address keeps that address: Settings says so, and has the link to add one from q2deck.local instead.

**Away from Wi-Fi with the Q2**, it joins your phone's hotspot, once it has joined it before. On a phone, when Deck can't reach the Q2, a card comes up by itself: it looks for a Tailscale tunnel to the Q2 first, goes through it if one answers, and otherwise says there's none and offers what brings it back: on an iPhone, **Turn On Hotspot**, which runs a shortcut you make once (the card's **Set Up Hotspot**, or **Settings → Away From Wi-Fi → Hotspot Button**, walks through it: Shortcuts' **Set Personal Hotspot**, named `Deck Hotspot`). The Q2 keeps that it's made, so a page at any of its addresses, or a new icon, has the button too. Then Deck looks for the Q2 every second and a half for two minutes, and is back as soon as it has joined. An icon on Tailscale's HTTPS address opens even with the Q2 out of reach, with the card up at once; one on a plain address can't open then, and Settings says so. With **Smart Wi-Fi** on (System settings → Power), the Q2 stops looking for Wi-Fi after 5 minutes unused, so Settings says to turn it off. A web page can't turn a hotspot on by itself; a shortcut can, and a page can run one.

**Away from any Wi-Fi the phone shares**, [Tailscale for Q2 Pod](https://github.com/js-surya/q2-tailscale) with **Q2 Apps on Tailscale** on puts Deck at the Q2's Tailscale address, which works from anywhere your phone has Tailscale on. With its **Use HTTPS**, that address is secure, so an icon added there opens Deck even with the Q2 out of reach, says so, and reconnects once it's back.

**Settings → Home Screen → Use Tailscale** makes that the address Deck opens at: the Q2's code holds it, a page opened elsewhere moves there when the phone reaches it, and Add to Home Screen adds it from there. A phone with Tailscale off still gets q2deck.local. It's one switch: with Q2 Apps on Tailscale off, it asks, then turns that on (with Use HTTPS) in the Tailscale app's settings on the card. That shares every card app's page with your Tailscale devices, and puts the Q2's Tailscale name in a public list of certificates; turning Use Tailscale off leaves both on. The Tailscale app takes it when it next starts; the note under the switch says when that's still to come, or when the phone needs Tailscale on. Deck works the address out from the Tailscale app's settings and its search domain (and tries the short names MagicDNS gives it, `q2-pod`, `q2-pod-1`…), or from a page opened at it, and the Q2's code moves there once a phone has reached Deck there. With it on, a page that loses the Q2 at the Wi-Fi or `.local` address looks for it through Tailscale every few seconds and goes there as soon as it answers. Off is the default.

If Deck says it can't find the Q2 away from home: Tailscale has to be on and connected on both the phone and the Q2 (System settings → Network → Tailscale on the Q2), and Use Tailscale's note says which is missing. Open Deck once on home Wi-Fi with the phone's Tailscale on so it learns the address, then add the icon from there.

### What plays

The page shows the song playing as Deck reads it from the card: its cover, its album and artist, and its format (FLAC 16/44.1, MP3 320 kbps…). The seek bar moves on the phone's clock between the Q2's updates, so it runs smoothly without the Q2 sending a message every second.

Lyrics come from a `.lrc` file beside the song with the same name (`03 Song.flac`, `03 Song.lrc`), timed lines following the song, or else from the song's lyrics tag.

### On the lock screen

**Settings → Lock Screen Controls** (experimental, off by default) puts the Q2's song, art and progress on a phone's lock screen, in Control Center and on a paired watch, with play/pause, next, previous and scrubbing, which go to the Q2. A web page gets those only while it plays sound, so Deck plays silence on the phone while they're on: unmuted, on a loop it never pauses (a Home Screen web app paused for a few seconds can't be started again from the lock screen), which also keeps the page following the Q2 with the phone locked. It starts on a tap (the switch, then any tap in Deck), and ends after 15 minutes with the Q2 paused, a minute out of reach, or when other audio takes over or the phone's sound output changes (AirPods taken out, a Bluetooth speaker gone); a tap brings it back. While it's on, other audio on the phone stops, and it uses some battery. The phone may show Pause while the Q2 is paused (the silence plays on): the button plays it all the same.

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

On the card: `.deck/config.json` holds the code's key and the PIN, made the first time and kept, so a phone signed in once stays signed in (delete the file for new ones), the `.local` name (`host`) Start with Wi-Fi (`start_with_wifi`, which Deck also writes into its `q2app` as `wifi=1`) and Keep Wi-Fi On (`keep_wifi`, asked of Q2 Pod as `wifi_hold=1` in Deck's status file). `.deck/library.cache` is what Deck read from each song, and `.deck/art/` the small covers; both may be deleted at any time and are made again.

## Building

`./build.sh` builds `dist/deck.zip` (and `dist/.deck/`, what it holds): static Go for the Q2 (32-bit little-endian MIPS, soft float), the nan2008 ELF flag set and the binary checked by `tools/package.py`, the zip byte-identical from build to build. It needs Go 1.22 or later and Python 3. EQ Studio’s editor, [godbus](https://github.com/godbus/dbus) for BlueZ and their dependencies are pinned in `go.mod` and kept in `vendor/`, so a build needs no network. Run `go mod vendor` after changing a pin. The tag readers (`internal/tags`) and the picture scaler (`internal/art`) are Deck's own. `go test ./...` runs the checks; `internal/tags/testdata/make.sh` makes their songs again with ffmpeg.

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
