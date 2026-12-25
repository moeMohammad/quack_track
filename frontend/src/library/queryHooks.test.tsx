import { QueryClientProvider, type QueryClient } from '@tanstack/react-query';
import { act, renderHook, waitFor } from '@testing-library/react';
import type { ReactNode } from 'react';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { createTestQueryClient, jsonResponse } from '../testUtils';
import {
  useEpisodeProgress,
  useSetEpisodeWatched,
  useUpsertLibraryItem,
  useUpsertSeasonEntry,
} from './queryHooks';

const fetchMock = vi.fn<typeof fetch>();
const EPISODES_KEY = ['library-episodes', 'tv', 202, 1, 'main'];
const NEXT_EPISODE_KEY = ['library-next-episode', 'tv', 202, 'main'];

let queryClient: QueryClient;

beforeEach(() => {
  vi.stubGlobal('fetch', fetchMock);
  queryClient = createTestQueryClient();
  queryClient.setQueryData(['auth', 'me'], { id: 'user-1', username: 'duckfan' });
});

afterEach(() => {
  fetchMock.mockReset();
  vi.unstubAllGlobals();
});

function render<T>(hook: () => T) {
  return renderHook(hook, {
    wrapper: ({ children }: { children: ReactNode }) => (
      <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
    ),
  });
}

function progress(watched: Record<number, boolean>) {
  return {
    mediaType: 'tv',
    tmdbId: 202,
    seasonNumber: 1,
    episodes: Object.entries(watched).map(([episodeNumber, value]) => ({
      episodeNumber: Number(episodeNumber),
      watched: value,
    })),
  };
}

function isStale(queryKey: unknown[]) {
  return queryClient.getQueryState(queryKey)?.isInvalidated;
}

test('completing a show refreshes its episodes, seasons, next episode and Airing soon', async () => {
  const seasonKey = ['library-season', 'tv', 202, 1, 'main'];
  const keys = [EPISODES_KEY, seasonKey, NEXT_EPISODE_KEY, ['airing-soon']];
  keys.forEach((key) => queryClient.setQueryData(key, {}));
  fetchMock.mockImplementation(async () => jsonResponse({ mediaType: 'tv', tmdbId: 202, status: 'completed' }));
  const { result } = render(() => useUpsertLibraryItem('tv', 202));

  await act(() => result.current.mutateAsync({ status: 'completed' }));

  expect(keys.map(isStale)).toEqual([true, true, true, true]);
});

test('a failed library update leaves nothing cached when nothing was cached before', async () => {
  fetchMock.mockImplementation(async () => jsonResponse({ message: 'Nope' }, 500));
  const { result } = render(() => useUpsertLibraryItem('movie', 101));

  await act(() => result.current.mutateAsync({ status: 'completed' }).catch(() => {}));

  expect(queryClient.getQueryData(['library', 'movie', 101, 'main'])).toBeUndefined();
});

test('completing a season refreshes the next episode', async () => {
  queryClient.setQueryData(NEXT_EPISODE_KEY, {});
  fetchMock.mockImplementation(async () => jsonResponse({ status: 'completed' }));
  const { result } = render(() => useUpsertSeasonEntry('tv', 202, 1));

  await act(() => result.current.mutateAsync({ status: 'completed' }));

  expect(isStale(NEXT_EPISODE_KEY)).toBe(true);
});

test('a failed season completion restores the episode checklist', async () => {
  const before = progress({ 1: true, 2: false });
  queryClient.setQueryData(EPISODES_KEY, before);
  fetchMock.mockImplementation(async () => jsonResponse({ message: 'Nope' }, 500));
  const { result } = render(() => useUpsertSeasonEntry('tv', 202, 1));

  await act(() => result.current.mutateAsync({ status: 'completed' }).catch(() => {}));

  expect(queryClient.getQueryData(EPISODES_KEY)).toEqual(before);
});

test('unticks and reports episodes the server rejects', async () => {
  queryClient.setQueryData(EPISODES_KEY, progress({ 1: true }));
  fetchMock.mockImplementation(async () => jsonResponse({ accepted: [], rejectedEpisodeNumbers: [2] }));
  const { result } = render(() => useSetEpisodeWatched('tv', 202, 1));

  act(() => result.current.mutate({ episodeNumber: 2, watched: true }));
  expect(queryClient.getQueryData(EPISODES_KEY)).toEqual(progress({ 1: true, 2: true }));

  await waitFor(() => expect(result.current.rejectedEpisodeNumbers).toEqual([2]), { timeout: 2000 });
  expect(queryClient.getQueryData(EPISODES_KEY)).toEqual(progress({ 1: true, 2: false }));
});

test('ticking an episode before progress has loaded keeps the other watched episodes', async () => {
  let saved = false;
  fetchMock.mockImplementation(async (_input, init) => {
    if (init?.method === 'PUT') {
      saved = true;
      return jsonResponse({ accepted: [{ episodeNumber: 3, watched: true }], rejectedEpisodeNumbers: [] });
    }
    if (!saved) {
      return new Promise<Response>(() => {});
    }
    return jsonResponse(progress({ 1: true, 2: true, 3: true }));
  });
  const { result } = render(() => ({
    progress: useEpisodeProgress('tv', 202, 1),
    save: useSetEpisodeWatched('tv', 202, 1),
  }));

  act(() => result.current.save.mutate({ episodeNumber: 3, watched: true }));

  await waitFor(() => expect(result.current.progress.data).toEqual(progress({ 1: true, 2: true, 3: true })), {
    timeout: 2000,
  });
});

test('reports an episode save error only for the season it failed on', async () => {
  queryClient.setQueryData(EPISODES_KEY, progress({ 1: false }));
  fetchMock.mockImplementation(async () => jsonResponse({ message: 'Nope' }, 500));
  let season = 1;
  const { result, rerender } = render(() => useSetEpisodeWatched('tv', 202, season));

  act(() => result.current.mutate({ episodeNumber: 1, watched: true }));
  await waitFor(() => expect(result.current.error?.message).toBe('Nope'), { timeout: 2000 });

  season = 2;
  rerender();
  expect(result.current.error).toBeNull();
});
