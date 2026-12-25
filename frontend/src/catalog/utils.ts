import type { MediaSearchResult, MediaType, SearchResult } from '../types';
import { posterHatch } from '../utils';
import { buildIdSlug } from '../routing/seoUrls';

const TMDB_IMAGE_BASE = 'https://image.tmdb.org/t/p';
export type TmdbImageSize = 'w45' | 'w92' | 'w185' | 'w342' | 'w500' | 'w780';
export type TmdbImageShape = 'poster' | 'backdrop';

interface ImageDimensions {
  width: number;
  height: number;
}

const POSTER_DIMENSIONS: Record<TmdbImageSize, ImageDimensions> = {
  w45: { width: 45, height: 68 },
  w92: { width: 92, height: 138 },
  w185: { width: 185, height: 278 },
  w342: { width: 342, height: 513 },
  w500: { width: 500, height: 750 },
  w780: { width: 780, height: 1170 },
};

const BACKDROP_DIMENSIONS: Record<TmdbImageSize, ImageDimensions> = {
  w45: { width: 45, height: 25 },
  w92: { width: 92, height: 52 },
  w185: { width: 185, height: 104 },
  w342: { width: 342, height: 192 },
  w500: { width: 500, height: 281 },
  w780: { width: 780, height: 439 },
};

export function tmdbImageUrl(path: string | null | undefined, size: TmdbImageSize = 'w500') {
  return path ? `${TMDB_IMAGE_BASE}/${size}${path}` : null;
}

/** ISO 3166-1 alpha-2 (e.g. GB) → regional indicator flag emoji. */
export function countryFlagEmoji(code: string): string {
  return String.fromCodePoint(...[...code].map((letter) => 0x1f1e6 + letter.charCodeAt(0) - 65));
}

export function tmdbArtworkUrl(
  posterPath: string | null | undefined,
  backdropPath: string | null | undefined,
  posterSize: TmdbImageSize = 'w500',
  backdropSize: TmdbImageSize = 'w780',
) {
  return tmdbImageUrl(posterPath, posterSize) ?? tmdbImageUrl(backdropPath, backdropSize);
}

export function tmdbImageDimensions(size: TmdbImageSize, shape: TmdbImageShape = 'poster') {
  if (shape === 'backdrop') {
    return BACKDROP_DIMENSIONS[size];
  }
  return POSTER_DIMENSIONS[size];
}

export function mediaImageAlt(
  title: string,
  mediaType: MediaType,
  shape: 'poster' | 'backdrop' | 'still' = 'poster',
) {
  if (shape === 'backdrop') {
    return `${title} ${mediaType === 'movie' ? 'Movie' : 'TV'} Backdrop`;
  }
  if (shape === 'still') {
    return `${title} Episode Still`;
  }
  return `${title} ${mediaType === 'movie' ? 'Movie' : 'TV'} Poster`;
}

export function personProfileImageAlt(name: string) {
  return `${name} Profile Photo`;
}

export function formatRating10(score: number | null | undefined) {
  return typeof score === 'number' ? score.toFixed(1) : '—';
}

export function formatReleaseYear(year: number | null | undefined) {
  return year ?? 'TBA';
}

export function getPersonHref(personId: number, name?: string | null) {
  return name ? `/people/${buildIdSlug(personId, name)}` : `/people/${personId}`;
}

export function isMediaType(value: string | undefined): value is MediaType {
  return value === 'movie' || value === 'tv';
}

export function searchResultMeta(result: MediaSearchResult) {
  return `${result.mediaType.toUpperCase()}${result.releaseYear ? ` · ${result.releaseYear}` : ''}`;
}

export function searchResultPosterStyle(result: MediaSearchResult) {
  return posterHatch(result.mediaType === 'movie' ? 24 : 210);
}

export function isMediaSearchResult(result: SearchResult): result is MediaSearchResult {
  return result.resultType === 'media';
}
