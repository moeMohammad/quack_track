import { useInfiniteQuery, useMutation, useQuery, useQueryClient, type QueryClient } from '@tanstack/react-query';
import { useEffect, useRef, useState } from 'react';
import type { MediaType, MediaVariant } from '../types';
import { useMe } from '../auth/queryHooks';
import type {
  EpisodeProgressChange,
  EpisodeProgress,
  EpisodeProgressBatchResult,
  EpisodeProgressItem,
  LibraryEntryDetail,
  LibraryStatusCounts,
  LibraryItem,
  LibraryItemInput,
  ListUserLibraryPageOptions,
  ListUserLibraryOptions,
  RewatchProgress,
  RewatchEpisodeProgressBatchResult,
  SeasonEntry,
  SeasonEntryInput,
} from './api';
import {
  getEpisodeProgress,
  getLibraryItem,
  getUserLibraryCounts,
  getSeasonRewatch,
  getSeasonEntry,
  listAiringSoon,
  listUserLibraryPage,
  listUserLibrary,
  logMovieRewatch,
  markNextEpisode,
  peekNextEpisode,
  removeLibraryItem,
  setEpisodeWatchedBatch,
  setRewatchEpisodeWatchedBatch,
  startSeasonRewatch,
  toggleFavorite,
  upsertLibraryItem,
  upsertSeasonEntry,
} from './api';
import type { AiringSoonItem, NextEpisodeInfo } from './api';

const USER_LIBRARY_PAGE_SIZE = 50;

function libraryKey(mediaType: MediaType, tmdbId: number, mediaVariant: MediaVariant = 'main') {
  return ['library', mediaType, tmdbId, mediaVariant] as const;
}

function episodeProgressKey(mediaType: MediaType, tmdbId: number, season: number, mediaVariant: MediaVariant = 'main') {
  return ['library-episodes', mediaType, tmdbId, season, mediaVariant] as const;
}

function seasonRewatchKey(mediaType: MediaType, tmdbId: number, season: number, mediaVariant: MediaVariant = 'main') {
  return ['library-season-rewatch', mediaType, tmdbId, season, mediaVariant] as const;
}

function userLibraryKey(username: string, options: ListUserLibraryOptions) {
  return [
    'user-library',
    username.toLowerCase(),
    options.mediaType ?? null,
    options.status ?? null,
  ] as const;
}

function userLibraryCountsKey(username: string, mediaType: MediaType) {
  return ['user-library', username.toLowerCase(), mediaType, 'counts'] as const;
}

function userLibraryStatusPageKey(username: string, options: ListUserLibraryPageOptions) {
  return [
    'user-library',
    username.toLowerCase(),
    options.mediaType,
    options.status,
    options.sort ?? 'default',
    options.direction ?? 'desc',
    'page',
  ] as const;
}

function invalidateUserDerived(qc: QueryClient, username: string | null | undefined) {
  qc.invalidateQueries({ queryKey: ['user-library'] });
  qc.invalidateQueries({ queryKey: ['feed'] });
  if (username) {
    qc.invalidateQueries({ queryKey: ['user-profile', username.toLowerCase()] });
  }
}

function nextEpisodeKey(mediaType: MediaType, tmdbId: number, mediaVariant: MediaVariant = 'main') {
  return ['library-next-episode', mediaType, tmdbId, mediaVariant] as const;
}

const EPISODE_BATCH_DELAY_MS = 600;

type BatchMutationOptions<T> = {
  onSuccess?: (data: T) => void;
  onError?: (error: Error) => void;
};

function isBeforeIso(left: string | null | undefined, right: string | null | undefined) {
  if (!left || !right) return false;
  const leftTime = Date.parse(left);
  const rightTime = Date.parse(right);
  return !Number.isNaN(leftTime) && !Number.isNaN(rightTime) && leftTime < rightTime;
}

function mergeEpisodeItems<T extends { episodeNumber: number; watched: boolean }>(
  current: EpisodeProgressItem[],
  changes: T[],
) {
  const byEpisode = new Map(current.map((episode) => [episode.episodeNumber, episode]));
  changes.forEach((change) => {
    byEpisode.set(change.episodeNumber, {
      episodeNumber: change.episodeNumber,
      watched: change.watched,
    });
  });
  return Array.from(byEpisode.values()).sort((a, b) => a.episodeNumber - b.episodeNumber);
}

