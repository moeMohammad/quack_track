import { useInfiniteQuery, useMutation, useQuery, useQueryClient, type QueryClient, type QueryKey } from '@tanstack/react-query';
import { useEffect, useRef, useState } from 'react';
import type { MediaType, MediaVariant } from '../types';
import { useMe } from '../auth/queryHooks';
import type {
  EpisodeProgressChange,
  EpisodeProgress,
  EpisodeProgressBatchResult,
  EpisodeProgressItem,
  FollowingStatusItem,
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

export const EMPTY_LIBRARY_ENTRIES: LibraryEntryDetail[] = [];
import {
  getEpisodeProgress,
  getFollowingStatuses,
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
    Boolean(options.inProgress),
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
  if (username) {
    const normalized = username.toLowerCase();
    qc.invalidateQueries({ queryKey: ['user-library', normalized] });
    qc.invalidateQueries({ queryKey: ['user-profile', normalized] });
  } else {
    qc.invalidateQueries({ queryKey: ['user-library'] });
  }
  qc.invalidateQueries({ queryKey: ['feed'] });
  // Rebuilding this list is slow on the server, so wait for the next Home visit.
  qc.invalidateQueries({ queryKey: ['airing-soon'], refetchType: 'none' });
}

function invalidateShowProgress(qc: QueryClient, mediaType: MediaType, tmdbId: number, mediaVariant: MediaVariant) {
  qc.invalidateQueries({ queryKey: ['library-episodes', mediaType, tmdbId] });
  qc.invalidateQueries({ queryKey: ['library-season', mediaType, tmdbId] });
  qc.invalidateQueries({ queryKey: nextEpisodeKey(mediaType, tmdbId, mediaVariant) });
}

function rollBackQuery(qc: QueryClient, queryKey: QueryKey, previous: unknown) {
  if (previous === undefined) {
    void qc.resetQueries({ queryKey, exact: true });
  } else {
    qc.setQueryData(queryKey, previous);
  }
}

function nextEpisodeKey(mediaType: MediaType, tmdbId: number, mediaVariant: MediaVariant = 'main') {
  return ['library-next-episode', mediaType, tmdbId, mediaVariant] as const;
}

const EPISODE_BATCH_DELAY_MS = 600;

// Queued episode toggles travel with the season/title they were clicked on:
// the debounce can outlive a season switch (or a navigation to another show),
// and flushing against the hook's current parameters would post the changes
// to the wrong endpoint and roll back the wrong cache entry.
type EpisodeBatchTarget = {
  mediaType: MediaType;
  tmdbId: number;
  season: number;
  mediaVariant: MediaVariant;
};

type EpisodeBatchCallbacks<TResult> = {
  onSuccess: (data: TResult) => void;
  onError: (error: Error) => void;
};

type PendingEpisodeBatch<TProgress, TResult> = EpisodeBatchTarget & {
  changes: Map<number, boolean>;
  previous: TProgress | undefined;
  callbacks: Array<EpisodeBatchCallbacks<TResult>>;
};

type EpisodeBatchConfig<TProgress, TResult> = {
  keyFor: (mediaType: MediaType, tmdbId: number, season: number, mediaVariant: MediaVariant) => QueryKey;
  send: (
    mediaType: MediaType,
    tmdbId: number,
    season: number,
    changes: EpisodeProgressChange[],
    mediaVariant: MediaVariant,
  ) => Promise<TResult>;
  mergeResult?: (current: TProgress, data: TResult) => TProgress;
  changesNextEpisode: boolean;
};

function sameBatchTarget(pending: EpisodeBatchTarget, target: EpisodeBatchTarget) {
  return (
    pending.mediaType === target.mediaType &&
    pending.tmdbId === target.tmdbId &&
    pending.season === target.season &&
    pending.mediaVariant === target.mediaVariant
  );
}

function isBeforeIso(left: string | null | undefined, right: string | null | undefined) {
  if (!left || !right) return false;
  const leftTime = Date.parse(left);
  const rightTime = Date.parse(right);
  return !Number.isNaN(leftTime) && !Number.isNaN(rightTime) && leftTime < rightTime;
}

function mergeEpisodes<T extends { episodes: EpisodeProgressItem[] }>(progress: T, changes: EpisodeProgressChange[]): T {
  const byEpisode = new Map(progress.episodes.map((episode) => [episode.episodeNumber, episode]));
  changes.forEach(({ episodeNumber, watched }) => {
    byEpisode.set(episodeNumber, { episodeNumber, watched });
  });
  return {
    ...progress,
    episodes: Array.from(byEpisode.values()).sort((a, b) => a.episodeNumber - b.episodeNumber),
  };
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
    queryKey: userLibraryKey(username ?? '', options),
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
    queryKey: userLibraryStatusPageKey(username ?? '', options),
    initialPageParam: 0,
    queryFn: ({ pageParam, signal }) =>
      listUserLibraryPage(
        username as string,
        { ...options, page: pageParam },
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

export function useFollowingStatuses(
  mediaType: MediaType | null,
  tmdbId: number | null,
  mediaVariant: MediaVariant = 'main',
) {
  const me = useMe();
  return useQuery<FollowingStatusItem[]>({
    queryKey: ['library-following', mediaType, tmdbId, mediaVariant],
    queryFn: ({ signal }) => getFollowingStatuses(mediaType as MediaType, tmdbId as number, { signal }, mediaVariant),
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
    onError: (_err, _vars, ctx) => rollBackQuery(qc, key, ctx?.previous),
    onSuccess: (data, variables) => {
      qc.setQueryData(key, data);
      if (variables.score !== undefined) {
        qc.invalidateQueries({ queryKey: ['catalog', 'detail', mediaType, tmdbId] });
      }
      if (variables.status === 'completed' && mediaType === 'tv') {
        invalidateShowProgress(qc, mediaType, tmdbId, mediaVariant);
      }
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
      invalidateShowProgress(qc, mediaType, tmdbId, mediaVariant);
      qc.invalidateQueries({ queryKey: ['library-season-rewatch', mediaType, tmdbId] });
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
    onError: (_err, _vars, ctx) => rollBackQuery(qc, key, ctx?.previous),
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
    queryKey: ['library-season-rewatch', mediaType, tmdbId, seasonNumber, mediaVariant],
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

function useEpisodeBatch<
  TProgress extends { episodes: EpisodeProgressItem[] },
  TResult extends { accepted: EpisodeProgressChange[]; rejectedEpisodeNumbers: number[] },
>(
  config: EpisodeBatchConfig<TProgress, TResult>,
  target: EpisodeBatchTarget,
) {
  const qc = useQueryClient();
  const me = useMe();
  const batchKey = (batch: EpisodeBatchTarget) =>
    config.keyFor(batch.mediaType, batch.tmdbId, batch.season, batch.mediaVariant);
  const pendingRef = useRef<PendingEpisodeBatch<TProgress, TResult> | null>(null);
  const timerRef = useRef<number | null>(null);
  const [queuedCount, setQueuedCount] = useState(0);
  const mutation = useMutation({
    mutationFn: (batch: PendingEpisodeBatch<TProgress, TResult>) => {
      const changes = Array.from(batch.changes, ([episodeNumber, watched]) => ({ episodeNumber, watched }));
      return config.send(batch.mediaType, batch.tmdbId, batch.season, changes, batch.mediaVariant);
    },
    onError: (error, batch) => {
      rollBackQuery(qc, batchKey(batch), batch.previous);
      batch.callbacks.forEach(({ onError }) => onError(error));
    },
    onSuccess: (data, batch) => {
      const key = batchKey(batch);
      const current = qc.getQueryData<TProgress>(key);
      if (current) {
        const rejected = data.rejectedEpisodeNumbers.map((episodeNumber) => ({ episodeNumber, watched: false }));
        const merged = mergeEpisodes(current, [...data.accepted, ...rejected]);
        qc.setQueryData<TProgress>(key, config.mergeResult?.(merged, data) ?? merged);
      } else {
        qc.invalidateQueries({ queryKey: key });
      }
      batch.callbacks.forEach(({ onSuccess }) => onSuccess(data));
      qc.invalidateQueries({ queryKey: libraryKey(batch.mediaType, batch.tmdbId, batch.mediaVariant) });
      qc.invalidateQueries({ queryKey: ['library-season', batch.mediaType, batch.tmdbId, batch.season, batch.mediaVariant] });
      if (config.changesNextEpisode) {
        qc.invalidateQueries({ queryKey: nextEpisodeKey(batch.mediaType, batch.tmdbId, batch.mediaVariant) });
      }
      invalidateUserDerived(qc, me.data?.username ?? null);
    },
  });

  const flush = () => {
    if (timerRef.current !== null) {
      window.clearTimeout(timerRef.current);
      timerRef.current = null;
    }
    const pending = pendingRef.current;
    pendingRef.current = null;
    setQueuedCount(0);
    if (pending) {
      mutation.mutate(pending);
    }
  };

  const flushRef = useRef(flush);
  useEffect(() => {
    flushRef.current = flush;
  });

  // Flush instead of dropping queued toggles when the page unmounts.
  useEffect(() => () => flushRef.current(), []);

  const mutate = (change: EpisodeProgressChange, callbacks?: EpisodeBatchCallbacks<TResult>) => {
    const key = batchKey(target);
    void qc.cancelQueries({ queryKey: key });
    if (pendingRef.current && !sameBatchTarget(pendingRef.current, target)) {
      flush();
    }
    if (!pendingRef.current) {
      pendingRef.current = {
        ...target,
        changes: new Map(),
        previous: qc.getQueryData<TProgress>(key),
        callbacks: [],
      };
    }
    qc.setQueryData<TProgress>(key, (current) => current && mergeEpisodes(current, [change]));
    pendingRef.current.changes.set(change.episodeNumber, change.watched);
    setQueuedCount(pendingRef.current.changes.size);
    if (callbacks) {
      pendingRef.current.callbacks.push(callbacks);
      flush();
      return;
    }
    if (timerRef.current !== null) {
      window.clearTimeout(timerRef.current);
    }
    timerRef.current = window.setTimeout(flush, EPISODE_BATCH_DELAY_MS);
  };

  const lastSaveWasHere = mutation.variables !== undefined && sameBatchTarget(mutation.variables, target);
  return {
    mutate,
    isPending: mutation.isPending || queuedCount > 0,
    error: lastSaveWasHere ? mutation.error : null,
    rejectedEpisodeNumbers: lastSaveWasHere ? mutation.data?.rejectedEpisodeNumbers ?? [] : [],
  };
}

const rewatchEpisodeBatch: EpisodeBatchConfig<RewatchProgress, RewatchEpisodeProgressBatchResult> = {
  keyFor: seasonRewatchKey,
  send: setRewatchEpisodeWatchedBatch,
  mergeResult: (current, data) => ({
    ...current,
    status: data.passCompleted ? 'completed' : current.status,
    seasonRewatches: data.seasonRewatches,
  }),
  changesNextEpisode: false,
};

export function useSetRewatchEpisodeWatched(mediaType: MediaType, tmdbId: number, season: number, mediaVariant: MediaVariant = 'main') {
  return useEpisodeBatch(rewatchEpisodeBatch, { mediaType, tmdbId, season, mediaVariant });
}

export function useUpsertSeasonEntry(mediaType: MediaType, tmdbId: number, seasonNumber: number, mediaVariant: MediaVariant = 'main') {
  const qc = useQueryClient();
  const me = useMe();
  const key = ['library-season', mediaType, tmdbId, seasonNumber, mediaVariant] as const;
  const episodeKey = episodeProgressKey(mediaType, tmdbId, seasonNumber, mediaVariant);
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
      const previousProgress = qc.getQueryData<EpisodeProgress>(episodeKey);
      if (input.status === 'completed' && previousProgress) {
        qc.setQueryData<EpisodeProgress>(episodeKey, {
          ...previousProgress,
          episodes: previousProgress.episodes.map((e) => ({ ...e, watched: true })),
        });
      }
      return { previous, previousProgress };
    },
    onError: (_err, variables, ctx) => {
      rollBackQuery(qc, key, ctx?.previous);
      if (variables.status === 'completed') {
        rollBackQuery(qc, episodeKey, ctx?.previousProgress);
      }
    },
    onSuccess: (data, variables) => {
      qc.setQueryData(key, data);
      qc.invalidateQueries({ queryKey: episodeKey });
      qc.invalidateQueries({ queryKey: nextEpisodeKey(mediaType, tmdbId, mediaVariant) });
      qc.invalidateQueries({ queryKey: libraryKey(mediaType, tmdbId, mediaVariant) });
      if (variables.score !== undefined) {
        qc.invalidateQueries({ queryKey: ['catalog', 'detail', mediaType, tmdbId] });
      }
      invalidateUserDerived(qc, me.data?.username ?? null);
    },
  });
}

const watchedEpisodeBatch: EpisodeBatchConfig<EpisodeProgress, EpisodeProgressBatchResult> = {
  keyFor: episodeProgressKey,
  send: setEpisodeWatchedBatch,
  changesNextEpisode: true,
};

export function useSetEpisodeWatched(mediaType: MediaType, tmdbId: number, season: number, mediaVariant: MediaVariant = 'main') {
  return useEpisodeBatch(watchedEpisodeBatch, { mediaType, tmdbId, season, mediaVariant });
}
