import { useQuery } from '@tanstack/react-query';
import { apiFetch } from '../api/client';
import { resolveBrowserWatchRegion } from './watchRegion';
import type { MediaType, WatchProviders } from '../types';

export function getWatchProviders(mediaType: MediaType, tmdbId: number, init?: RequestInit) {
  const region = resolveBrowserWatchRegion();
  const suffix = region ? `?region=${encodeURIComponent(region)}` : '';
  return apiFetch<WatchProviders>(`/api/media/${mediaType}/${tmdbId}/watch-providers${suffix}`, init);
}

export function useWatchProviders(mediaType: MediaType | null, tmdbId: number | null) {
  const watchRegion = resolveBrowserWatchRegion();
  return useQuery({
    queryKey: ['catalog', 'watch-providers', mediaType, tmdbId, watchRegion],
    queryFn: ({ signal }) => getWatchProviders(mediaType as MediaType, tmdbId as number, { signal }),
    enabled: mediaType !== null && tmdbId !== null && Number.isFinite(tmdbId),
    staleTime: 15 * 60_000,
  });
}