export function useNextAiredEpisode(
  mediaType: MediaType,
  tmdbId: number,
  enabled: boolean,
  mediaVariant: MediaVariant = 'main',
) {
  return useQuery<NextEpisodeInfo>({
    queryKey: nextEpisodeKey(mediaType, tmdbId, mediaVariant),
    queryFn: ({ signal }) => peekNextEpisode(mediaType, tmdbId, { signal }, mediaVariant),
    enabled,
    staleTime: 60_000,
  });
}

export function useMarkNextEpisode(mediaType: MediaType, tmdbId: number, mediaVariant: MediaVariant = 'main') {
  const qc = useQueryClient();
  const me = useMe();
  return useMutation({
    mutationFn: () => markNextEpisode(mediaType, tmdbId, mediaVariant),
    onSuccess: (data) => {
      if (data) {
        qc.invalidateQueries({
          queryKey: episodeProgressKey(mediaType, tmdbId, data.seasonNumber, mediaVariant),
        });
      }
      qc.invalidateQueries({ queryKey: libraryKey(mediaType, tmdbId, mediaVariant) });
      qc.invalidateQueries({ queryKey: nextEpisodeKey(mediaType, tmdbId, mediaVariant) });
      invalidateUserDerived(qc, me.data?.username ?? null);
    },
  });
}

export function useAiringSoon(enabled: boolean) {
  return useQuery<AiringSoonItem[]>({
    queryKey: ['airing-soon'],
    queryFn: ({ signal }) => listAiringSoon({ signal }),
    enabled,
    staleTime: 5 * 60_000,
  });
}

export function useUserLibrary(
  username: string | null | undefined,
  options: ListUserLibraryOptions = {},
) {
  return useQuery<LibraryEntryDetail[]>({
    queryKey: username
      ? userLibraryKey(username, options)
      : ['user-library', 'none', options.mediaType ?? null, options.status ?? null],
    queryFn: ({ signal }) => listUserLibrary(username as string, options, { signal }),
    enabled: Boolean(username),
    staleTime: 30_000,
  });
}

export function useUserLibraryCounts(
  username: string | null | undefined,
  mediaType: MediaType,
) {
  return useQuery<LibraryStatusCounts>({
    queryKey: username ? userLibraryCountsKey(username, mediaType) : ['user-library', 'none', mediaType, 'counts'],
    queryFn: ({ signal }) => getUserLibraryCounts(username as string, mediaType, { signal }),
    enabled: Boolean(username),
    staleTime: 30_000,
  });
}

export function useInfiniteUserLibraryStatus(
  username: string | null | undefined,
  options: Omit<ListUserLibraryPageOptions, 'page'>,
) {
  return useInfiniteQuery({
    queryKey: username
      ? userLibraryStatusPageKey(username, options)
      : ['user-library', 'none', options.mediaType, options.status, options.sort ?? 'default', options.direction ?? 'desc', 'page'],
    initialPageParam: 0,
    queryFn: ({ pageParam, signal }) =>
      listUserLibraryPage(
        username as string,
        { ...options, page: pageParam, size: options.size ?? USER_LIBRARY_PAGE_SIZE },
        { signal },
      ),
    enabled: Boolean(username),
    getNextPageParam: (lastPage) => (lastPage.last ? undefined : lastPage.page + 1),
    staleTime: 30_000,
  });
}

export function useLibraryItem(mediaType: MediaType | null, tmdbId: number | null, mediaVariant: MediaVariant = 'main') {
  const me = useMe();
  return useQuery<LibraryItem>({
    queryKey: ['library', mediaType, tmdbId, mediaVariant],
    queryFn: ({ signal }) => getLibraryItem(mediaType as MediaType, tmdbId as number, { signal }, mediaVariant),
    enabled: Boolean(me.data) && mediaType !== null && tmdbId !== null && Number.isFinite(tmdbId),
    staleTime: 30_000,
  });
}

export function useEpisodeProgress(
  mediaType: MediaType | null,
  tmdbId: number | null,
  season: number | null,
  mediaVariant: MediaVariant = 'main',
) {
  const me = useMe();
  return useQuery<EpisodeProgress>({
    queryKey: ['library-episodes', mediaType, tmdbId, season, mediaVariant],
    queryFn: ({ signal }) =>
      getEpisodeProgress(mediaType as MediaType, tmdbId as number, season as number, { signal }, mediaVariant),
    enabled:
      Boolean(me.data) &&
      mediaType !== null &&
      tmdbId !== null &&
      season !== null &&
      Number.isFinite(tmdbId),
    staleTime: 30_000,
  });
}

