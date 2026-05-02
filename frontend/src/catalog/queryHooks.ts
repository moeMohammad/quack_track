import { useQuery } from '@tanstack/react-query';
import {
  discoverMedia,
  getEpisodeDetail,
  getMediaDetail,
  getPersonDetail,
  getSeasonEpisodes,
  getTrendingMedia,
  searchMulti,
} from './api';
import type { MediaType } from '../types';

export function useCatalogSearch(query: string) {
  const trimmed = query.trim();

  return useQuery({
    queryKey: ['catalog', 'search', trimmed],
    queryFn: () => searchMulti(trimmed),
    enabled: trimmed.length >= 2,
    staleTime: 30_000,
  });
}

export function useTrendingCatalog(type: MediaType | 'all' = 'all', window: 'day' | 'week' = 'week', page = 1) {
  return useQuery({
    queryKey: ['catalog', 'trending', type, window, page],
    queryFn: () => getTrendingMedia({ type, window, page }),
    staleTime: 60_000,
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
    queryFn: () =>
      discoverMedia({
        type,
        sort,
        genre: options?.genre,
        year: options?.year,
        page,
      }),
    staleTime: 60_000,
  });
}

export function useMediaDetail(mediaType: MediaType | null, tmdbId: number | null) {
  return useQuery({
    queryKey: ['catalog', 'detail', mediaType, tmdbId],
    queryFn: () => getMediaDetail(mediaType as MediaType, tmdbId as number),
    enabled: mediaType !== null && tmdbId !== null && Number.isFinite(tmdbId),
    staleTime: 60_000,
  });
}

export function useSeasonEpisodes(mediaType: MediaType | null, tmdbId: number | null, season: number | null) {
  return useQuery({
    queryKey: ['catalog', 'episodes', mediaType, tmdbId, season],
    queryFn: () => getSeasonEpisodes(mediaType as MediaType, tmdbId as number, season as number),
    enabled: mediaType === 'tv' && tmdbId !== null && season !== null && Number.isFinite(tmdbId),
    staleTime: 60_000,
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
    queryFn: () =>
      getEpisodeDetail(mediaType as MediaType, tmdbId as number, season as number, episode as number),
    enabled:
      mediaType === 'tv' &&
      tmdbId !== null &&
      season !== null &&
      episode !== null &&
      Number.isFinite(tmdbId),
    staleTime: 60_000,
  });
}

export function usePersonDetail(personId: number | null) {
  return useQuery({
    queryKey: ['catalog', 'person', personId],
    queryFn: () => getPersonDetail(personId as number),
    enabled: personId !== null && Number.isFinite(personId),
    staleTime: 60_000,
  });
}
