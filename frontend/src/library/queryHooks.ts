import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import type { MediaType } from '../types';
import { useMe } from '../auth/queryHooks';
import type {
  EpisodeProgress,
  EpisodeProgressItem,
  LibraryItem,
  LibraryItemInput,
  SeasonEntry,
  SeasonEntryInput,
} from './api';
import {
  getEpisodeProgress,
  getLibraryItem,
  getSeasonEntry,
  setEpisodeWatched,
  toggleFavorite,
  upsertLibraryItem,
  upsertSeasonEntry,
} from './api';

function libraryKey(mediaType: MediaType, tmdbId: number) {
  return ['library', mediaType, tmdbId] as const;
}

function episodeProgressKey(mediaType: MediaType, tmdbId: number, season: number) {
  return ['library-episodes', mediaType, tmdbId, season] as const;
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
    },
  });
}

export function useToggleFavorite(mediaType: MediaType, tmdbId: number) {
  const qc = useQueryClient();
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

export function useUpsertSeasonEntry(mediaType: MediaType, tmdbId: number, seasonNumber: number) {
  const qc = useQueryClient();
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
      return { previous };
    },
    onError: (_err, _vars, ctx) => {
      if (ctx?.previous) {
        qc.setQueryData(key, ctx.previous);
      }
    },
    onSuccess: (data) => {
      qc.setQueryData(key, data);
    },
  });
}

export function useSetEpisodeWatched(mediaType: MediaType, tmdbId: number, season: number) {
  const qc = useQueryClient();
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
  });
}