export function useUpsertLibraryItem(mediaType: MediaType, tmdbId: number, mediaVariant: MediaVariant = 'main') {
  const qc = useQueryClient();
  const me = useMe();
  const key = libraryKey(mediaType, tmdbId, mediaVariant);
  return useMutation({
    mutationFn: (input: LibraryItemInput) => upsertLibraryItem(mediaType, tmdbId, input, mediaVariant),
    onMutate: async (input) => {
      await qc.cancelQueries({ queryKey: key });
      const previous = qc.getQueryData<LibraryItem>(key);
      let status = input.status ?? previous?.status ?? null;
      if (input.status === undefined && input.score != null && mediaType === 'movie') {
        status = 'completed';
      }
      let startedAt = input.startedAt ?? previous?.startedAt ?? null;
      const completedAt =
        status === 'completed'
          ? input.completedAt ?? previous?.completedAt ?? null
          : null;
      if (status === 'completed' && completedAt && (!startedAt || isBeforeIso(completedAt, startedAt))) {
        startedAt = completedAt;
      }
      const next: LibraryItem = {
        mediaType,
        mediaVariant,
        tmdbId,
        status,
        favorite: previous?.favorite ?? false,
        score: input.score ?? previous?.score ?? null,
        startedAt,
        completedAt,
        rewatches: input.rewatches ?? previous?.rewatches ?? 0,
      };
      qc.setQueryData(key, next);
      return { previous };
    },
    onError: (_err, _vars, ctx) => {
      if (ctx?.previous) {
        qc.setQueryData(key, ctx.previous);
      }
    },
    onSuccess: (data) => {
      qc.setQueryData(key, data);
      qc.invalidateQueries({ queryKey: ['catalog', 'detail', mediaType, tmdbId] });
      invalidateUserDerived(qc, me.data?.username ?? null);
    },
  });
}

export function useRemoveLibraryItem(mediaType: MediaType, tmdbId: number, mediaVariant: MediaVariant = 'main') {
  const qc = useQueryClient();
  const me = useMe();
  const key = libraryKey(mediaType, tmdbId, mediaVariant);
  return useMutation({
    mutationFn: () => removeLibraryItem(mediaType, tmdbId, mediaVariant),
    onSuccess: () => {
      const previous = qc.getQueryData<LibraryItem>(key);
      if (previous) {
        qc.setQueryData<LibraryItem>(key, {
          mediaType,
          mediaVariant,
          tmdbId,
          status: null,
          favorite: false,
          score: null,
          startedAt: null,
          completedAt: null,
          rewatches: 0,
        });
      }
      qc.invalidateQueries({ queryKey: ['catalog', 'detail', mediaType, tmdbId] });
      qc.invalidateQueries({ queryKey: ['library-episodes', mediaType, tmdbId] });
      qc.invalidateQueries({ queryKey: ['library-season', mediaType, tmdbId] });
      qc.invalidateQueries({ queryKey: ['library-season-rewatch', mediaType, tmdbId] });
      qc.invalidateQueries({ queryKey: nextEpisodeKey(mediaType, tmdbId, mediaVariant) });
      invalidateUserDerived(qc, me.data?.username ?? null);
    },
  });
}

export function useToggleFavorite(mediaType: MediaType, tmdbId: number, mediaVariant: MediaVariant = 'main') {
  const qc = useQueryClient();
  const me = useMe();
  const key = libraryKey(mediaType, tmdbId, mediaVariant);
  return useMutation({
    mutationFn: () => toggleFavorite(mediaType, tmdbId, mediaVariant),
    onMutate: async () => {
      await qc.cancelQueries({ queryKey: key });
      const previous = qc.getQueryData<LibraryItem>(key);
      if (previous) {
        qc.setQueryData(key, { ...previous, favorite: !previous.favorite });
      }
      return { previous };
    },
    onError: (_err, _vars, ctx) => {
      if (ctx?.previous) {
        qc.setQueryData(key, ctx.previous);
      }
    },
    onSuccess: (data) => {
      const previous = qc.getQueryData<LibraryItem>(key);
      if (previous) {
        qc.setQueryData(key, { ...previous, favorite: data.favorite });
      }
      invalidateUserDerived(qc, me.data?.username ?? null);
    },
  });
}

