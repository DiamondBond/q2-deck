// An album's page and an artist's.

import { h, icon } from '../dom.js';
import { art } from '../ui/art.js';
import { lib, albumArt, albumArtById } from '../library.js';
import { link } from '../router.js';
import { count, duration } from '../format.js';
import {
  page, watchTitle, libraryState, trackRow, fillTrack, wireTrackRows, playButtons, albumMenu,
  albumGridSmall, sectionHead, songList, moreButton,
} from './common.js';

function notFound(p, what) {
  p.el.append(libraryState() || h('div.empty', null, h('div.empty-icon', null, icon('info')), h('h2', null, `${what} Not Found`),
    h('p', null, 'The library may have changed since. Try Albums.')));
  return { el: p.el };
}

export function album(route) {
  const al = lib.albumById.get(route.params.id);
  const p = page({ title: al?.title || 'Album', back: '#/albums', large: false, cls: 'detail' });
  if (!al) return notFound(p, 'Album');
  const artist = lib.artistById.get(al.artistId);
  const meta = [al.genre, al.year].filter(Boolean).join(' · ');
  const title = h('h1.hero-title', null, al.title);
  const hero = h('section.hero', null,
    art('hero-art', { url: albumArt(al), size: 300, id: al.id, name: al.title, lazy: false }),
    h('div.hero-text', null,
      title,
      artist ? h('a.hero-artist', { href: link('artist', artist.id) }, al.artist) : h('p.hero-artist', null, al.artist),
      meta ? h('p.hero-meta', null, meta) : null,
      h('div.hero-actions', null, playButtons(al.tracks), moreButton(`More for ${al.title}`, (b) => albumMenu(al.idx, b)))));
  p.el.append(hero);
  watchTitle(p.bar, title);

  const box = h('div.rows.tracklist', { role: 'list' });
  let disc = null;
  for (const ti of al.tracks) {
    const t = lib.tracks[ti];
    if (al.discs > 1 && (t.d || 1) !== disc) {
      disc = t.d || 1;
      box.append(h('div.disc-head', { role: 'presentation' }, icon('disc'), `Disc ${disc}`));
    }
    const row = trackRow('number');
    // The artist under a title only where it isn't the album's.
    fillTrack(row, ti, { sub: t.a && t.a !== al.artist ? t.a : '' });
    box.append(row);
  }
  wireTrackRows(box, () => al.tracks);
  p.el.append(box);
  p.el.append(h('p.album-foot', null, `${count(al.tracks.length, 'song')}, ${duration(al.ms)}`));
  return { el: p.el };
}

export function artist(route) {
  const ar = lib.artistById.get(route.params.id);
  const p = page({ title: ar?.name || 'Artist', back: '#/artists', large: false, cls: 'detail' });
  if (!ar) return notFound(p, 'Artist');
  const all = ar.albums.flatMap((ai) => lib.albums[ai].tracks);
  const title = h('h1.hero-title', null, ar.name);
  p.el.append(h('section.hero.artist-hero', null,
    art('hero-art.round', { url: albumArtById(ar.art), size: 220, id: ar.id, name: ar.name, lazy: false }),
    h('div.hero-text', null,
      title,
      h('p.hero-meta', null, `${count(ar.albums.length, 'album')} · ${count(all.length, 'song')}`),
      h('div.hero-actions', null, playButtons(all)))));
  watchTitle(p.bar, title);

  p.el.append(sectionHead('Albums'));
  p.el.append(albumGridSmall(ar.albums, { sub: (al) => [al.year].filter(Boolean).join('') || '\u00a0' }));

  if (all.length) {
    const more = all.length > 6 ? h('a.text-btn', { href: link('artist', ar.id, 'songs') }, 'See All') : null;
    p.el.append(sectionHead('Songs', more));
    const box = h('div.rows', { role: 'list' });
    const shown = all.slice(0, 6);
    for (const ti of shown) {
      const row = trackRow('art');
      fillTrack(row, ti, { sub: lib.albums[lib.tracks[ti].al]?.title });
      box.append(row);
    }
    wireTrackRows(box, () => all);
    p.el.append(box);
  }
  return { el: p.el };
}

export function artistSongs(route) {
  const ar = lib.artistById.get(route.params.id);
  const p = page({ title: ar ? `${ar.name}` : 'Songs', back: ar ? link('artist', ar.id) : '#/artists' });
  if (!ar) return notFound(p, 'Artist');
  const all = ar.albums.flatMap((ai) => lib.albums[ai].tracks);
  p.el.append(h('div.list-top', null, h('p.page-count', null, count(all.length, 'song')), playButtons(all)));
  const sl = songList(all, { sub: (ti) => lib.albums[lib.tracks[ti].al]?.title });
  p.el.append(sl.el);
  return { el: p.el, destroy: () => sl.list.destroy() };
}
