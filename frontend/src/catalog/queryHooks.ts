import { keepPreviousData, useQuery } from '@tanstack/react-query';
import {
  discoverMedia,
  getEpisodeDetail,
  getMediaDetail,
  getWatchProviders,
  getPersonDetail,
  getSeasonEpisodes,
  getSpecialsDetail,
  getTrendingMedia,
  searchMulti,
} from './api';
import { resolveBrowserWatchRegion } from './watchRegion';
import type { MediaType } from '../types';

export function useCatalogSearch(query: string, page = 1, options?: { keepPreviousData?: boolean }) {
  const trimmed = query.trim();

  return useQuery({
    queryKey: ['catalog', 'search', trimmed, page],
    queryFn: ({ signal }) => searchMulti(trimmed, page, { signal }),
    enabled: trimmed.length >= 2,
    staleTime: 30_000,
    placeholderData: options?.keepPreviousData ? keepPreviousData : undefined,
  });
}

export function useTrendingCatalog(type: MediaType | 'all' = 'all', window: 'day' | 'week' = 'week', page = 1) {
  return useQuery({
    queryKey: ['catalog', 'trending', type, window, page],
    queryFn: ({ signal }) => getTrendingMedia({ type, window, page }, { signal }),
    staleTime: 5 * 60_000,
  });
}

export function useDiscoveredCatalog(
  type: MediaType,
  sort = 'popularity.desc',
  page = 1,
  options?: {
    genre?: number;
    year?: number;
  },
) {
  return useQuery({
    queryKey: ['catalog', 'discover', type, sort, options?.genre, options?.year, page],
    queryFn: ({ signal }) =>
      discoverMedia({
        type,
        sort,
        genre: options?.genre,
        year: options?.year,
        page,
      }, { signal }),
    staleTime: 5 * 60_000,
  });
}

export function useMediaDetail(mediaType: MediaType | null, tmdbId: number | null) {
  return useQuery({
    queryKey: ['catalog', 'detail', mediaType, tmdbId],
    queryFn: ({ signal }) => getMediaDetail(mediaType as MediaType, tmdbId as number, { signal }),
    enabled: mediaType !== null && tmdbId !== null && Number.isFinite(tmdbId),
    staleTime: 5 * 60_000,
  });
}

export function useWatchProviders(mediaType: MediaType | null, tmdbId: number | null) {
  const watchRegion = resolveBrowserWatchRegion();
  return useQuery({
    queryKey: ['catalog', 'watch-providers', mediaType, tmdbId, watchRegion],
    queryFn: ({ signal }) => getWatchProviders(mediaType as MediaType, tmdbId as number, { signal }),
    enabled: mediaType !== null && tmdbId !== null && Number.isFinite(tmdbId),
    staleTime: 5 * 60_000,
  });
}

export function useSpecialsDetail(tmdbId: number | null) {
  return useQuery({
    queryKey: ['catalog', 'detail', 'tv', tmdbId, 'specials'],
    queryFn: ({ signal }) => getSpecialsDetail(tmdbId as number, { signal }),
    enabled: tmdbId !== null && Number.isFinite(tmdbId),
    staleTime: 5 * 60_000,
  });
}

export function useSeasonEpisodes(mediaType: MediaType | null, tmdbId: number | null, season: number | null) {
  return useQuery({
    queryKey: ['catalog', 'episodes', mediaType, tmdbId, season],
    queryFn: ({ signal }) =>
      getSeasonEpisodes(mediaType as MediaType, tmdbId as number, season as number, { signal }),
    enabled: mediaType === 'tv' && tmdbId !== null && season !== null && Number.isFinite(tmdbId),
    staleTime: 5 * 60_000,
  });
}

export function useEpisodeDetail(
  mediaType: MediaType | null,
  tmdbId: number | null,
  season: number | null,
  episode: number | null,
) {
  return useQuery({
    queryKey: ['catalog', 'episode', mediaType, tmdbId, season, episode],
    queryFn: ({ signal }) =>
      getEpisodeDetail(mediaType as MediaType, tmdbId as number, season as number, episode as number, { signal }),
    enabled:
      mediaType === 'tv' &&
      tmdbId !== null &&
      season !== null &&
      episode !== null &&
      Number.isFinite(tmdbId),
    staleTime: 5 * 60_000,
  });
}

export function usePersonDetail(personId: number | null) {
  return useQuery({
    queryKey: ['catalog', 'person', personId],
    queryFn: ({ signal }) => getPersonDetail(personId as number, { signal }),
    enabled: personId !== null && Number.isFinite(personId),
    staleTime: 5 * 60_000,
  });
}