export function useLogMovieRewatch(mediaType: MediaType, tmdbId: number) {
  const qc = useQueryClient();
  const me = useMe();
  const key = libraryKey(mediaType, tmdbId);
  return useMutation({
    mutationFn: () => logMovieRewatch(mediaType, tmdbId),
    onSuccess: (data) => {
      const previous = qc.getQueryData<LibraryItem>(key);
      if (previous) {
        qc.setQueryData(key, { ...previous, rewatches: data.rewatches });
      }
      invalidateUserDerived(qc, me.data?.username ?? null);
    },
  });
}

export function useSeasonEntry(
  mediaType: MediaType | null,
  tmdbId: number | null,
  seasonNumber: number | null,
  mediaVariant: MediaVariant = 'main',
) {
  const me = useMe();
  return useQuery<SeasonEntry>({
    queryKey: ['library-season', mediaType, tmdbId, seasonNumber, mediaVariant],
    queryFn: ({ signal }) =>
      getSeasonEntry(mediaType as MediaType, tmdbId as number, seasonNumber as number, { signal }, mediaVariant),
    enabled:
      Boolean(me.data) &&
      mediaType === 'tv' &&
      tmdbId !== null &&
      seasonNumber !== null &&
      Number.isFinite(tmdbId) &&
      Number.isFinite(seasonNumber),
    staleTime: 30_000,
  });
}

export function useSeasonRewatch(
  mediaType: MediaType | null,
  tmdbId: number | null,
  seasonNumber: number | null,
  mediaVariant: MediaVariant = 'main',
) {
  const me = useMe();
  return useQuery<RewatchProgress>({
    queryKey:
      mediaType !== null && tmdbId !== null && seasonNumber !== null
        ? seasonRewatchKey(mediaType, tmdbId, seasonNumber, mediaVariant)
        : ['library-season-rewatch', mediaType, tmdbId, seasonNumber, mediaVariant],
    queryFn: ({ signal }) =>
      getSeasonRewatch(mediaType as MediaType, tmdbId as number, seasonNumber as number, { signal }, mediaVariant),
    enabled:
      Boolean(me.data) &&
      mediaType === 'tv' &&
      tmdbId !== null &&
      seasonNumber !== null &&
      Number.isFinite(tmdbId) &&
      Number.isFinite(seasonNumber),
    staleTime: 30_000,
  });
}

export function useStartSeasonRewatch(mediaType: MediaType, tmdbId: number, seasonNumber: number, mediaVariant: MediaVariant = 'main') {
  const qc = useQueryClient();
  const me = useMe();
  const key = seasonRewatchKey(mediaType, tmdbId, seasonNumber, mediaVariant);
  return useMutation({
    mutationFn: () => startSeasonRewatch(mediaType, tmdbId, seasonNumber, mediaVariant),
    onSuccess: (data) => {
      qc.setQueryData(key, data);
      qc.invalidateQueries({ queryKey: libraryKey(mediaType, tmdbId, mediaVariant) });
      invalidateUserDerived(qc, me.data?.username ?? null);
    },
  });
}

