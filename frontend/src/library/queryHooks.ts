import { useMutation, useQuery, useQueryClient, type QueryClient } from '@tanstack/react-query';
import type { MediaType } from '../types';
import { useMe } from '../auth/queryHooks';
import type {
  EpisodeProgress,
  EpisodeProgressItem,
  LibraryEntryDetail,
  LibraryItem,
  LibraryItemInput,
  ListUserLibraryOptions,
  RewatchProgress,
  SeasonEntry,
  SeasonEntryInput,
} from './api';
import {
  getEpisodeProgress,
  getLibraryItem,
  getSeasonRewatch,
  getSeasonEntry,
  listAiringSoon,
  listUserLibrary,
  logMovieRewatch,
  markNextEpisode,
  peekNextEpisode,
  removeLibraryItem,
  setRewatchEpisodeWatched,
  setEpisodeWatched,
  startSeasonRewatch,
  toggleFavorite,
  upsertLibraryItem,
  upsertSeasonEntry,
} from './api';
import type { AiringSoonItem, NextEpisodeInfo } from './api';

function libraryKey(mediaType: MediaType, tmdbId: number) {
  return ['library', mediaType, tmdbId] as const;
}

function episodeProgressKey(mediaType: MediaType, tmdbId: number, season: number) {
  return ['library-episodes', mediaType, tmdbId, season] as const;
}

function seasonRewatchKey(mediaType: MediaType, tmdbId: number, season: number) {
  return ['library-season-rewatch', mediaType, tmdbId, season] as const;
}

function userLibraryKey(username: string, options: ListUserLibraryOptions) {
  return [
    'user-library',
    username.toLowerCase(),
    options.mediaType ?? null,
    options.status ?? null,
  ] as const;
}

function invalidateUserDerived(qc: QueryClient, username: string | null | undefined) {
  qc.invalidateQueries({ queryKey: ['user-library'] });
  qc.invalidateQueries({ queryKey: ['feed'] });
  if (username) {
    qc.invalidateQueries({ queryKey: ['user-profile', username.toLowerCase()] });
  }
}

function nextEpisodeKey(mediaType: MediaType, tmdbId: number) {
  return ['library-next-episode', mediaType, tmdbId] as const;
}

export function useNextAiredEpisode(
  mediaType: MediaType,
  tmdbId: number,
  enabled: boolean,
) {
  return useQuery<NextEpisodeInfo>({
    queryKey: nextEpisodeKey(mediaType, tmdbId),
    queryFn: () => peekNextEpisode(mediaType, tmdbId),
    enabled,
    staleTime: 60_000,
  });
}

export function useMarkNextEpisode(mediaType: MediaType, tmdbId: number) {
  const qc = useQueryClient();
  const me = useMe();
  return useMutation({
    mutationFn: () => markNextEpisode(mediaType, tmdbId),
    onSuccess: (data) => {
      if (data) {
        qc.invalidateQueries({
          queryKey: episodeProgressKey(mediaType, tmdbId, data.seasonNumber),
        });
      }
      qc.invalidateQueries({ queryKey: libraryKey(mediaType, tmdbId) });
      qc.invalidateQueries({ queryKey: nextEpisodeKey(mediaType, tmdbId) });
      invalidateUserDerived(qc, me.data?.username ?? null);
    },
  });
}

export function useAiringSoon(enabled: boolean) {
  return useQuery<AiringSoonItem[]>({
    queryKey: ['airing-soon'],
    queryFn: listAiringSoon,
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
    queryFn: () => listUserLibrary(username as string, options),
    enabled: Boolean(username),
    staleTime: 30_000,
  });
}

export function useLibraryItem(mediaType: MediaType | null, tmdbId: number | null) {
  const me = useMe();
  return useQuery<LibraryItem>({
    queryKey: ['library', mediaType, tmdbId],
    queryFn: () => getLibraryItem(mediaType as MediaType, tmdbId as number),
    enabled: Boolean(me.data) && mediaType !== null && tmdbId !== null && Number.isFinite(tmdbId),
    staleTime: 30_000,
  });
}

