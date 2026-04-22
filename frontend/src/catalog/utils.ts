import type { MediaSummary, MediaType, PersonSearchResult, SearchResult } from '../types';
import { posterHatch } from '../utils';

const TMDB_IMAGE_BASE = 'https://image.tmdb.org/t/p';
type TmdbImageSize = 'w92' | 'w185' | 'w342' | 'w500' | 'w780';

export function tmdbImageUrl(path: string | null | undefined, size: TmdbImageSize = 'w500') {
  return path ? `${TMDB_IMAGE_BASE}/${size}${path}` : null;
}

export function tmdbArtworkUrl(
  posterPath: string | null | undefined,
  backdropPath: string | null | undefined,
  posterSize: TmdbImageSize = 'w500',
  backdropSize: TmdbImageSize = 'w780',
) {
  return tmdbImageUrl(posterPath, posterSize) ?? tmdbImageUrl(backdropPath, backdropSize);
}

export function formatRating10(score: number | null | undefined) {
  return typeof score === 'number' ? score.toFixed(1) : '—';
}

export function formatCommunityScore(score: number | null | undefined) {
  return typeof score === 'number' ? `${score}%` : '—';
}

export function formatReleaseYear(year: number | null | undefined) {
  return year ?? 'TBA';
}

export function getMediaHref(media: Pick<MediaSummary, 'id' | 'mediaType'>) {
  return `/media/${media.mediaType}/${media.id}`;
}

export function getPersonHref(personId: number) {
  return `/people/${personId}`;
}

export function isMediaType(value: string | undefined): value is MediaType {
  return value === 'movie' || value === 'tv';
}

export function searchResultLabel(result: SearchResult) {
  return result.resultType === 'person' ? result.title : result.title;
}

export function searchResultMeta(result: SearchResult) {
  if (result.resultType === 'person') {
    return result.knownForDepartment || 'Person';
  }

  return `${result.mediaType.toUpperCase()}${result.releaseYear ? ` · ${result.releaseYear}` : ''}`;
}

export function searchResultPosterStyle(result: SearchResult) {
  if (result.resultType === 'person') {
    return posterHatch(24);
  }

  return posterHatch(result.mediaType === 'movie' ? 24 : 210);
}

export function searchResultHref(result: SearchResult) {
  return result.resultType === 'person' ? getPersonHref(result.id) : getMediaHref(result);
}

export function isPersonResult(result: SearchResult): result is PersonSearchResult {
  return result.resultType === 'person';
}