export function useSetRewatchEpisodeWatched(mediaType: MediaType, tmdbId: number, season: number, mediaVariant: MediaVariant = 'main') {
  const qc = useQueryClient();
  const me = useMe();
  const key = seasonRewatchKey(mediaType, tmdbId, season, mediaVariant);
  const pendingRef = useRef<Map<number, boolean>>(new Map());
  const previousRef = useRef<RewatchProgress | undefined>(undefined);
  const callbackRef = useRef<BatchMutationOptions<RewatchEpisodeProgressBatchResult>[]>([]);
  const timerRef = useRef<number | null>(null);
  const [queuedCount, setQueuedCount] = useState(0);
  const mutation = useMutation({
    mutationFn: (changes: EpisodeProgressChange[]) =>
      setRewatchEpisodeWatchedBatch(mediaType, tmdbId, season, changes, mediaVariant),
    onError: (error) => {
      if (previousRef.current) {
        qc.setQueryData(key, previousRef.current);
      }
      callbackRef.current.forEach((options) => options.onError?.(error));
      callbackRef.current = [];
      previousRef.current = undefined;
    },
    onSuccess: (data) => {
      qc.setQueryData<RewatchProgress>(key, (previous) => {
        if (!previous) return previous;
        return {
          ...previous,
          status: data.passCompleted ? 'completed' : previous.status,
          seasonRewatches: data.seasonRewatches,
          showRewatches: data.showRewatches,
          episodes: mergeEpisodeItems(previous.episodes, data.accepted),
        };
      });
      callbackRef.current.forEach((options) => options.onSuccess?.(data));
      callbackRef.current = [];
      previousRef.current = undefined;
      qc.invalidateQueries({ queryKey: libraryKey(mediaType, tmdbId, mediaVariant) });
      qc.invalidateQueries({ queryKey: ['library-season', mediaType, tmdbId, season, mediaVariant] });
      invalidateUserDerived(qc, me.data?.username ?? null);
    },
  });

  useEffect(() => () => {
    if (timerRef.current !== null) {
      window.clearTimeout(timerRef.current);
    }
  }, []);

  const flush = () => {
    if (timerRef.current !== null) {
      window.clearTimeout(timerRef.current);
      timerRef.current = null;
    }
    const changes = Array.from(pendingRef.current.entries()).map(([episodeNumber, watched]) => ({
      episodeNumber,
      watched,
    }));
    pendingRef.current.clear();
    setQueuedCount(0);
    if (changes.length > 0) {
      mutation.mutate(changes);
    }
  };

  const mutate = (
    { episodeNumber, watched }: EpisodeProgressChange,
    options?: BatchMutationOptions<RewatchEpisodeProgressBatchResult>,
  ) => {
    void qc.cancelQueries({ queryKey: key });
    if (!previousRef.current) {
      previousRef.current = qc.getQueryData<RewatchProgress>(key);
    }
    const previous = qc.getQueryData<RewatchProgress>(key);
    if (previous) {
      qc.setQueryData(key, {
        ...previous,
        episodes: mergeEpisodeItems(previous.episodes, [{ episodeNumber, watched }]),
      });
    }
    if (options) {
      callbackRef.current.push(options);
    }
    pendingRef.current.set(episodeNumber, watched);
    setQueuedCount(pendingRef.current.size);
    if (options?.onSuccess || options?.onError) {
      flush();
      return;
    }
    if (timerRef.current !== null) {
      window.clearTimeout(timerRef.current);
    }
    timerRef.current = window.setTimeout(flush, EPISODE_BATCH_DELAY_MS);
  };

  return { ...mutation, mutate, isPending: mutation.isPending || queuedCount > 0 };
}

export function useUpsertSeasonEntry(mediaType: MediaType, tmdbId: number, seasonNumber: number, mediaVariant: MediaVariant = 'main') {
  const qc = useQueryClient();
  const me = useMe();
  const key = ['library-season', mediaType, tmdbId, seasonNumber, mediaVariant] as const;
  return useMutation({
    mutationFn: (input: SeasonEntryInput) =>
      upsertSeasonEntry(mediaType, tmdbId, seasonNumber, input, mediaVariant),
    onMutate: async (input) => {
      await qc.cancelQueries({ queryKey: key });
      const previous = qc.getQueryData<SeasonEntry>(key);
      const status = input.status ?? previous?.status ?? null;
      const isCompleted =
        status === 'completed'
          ? true
          : input.status
            ? false
            : previous?.isCompleted ?? false;
      let startedAt = input.startedAt ?? previous?.startedAt ?? null;
      const completedAt = isCompleted
        ? input.completedAt ?? previous?.completedAt ?? null
        : null;
      if (isCompleted && completedAt && (!startedAt || isBeforeIso(completedAt, startedAt))) {
        startedAt = completedAt;
      }
      const next: SeasonEntry = {
        mediaType,
        mediaVariant,
        tmdbId,
        seasonNumber,
        status,
        score: input.score ?? previous?.score ?? null,
        watchedEpisodeCount: previous?.watchedEpisodeCount ?? 0,
        totalEpisodeCount: previous?.totalEpisodeCount ?? null,
        isCompleted,
        startedAt,
        completedAt,
        rewatches: input.rewatches ?? previous?.rewatches ?? 0,
      };
      qc.setQueryData(key, next);
      // When the user marks the season completed, optimistically flip every
      // known episode to watched so the checklist updates instantly. The
      // server does the authoritative backfill; we revalidate below.
      if (input.status === 'completed') {
        const episodeKey = episodeProgressKey(mediaType, tmdbId, seasonNumber, mediaVariant);
        const currentProgress = qc.getQueryData<EpisodeProgress>(episodeKey);
        if (currentProgress) {
          qc.setQueryData<EpisodeProgress>(episodeKey, {
            ...currentProgress,
            episodes: currentProgress.episodes.map((e) => ({ ...e, watched: true })),
          });
        }
      }
      return { previous };
    },
    onError: (_err, _vars, ctx) => {
      if (ctx?.previous) {
        qc.setQueryData(key, ctx.previous);
      }
    },
    onSuccess: (data) => {
      qc.setQueryData(key, data);
      qc.invalidateQueries({ queryKey: episodeProgressKey(mediaType, tmdbId, seasonNumber, mediaVariant) });
      qc.invalidateQueries({ queryKey: libraryKey(mediaType, tmdbId, mediaVariant) });
      qc.invalidateQueries({ queryKey: ['catalog', 'detail', mediaType, tmdbId] });
      invalidateUserDerived(qc, me.data?.username ?? null);
    },
  });
}