export function useEpisodeProgress(
  mediaType: MediaType | null,
  tmdbId: number | null,
  season: number | null,
) {
  const me = useMe();
  return useQuery<EpisodeProgress>({
    queryKey: ['library-episodes', mediaType, tmdbId, season],
    queryFn: () => getEpisodeProgress(mediaType as MediaType, tmdbId as number, season as number),
    enabled:
      Boolean(me.data) &&
      mediaType !== null &&
      tmdbId !== null &&
      season !== null &&
      Number.isFinite(tmdbId),
    staleTime: 30_000,
  });
}

export function useUpsertLibraryItem(mediaType: MediaType, tmdbId: number) {
  const qc = useQueryClient();
  const me = useMe();
  const key = libraryKey(mediaType, tmdbId);
  return useMutation({
    mutationFn: (input: LibraryItemInput) => upsertLibraryItem(mediaType, tmdbId, input),
    onMutate: async (input) => {
      await qc.cancelQueries({ queryKey: key });
      const previous = qc.getQueryData<LibraryItem>(key);
      const next: LibraryItem = {
        mediaType,
        tmdbId,
        status: input.status ?? previous?.status ?? null,
        favorite: previous?.favorite ?? false,
        score: input.score ?? previous?.score ?? null,
        startedAt: input.startedAt ?? previous?.startedAt ?? null,
        completedAt:
          input.status && input.status !== 'completed'
            ? null
            : previous?.completedAt ?? null,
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

export function useRemoveLibraryItem(mediaType: MediaType, tmdbId: number) {
  const qc = useQueryClient();
  const me = useMe();
  const key = libraryKey(mediaType, tmdbId);
  return useMutation({
    mutationFn: () => removeLibraryItem(mediaType, tmdbId),
    onSuccess: () => {
      const previous = qc.getQueryData<LibraryItem>(key);
      if (previous) {
        qc.setQueryData<LibraryItem>(key, {
          mediaType,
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
      invalidateUserDerived(qc, me.data?.username ?? null);
    },
  });
}

export function useToggleFavorite(mediaType: MediaType, tmdbId: number) {
  const qc = useQueryClient();
  const me = useMe();
  const key = libraryKey(mediaType, tmdbId);
  return useMutation({
    mutationFn: () => toggleFavorite(mediaType, tmdbId),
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
) {
  const me = useMe();
  return useQuery<SeasonEntry>({
    queryKey: ['library-season', mediaType, tmdbId, seasonNumber],
    queryFn: () =>
      getSeasonEntry(mediaType as MediaType, tmdbId as number, seasonNumber as number),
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
) {
  const me = useMe();
  return useQuery<RewatchProgress>({
    queryKey:
      mediaType !== null && tmdbId !== null && seasonNumber !== null
        ? seasonRewatchKey(mediaType, tmdbId, seasonNumber)
        : ['library-season-rewatch', mediaType, tmdbId, seasonNumber],
    queryFn: () =>
      getSeasonRewatch(mediaType as MediaType, tmdbId as number, seasonNumber as number),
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

export function useStartSeasonRewatch(mediaType: MediaType, tmdbId: number, seasonNumber: number) {
  const qc = useQueryClient();
  const me = useMe();
  const key = seasonRewatchKey(mediaType, tmdbId, seasonNumber);
  return useMutation({
    mutationFn: () => startSeasonRewatch(mediaType, tmdbId, seasonNumber),
    onSuccess: (data) => {
      qc.setQueryData(key, data);
      qc.invalidateQueries({ queryKey: libraryKey(mediaType, tmdbId) });
      invalidateUserDerived(qc, me.data?.username ?? null);
    },
  });
}

export function useSetRewatchEpisodeWatched(mediaType: MediaType, tmdbId: number, season: number) {
  const qc = useQueryClient();
  const me = useMe();
  const key = seasonRewatchKey(mediaType, tmdbId, season);
  return useMutation({
    mutationFn: ({ episodeNumber, watched }: { episodeNumber: number; watched: boolean }) =>
      setRewatchEpisodeWatched(mediaType, tmdbId, season, episodeNumber, watched),
    onMutate: async ({ episodeNumber, watched }) => {
      await qc.cancelQueries({ queryKey: key });
      const previous = qc.getQueryData<RewatchProgress>(key);
      if (previous) {
        const episodes = [...previous.episodes];
        const idx = episodes.findIndex((e) => e.episodeNumber === episodeNumber);
        if (idx >= 0) {
          episodes[idx] = { episodeNumber, watched };
        } else {
          episodes.push({ episodeNumber, watched });
        }
        qc.setQueryData(key, { ...previous, episodes });
      }
      return { previous };
    },
    onError: (_err, _vars, ctx) => {
      if (ctx?.previous) {
        qc.setQueryData(key, ctx.previous);
      }
    },
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: key });
      qc.invalidateQueries({ queryKey: libraryKey(mediaType, tmdbId) });
      qc.invalidateQueries({ queryKey: ['library-season', mediaType, tmdbId, season] });
      invalidateUserDerived(qc, me.data?.username ?? null);
    },
  });
}

export function useUpsertSeasonEntry(mediaType: MediaType, tmdbId: number, seasonNumber: number) {
  const qc = useQueryClient();
  const me = useMe();
  const key = ['library-season', mediaType, tmdbId, seasonNumber] as const;
  return useMutation({
    mutationFn: (input: SeasonEntryInput) =>
      upsertSeasonEntry(mediaType, tmdbId, seasonNumber, input),
    onMutate: async (input) => {
      await qc.cancelQueries({ queryKey: key });
      const previous = qc.getQueryData<SeasonEntry>(key);
      const next: SeasonEntry = {
        mediaType,
        tmdbId,
        seasonNumber,
        status: input.status ?? previous?.status ?? null,
        score: input.score ?? previous?.score ?? null,
        watchedEpisodeCount: previous?.watchedEpisodeCount ?? 0,
        totalEpisodeCount: previous?.totalEpisodeCount ?? null,
        isCompleted: previous?.isCompleted ?? false,
        startedAt: previous?.startedAt ?? null,
        rewatches: input.rewatches ?? previous?.rewatches ?? 0,
      };
      qc.setQueryData(key, next);
      // When the user marks the season completed, optimistically flip every
      // known episode to watched so the checklist updates instantly. The
      // server does the authoritative backfill; we revalidate below.
      if (input.status === 'completed') {
        const episodeKey = episodeProgressKey(mediaType, tmdbId, seasonNumber);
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
      qc.invalidateQueries({ queryKey: episodeProgressKey(mediaType, tmdbId, seasonNumber) });
      qc.invalidateQueries({ queryKey: libraryKey(mediaType, tmdbId) });
      qc.invalidateQueries({ queryKey: ['catalog', 'detail', mediaType, tmdbId] });
      invalidateUserDerived(qc, me.data?.username ?? null);
    },
  });
}

export function useSetEpisodeWatched(mediaType: MediaType, tmdbId: number, season: number) {
  const qc = useQueryClient();
  const me = useMe();
  const key = episodeProgressKey(mediaType, tmdbId, season);
  return useMutation({
    mutationFn: ({ episodeNumber, watched }: { episodeNumber: number; watched: boolean }) =>
      setEpisodeWatched(mediaType, tmdbId, season, episodeNumber, watched),
    onMutate: async ({ episodeNumber, watched }) => {
      await qc.cancelQueries({ queryKey: key });
      const previous = qc.getQueryData<EpisodeProgress>(key);
      const episodes: EpisodeProgressItem[] = previous?.episodes ? [...previous.episodes] : [];
      const idx = episodes.findIndex((e) => e.episodeNumber === episodeNumber);
      if (idx >= 0) {
        episodes[idx] = { episodeNumber, watched };
      } else {
        episodes.push({ episodeNumber, watched });
      }
      qc.setQueryData<EpisodeProgress>(key, {
        mediaType,
        tmdbId,
        seasonNumber: season,
        episodes,
      });
      return { previous };
    },
    onError: (_err, _vars, ctx) => {
      if (ctx?.previous) {
        qc.setQueryData(key, ctx.previous);
      }
    },
    onSuccess: () => {
      // Episode marks can flip the show-level status (planning→watching),
      // the season-level status, and the next-aired peek — invalidate all
      // of them so the UI updates without a manual refresh.
      qc.invalidateQueries({ queryKey: libraryKey(mediaType, tmdbId) });
      qc.invalidateQueries({ queryKey: ['library-season', mediaType, tmdbId, season] });
      qc.invalidateQueries({ queryKey: nextEpisodeKey(mediaType, tmdbId) });
      invalidateUserDerived(qc, me.data?.username ?? null);
    },
  });
}
