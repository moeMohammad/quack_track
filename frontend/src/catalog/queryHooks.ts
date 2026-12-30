import {
  keepPreviousData,
  queryOptions,
  useQuery,
  useQueryClient,
  usePrefetchQuery,
  type QueryClient,
} from '@tanstack/react-query';
import {
  discoverMedia,
  getEpisodeDetail,
  getMediaDetail,
  getPersonDetail,
  getSeasonEpisodes,
  getSpecialsDetail,
  getTrendingMedia,
  searchMulti,
} from './api';
import type { MediaType, MediaVariant } from '../types';

type CachedMediaEntry = {
  mediaType?: MediaType;
  mediaVariant?: MediaVariant;
  tmdbId?: number;
  title?: string;
  posterPath?: string | null;
};

function hasStaleMediaEntry(
  data: unknown,
  mediaType: MediaType,
  tmdbId: number,
  mediaVariant: MediaVariant,
  title: string,
  posterPath: string | null,
): boolean {
  const matchesStale = (item: unknown): boolean => {
    if (!item || typeof item !== 'object') return false;
    const entry = item as CachedMediaEntry;
    if (entry.mediaType !== mediaType || entry.tmdbId !== tmdbId) return false;
    if ((entry.mediaVariant ?? 'main') !== mediaVariant) return false;
    return entry.posterPath !== posterPath || (entry.title !== undefined && entry.title !== title);
  };

  if (Array.isArray(data)) {
    return data.some(matchesStale);
  }
  if (data && typeof data === 'object' && 'pages' in data && Array.isArray((data as { pages?: unknown }).pages)) {
    return (data as { pages: Array<{ content?: unknown[] }> }).pages.some(
      (page) => Array.isArray(page?.content) && page.content.some(matchesStale),
    );
  }
  return false;
}

export function invalidateStaleLibraryMedia(
  queryClient: QueryClient,
  mediaType: MediaType,
  tmdbId: number,
  mediaVariant: MediaVariant,
  detail: { title: string; posterPath?: string | null },
) {
  const posterPath = detail.posterPath ?? null;
  const cachedQueries = [
    ...queryClient.getQueriesData({ queryKey: ['user-library'] }),
    ...queryClient.getQueriesData({ queryKey: ['airing-soon'] }),
  ];
  const stale = cachedQueries.some(([, data]) =>
    hasStaleMediaEntry(data, mediaType, tmdbId, mediaVariant, detail.title, posterPath),
  );
  if (!stale) return;
  void queryClient.invalidateQueries({ queryKey: ['user-library'] });
  void queryClient.invalidateQueries({ queryKey: ['airing-soon'] });
  void queryClient.invalidateQueries({ queryKey: ['collections'] });
  void queryClient.invalidateQueries({ queryKey: ['feed'] });
  void queryClient.invalidateQueries({ queryKey: ['reviews'] });
}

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

function trendingOptions(type: MediaType) {
  return queryOptions({
    queryKey: ['catalog', 'trending', type],
    queryFn: ({ signal }) => getTrendingMedia(type, { signal }),
    staleTime: 10 * 60_000,
  });
}

export function useTrendingCatalog(type: MediaType) {
  return useQuery(trendingOptions(type));
}

function discoverOptions(type: MediaType, sort: string) {
  return queryOptions({
    queryKey: ['catalog', 'discover', type, sort],
    queryFn: ({ signal }) => discoverMedia(type, sort, { signal }),
    staleTime: 10 * 60_000,
  });
}

export function useDiscoveredCatalog(type: MediaType, sort: string) {
  return useQuery(discoverOptions(type, sort));
}

/** Starts the four rails BrowsePage shows. Keep the arguments in step with that page. */
export function usePrefetchBrowseCatalog() {
  usePrefetchQuery(trendingOptions('movie'));
  usePrefetchQuery(discoverOptions('movie', 'vote_average.desc'));
  usePrefetchQuery(discoverOptions('movie', 'primary_release_date.desc'));
  usePrefetchQuery(discoverOptions('tv', 'popularity.desc'));
}

function mediaDetailOptions(queryClient: QueryClient, mediaType: MediaType | null, tmdbId: number | null) {
  return queryOptions({
    queryKey: ['catalog', 'detail', mediaType, tmdbId],
    queryFn: async ({ signal }) => {
      const detail = await getMediaDetail(mediaType as MediaType, tmdbId as number, { signal });
      invalidateStaleLibraryMedia(queryClient, detail.mediaType, detail.id, 'main', detail);
      return detail;
    },
    enabled: mediaType !== null && tmdbId !== null && Number.isFinite(tmdbId),
    staleTime: 15 * 60_000,
  });
}

export function useMediaDetail(mediaType: MediaType | null, tmdbId: number | null) {
  return useQuery(mediaDetailOptions(useQueryClient(), mediaType, tmdbId));
}

function specialsDetailOptions(queryClient: QueryClient, tmdbId: number | null) {
  return queryOptions({
    queryKey: ['catalog', 'detail', 'tv', tmdbId, 'specials'],
    queryFn: async ({ signal }) => {
      const detail = await getSpecialsDetail(tmdbId as number, { signal });
      invalidateStaleLibraryMedia(queryClient, 'tv', detail.id, 'specials', detail);
      return detail;
    },
    enabled: tmdbId !== null && Number.isFinite(tmdbId),
    staleTime: 15 * 60_000,
  });
}

export function useSpecialsDetail(tmdbId: number | null) {
  return useQuery(specialsDetailOptions(useQueryClient(), tmdbId));
}

/** Starts a title's detail request during render, before its page can mount. */
export function usePrefetchMediaDetail(
  mediaType: MediaType | null,
  tmdbId: number | null,
  mediaVariant: MediaVariant = 'main',
) {
  const queryClient = useQueryClient();
  if (mediaType === null || tmdbId === null) return;
  if (mediaVariant === 'specials') {
    prefetchOnce(queryClient, specialsDetailOptions(queryClient, tmdbId));
  } else {
    prefetchOnce(queryClient, mediaDetailOptions(queryClient, mediaType, tmdbId));
  }
}

// usePrefetchQuery, for a query that only sometimes applies.
function prefetchOnce(queryClient: QueryClient, options: ReturnType<typeof mediaDetailOptions>) {
  if (!queryClient.getQueryState(options.queryKey)) {
    void queryClient.prefetchQuery(options);
  }
}

export function useSeasonEpisodes(mediaType: MediaType | null, tmdbId: number | null, season: number | null) {
  return useQuery({
    queryKey: ['catalog', 'episodes', mediaType, tmdbId, season],
    queryFn: ({ signal }) =>
      getSeasonEpisodes(mediaType as MediaType, tmdbId as number, season as number, { signal }),
    enabled: mediaType === 'tv' && tmdbId !== null && season !== null && Number.isFinite(tmdbId),
    staleTime: 15 * 60_000,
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
    staleTime: 15 * 60_000,
  });
}

export function usePersonDetail(personId: number | null) {
  return useQuery({
    queryKey: ['catalog', 'person', personId],
    queryFn: ({ signal }) => getPersonDetail(personId as number, { signal }),
    enabled: personId !== null && Number.isFinite(personId),
    staleTime: 15 * 60_000,
  });
}
