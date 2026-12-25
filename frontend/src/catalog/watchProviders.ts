import { useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { buildQuery } from '../api/buildQuery';
import { apiFetch } from '../api/client';
import { resolveBrowserWatchRegion, setStoredWatchRegion } from './watchRegion';
import type { MediaType, WatchProviders } from '../types';

function getWatchProviders(mediaType: MediaType, tmdbId: number, region: string | undefined, init?: RequestInit) {
  return apiFetch<WatchProviders>(`/api/media/${mediaType}/${tmdbId}/watch-providers${buildQuery({ region })}`, init);
}

export function useWatchProviders(mediaType: MediaType | null, tmdbId: number | null) {
  const [region, setRegion] = useState(resolveBrowserWatchRegion);
  const query = useQuery({
    queryKey: ['catalog', 'watch-providers', mediaType, tmdbId, region],
    queryFn: ({ signal }) => getWatchProviders(mediaType as MediaType, tmdbId as number, region, { signal }),
    enabled: mediaType !== null && tmdbId !== null && Number.isFinite(tmdbId),
    staleTime: 15 * 60_000,
  });
  const changeRegion = (code: string) => {
    setStoredWatchRegion(code);
    setRegion(code);
  };
  return { query, region: region ?? query.data?.region, changeRegion };
}