export function useSetEpisodeWatched(mediaType: MediaType, tmdbId: number, season: number, mediaVariant: MediaVariant = 'main') {
  const qc = useQueryClient();
  const me = useMe();
  const key = episodeProgressKey(mediaType, tmdbId, season, mediaVariant);
  const pendingRef = useRef<Map<number, boolean>>(new Map());
  const previousRef = useRef<EpisodeProgress | undefined>(undefined);
  const callbackRef = useRef<BatchMutationOptions<EpisodeProgressBatchResult>[]>([]);
  const timerRef = useRef<number | null>(null);
  const [queuedCount, setQueuedCount] = useState(0);
  const mutation = useMutation({
    mutationFn: (changes: EpisodeProgressChange[]) =>
      setEpisodeWatchedBatch(mediaType, tmdbId, season, changes, mediaVariant),
    onError: (error) => {
      if (previousRef.current) {
        qc.setQueryData(key, previousRef.current);
      }
      callbackRef.current.forEach((options) => options.onError?.(error));
      callbackRef.current = [];
      previousRef.current = undefined;
    },
    onSuccess: (data) => {
      qc.setQueryData<EpisodeProgress>(key, {
        mediaType,
        mediaVariant,
        tmdbId,
        seasonNumber: season,
        episodes: mergeEpisodeItems(
          qc.getQueryData<EpisodeProgress>(key)?.episodes ?? [],
          data.accepted,
        ),
      });
      callbackRef.current.forEach((options) => options.onSuccess?.(data));
      callbackRef.current = [];
      previousRef.current = undefined;
      qc.invalidateQueries({ queryKey: libraryKey(mediaType, tmdbId, mediaVariant) });
      qc.invalidateQueries({ queryKey: ['library-season', mediaType, tmdbId, season, mediaVariant] });
      qc.invalidateQueries({ queryKey: nextEpisodeKey(mediaType, tmdbId, mediaVariant) });
      invalidateUserDerived(qc, me.data?.username ?? null);
    },
  });

  useEffect(() => () => {
    if (timerRef.current !== null) {
      window.clearTimeout(timerRef.current);
    }
  }, []);

  const flush = () => {
    if (timerRef.current !== null) {
      window.clearTimeout(timerRef.current);
      timerRef.current = null;
    }
    const changes = Array.from(pendingRef.current.entries()).map(([episodeNumber, watched]) => ({
      episodeNumber,
      watched,
    }));
    pendingRef.current.clear();
    setQueuedCount(0);
    if (changes.length > 0) {
      mutation.mutate(changes);
    }
  };

  const mutate = (
    { episodeNumber, watched }: EpisodeProgressChange,
    options?: BatchMutationOptions<EpisodeProgressBatchResult>,
  ) => {
    void qc.cancelQueries({ queryKey: key });
    if (!previousRef.current) {
      previousRef.current = qc.getQueryData<EpisodeProgress>(key);
    }
    const current = qc.getQueryData<EpisodeProgress>(key);
    qc.setQueryData<EpisodeProgress>(key, {
      mediaType,
      mediaVariant,
      tmdbId,
      seasonNumber: season,
      episodes: mergeEpisodeItems(current?.episodes ?? [], [{ episodeNumber, watched }]),
    });
    if (options) {
      callbackRef.current.push(options);
    }
    pendingRef.current.set(episodeNumber, watched);
    setQueuedCount(pendingRef.current.size);
    if (timerRef.current !== null) {
      window.clearTimeout(timerRef.current);
    }
    timerRef.current = window.setTimeout(flush, EPISODE_BATCH_DELAY_MS);
  };

  return { ...mutation, mutate, isPending: mutation.isPending || queuedCount > 0 };
}
