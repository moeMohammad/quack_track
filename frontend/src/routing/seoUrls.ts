import type { MediaType, MediaVariant } from '../types';

const ID_SLUG_PATTERN = /^(\d+)(?:-(.*))?$/;

export function slugify(value: string | null | undefined): string {
  const slug = (value ?? '')
    .normalize('NFD')
    .replace(/[\u0300-\u036f]/g, '')
    .replace(/&/g, ' and ')
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '');

  return slug || 'untitled';
}

export function parseIdSlug(value: string | null | undefined): { id: number; slug: string } | null {
  if (!value) {
    return null;
  }
  const match = ID_SLUG_PATTERN.exec(value);
  if (!match) {
    return null;
  }
  const id = Number(match[1]);
  if (!Number.isSafeInteger(id) || id <= 0) {
    return null;
  }
  return { id, slug: match[2] ?? '' };
}

export function buildIdSlug(id: number, title: string | null | undefined): string {
  return `${id}-${slugify(title)}`;
}

export function buildMediaHref(media: {
  mediaType: MediaType;
  mediaVariant?: MediaVariant;
  id: number;
  title?: string | null;
}): string {
  if (media.mediaType === 'tv' && media.mediaVariant === 'specials') {
    return buildSpecialsHref(media.id, media.title);
  }
  return `/${media.mediaType}/${buildIdSlug(media.id, media.title)}`;
}

export function buildMediaHrefFromTmdb(
  mediaType: MediaType,
  tmdbId: number,
  title: string | null | undefined,
  mediaVariant?: MediaVariant,
): string {
  return buildMediaHref({ mediaType, mediaVariant, id: tmdbId, title });
}

export function specialsParentTitle(title: string | null | undefined): string | null | undefined {
  if (!title) return title;
  return title.endsWith(': Specials') ? title.slice(0, -': Specials'.length) : title;
}

export function buildSpecialsHref(showTmdbId: number, showTitle: string | null | undefined): string {
  return `/tv/${buildIdSlug(showTmdbId, specialsParentTitle(showTitle))}/specials`;
}

export function buildSpecialEpisodeHref(
  showTmdbId: number,
  showTitle: string | null | undefined,
  episodeNumber: number,
  episodeTitle?: string | null,
): string {
  return `${buildSpecialsHref(showTmdbId, showTitle)}/episode/${buildIdSlug(
    episodeNumber,
    episodeTitle || `episode-${episodeNumber}`,
  )}`;
}

export function buildTvEpisodeHref(
  showTmdbId: number,
  showTitle: string | null | undefined,
  seasonNumber: number,
  episodeNumber: number,
  episodeTitle?: string | null,
): string {
  if (seasonNumber === 0) {
    return buildSpecialEpisodeHref(showTmdbId, showTitle, episodeNumber, episodeTitle);
  }
  return `/tv/${buildIdSlug(showTmdbId, showTitle)}/season/${seasonNumber}/episode/${buildIdSlug(
    episodeNumber,
    episodeTitle || `episode-${episodeNumber}`,
  )}`;
}

interface EntryMedia {
  mediaType: MediaType;
  mediaVariant?: MediaVariant;
  parentTitle?: string | null;
  tmdbId: number;
  title: string;
}

export function buildEntryHref(media: EntryMedia): string {
  return buildMediaHrefFromTmdb(media.mediaType, media.tmdbId, media.parentTitle ?? media.title, media.mediaVariant);
}

export function buildReviewTargetHref(
  media: EntryMedia,
  seasonNumber: number | null | undefined,
  episodeNumber: number | null | undefined,
): string {
  if (media.mediaType !== 'tv' || seasonNumber == null) {
    return buildEntryHref(media);
  }
  if (episodeNumber == null) {
    return `${buildEntryHref(media)}?season=${seasonNumber}`;
  }
  return buildTvEpisodeHref(media.tmdbId, media.parentTitle ?? media.title, seasonNumber, episodeNumber);
}

export function buildUserHref(username: string): string {
  return `/user/${encodeURIComponent(username)}`;
}

export function buildUserTabHref(username: string, tab: string): string {
  return `${buildUserHref(username)}/${encodeURIComponent(tab)}`;
}

export function buildCollectionHref(username: string, collectionSlug: string): string {
  return `${buildUserHref(username)}/collection/${encodeURIComponent(collectionSlug)}`;
}
