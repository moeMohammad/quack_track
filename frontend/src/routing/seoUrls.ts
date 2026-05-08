import type { MediaType } from '../types';

const ID_SLUG_PATTERN = /^(\d+)(?:-(.*))?$/;

export function slugify(value: string | null | undefined): string {
  const slug = (value ?? '')
    .normalize('NFD')
    .replace(/[\u0300-\u036f]/g, '')
    .replace(/&/g, ' and ')
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '')
    .replace(/-{2,}/g, '-');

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

export function buildMediaHref(media: { mediaType: MediaType; id: number; title?: string | null }): string {
  return `/${media.mediaType}/${buildIdSlug(media.id, media.title)}`;
}

export function buildMediaHrefFromTmdb(
  mediaType: MediaType,
  tmdbId: number,
  title: string | null | undefined,
): string {
  return buildMediaHref({ mediaType, id: tmdbId, title });
}

export function buildTvEpisodeHref(
  showTmdbId: number,
  showTitle: string | null | undefined,
  seasonNumber: number,
  episodeNumber: number,
  episodeTitle?: string | null,
): string {
  return `/tv/${buildIdSlug(showTmdbId, showTitle)}/season/${seasonNumber}/episode/${buildIdSlug(
    episodeNumber,
    episodeTitle || `episode-${episodeNumber}`,
  )}`;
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
