import { QueryClient } from '@tanstack/react-query';
import { vi, type Mock } from 'vitest';

export function requestUrl(input: RequestInfo | URL) {
  return new URL(input instanceof Request ? input.url : input, 'http://localhost');
}

export function jsonResponse(data: unknown, status = 200) {
  return Response.json(data, { status });
}

export function emptyResponse() {
  return new Response(null, { status: 204 });
}

/** Answers one route with an error until the returned function is called. */
export function failRequests(fetchMock: Mock<typeof fetch>, pathname: string, method = 'GET', status = 500) {
  const respond = fetchMock.getMockImplementation()!;
  fetchMock.mockImplementation(async (input, init) =>
    requestUrl(input).pathname === pathname && (init?.method ?? 'GET') === method
      ? jsonResponse({ message: 'Server is busy' }, status)
      : respond(input, init),
  );
  return () => {
    fetchMock.mockImplementation(respond);
  };
}

export function createMatchMedia(matches: boolean) {
  return (query: string): MediaQueryList => ({
    matches,
    media: query,
    onchange: null,
    addListener: vi.fn(),
    removeListener: vi.fn(),
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
    dispatchEvent: vi.fn(),
  });
}

export function createTestQueryClient() {
  return new QueryClient({
    defaultOptions: {
      queries: { retry: false },
      mutations: { retry: false },
    },
  });
}

export function showLibraryEntry(overrides: Record<string, unknown> = {}) {
  return {
    mediaType: 'tv',
    tmdbId: 202,
    title: 'Northwind',
    releaseYear: 2026,
    posterPath: '/northwind.jpg',
    backdropPath: null,
    rating10: null,
    status: 'watching',
    favorite: false,
    score: null,
    startedAt: '2026-01-04T10:15:30Z',
    completedAt: null,
    lastInteractedAt: '2026-04-27T12:00:00Z',
    watchedEpisodeCount: 3,
    rewatches: 0,
    activeRewatch: null,
    genres: [],
    seasons: [],
    ...overrides,
  };
}

export function movieLibraryEntry(overrides: Record<string, unknown> = {}) {
  return {
    mediaType: 'movie',
    tmdbId: 101,
    title: 'The Quiet Hour',
    releaseYear: 2024,
    posterPath: '/quiet.jpg',
    backdropPath: null,
    rating10: null,
    status: 'completed',
    favorite: false,
    score: 8,
    startedAt: '2026-01-18T22:05:00Z',
    completedAt: '2026-01-18T22:05:00Z',
    lastInteractedAt: '2026-01-18T22:05:00Z',
    watchedEpisodeCount: 0,
    rewatches: 0,
    activeRewatch: null,
    genres: [],
    seasons: [],
    ...overrides,
  };
}
