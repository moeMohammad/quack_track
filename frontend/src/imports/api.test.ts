import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import { clearCsrfTokenForTests } from '../api/client';
import { buildImportBatches, runImport } from './api';
import type { ImportItem } from './parsers';

const movie = (id: number): ImportItem => ({ mediaType: 'movie', tmdbId: id, status: 'completed' });
const episodes = (count: number) => Array.from({ length: count }, (_, index) => ({ season: 1, episode: index + 1 }));
const fetchMock = vi.fn<typeof fetch>();

function jsonResponse(body: unknown, status = 200, headers: Record<string, string> = {}) {
  return new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json', ...headers } });
}

function importCalls() {
  return fetchMock.mock.calls.filter(([input]) => String(input).includes('/api/library/import'));
}

describe('buildImportBatches', () => {
  test('caps batches by item count', () => {
    const batches = buildImportBatches(Array.from({ length: 60 }, (_, index) => movie(index)));

    expect(batches.map((batch) => batch.length)).toEqual([25, 25, 10]);
  });

  test('caps batches by episode count', () => {
    const show: ImportItem = { mediaType: 'tv', tmdbId: 1, status: 'watching', episodes: episodes(2000) };

    const batches = buildImportBatches([show, { ...show, tmdbId: 2 }]);

    expect(batches).toHaveLength(2);
  });

  test('splits one very long show without losing episodes', () => {
    const batches = buildImportBatches([{ mediaType: 'tv', tmdbId: 1, status: 'watching', episodes: episodes(7000) }]);

    expect(batches).toHaveLength(3);
    expect(batches.flat().flatMap((item) => item.episodes ?? [])).toHaveLength(7000);
  });

  test('returns nothing for an empty import', () => {
    expect(buildImportBatches([])).toEqual([]);
  });
});

describe('runImport', () => {
  beforeEach(() => {
    vi.stubGlobal('fetch', fetchMock);
    clearCsrfTokenForTests();
    fetchMock.mockImplementation(async (input) => {
      if (String(input).includes('/api/auth/csrf')) {
        return jsonResponse({ headerName: 'X-XSRF-TOKEN', token: 'csrf' });
      }
      return jsonResponse({ results: [{ outcome: 'imported', title: 'A' }] });
    });
  });

  afterEach(() => {
    fetchMock.mockReset();
    vi.useRealTimers();
  });

  test('adds up outcomes and reports progress', async () => {
    fetchMock.mockImplementation(async (input) => {
      if (String(input).includes('/api/auth/csrf')) {
        return jsonResponse({ headerName: 'X-XSRF-TOKEN', token: 'csrf' });
      }
      return jsonResponse({
        results: [
          { outcome: 'imported', title: 'A' },
          { outcome: 'exists', title: 'B' },
          { outcome: 'unmatched', title: 'C' },
          { outcome: 'failed', title: 'D' },
        ],
      });
    });
    const onProgress = vi.fn();

    const result = await runImport([movie(1), movie(2), movie(3), movie(4)], onProgress, new AbortController().signal);

    expect(result.counts).toEqual({ imported: 1, exists: 1, unmatched: 1, failed: 1 });
    expect(result.unmatched).toEqual(['C']);
    expect(onProgress).toHaveBeenLastCalledWith(expect.objectContaining({ done: 4, total: 4 }));
  });

  test('names unmatched items by IMDb ID when there is no title', async () => {
    fetchMock.mockImplementation(async (input) => {
      if (String(input).includes('/api/auth/csrf')) {
        return jsonResponse({ headerName: 'X-XSRF-TOKEN', token: 'csrf' });
      }
      return jsonResponse({ results: [{ outcome: 'unmatched', title: null }] });
    });

    const result = await runImport([{ imdbId: 'tt123', status: 'completed' }], vi.fn(), new AbortController().signal);

    expect(result.unmatched).toEqual(['tt123']);
  });

  test('waits out the rate limit and retries the same batch', async () => {
    vi.useFakeTimers();
    let imports = 0;
    fetchMock.mockImplementation(async (input) => {
      if (String(input).includes('/api/auth/csrf')) {
        return jsonResponse({ headerName: 'X-XSRF-TOKEN', token: 'csrf' });
      }
      imports += 1;
      if (imports === 1) {
        return jsonResponse({ message: 'Too many requests' }, 429, { 'Retry-After': '7' });
      }
      return jsonResponse({ results: [{ outcome: 'imported', title: 'A' }] });
    });

    const run = runImport([movie(1)], vi.fn(), new AbortController().signal);
    await vi.advanceTimersByTimeAsync(6000);
    expect(imports).toBe(1);
    await vi.advanceTimersByTimeAsync(2000);

    await expect(run).resolves.toMatchObject({ counts: { imported: 1 } });
    expect(imports).toBe(2);
  });

  test('gives up after repeated server errors', async () => {
    vi.useFakeTimers();
    fetchMock.mockImplementation(async (input) => {
      if (String(input).includes('/api/auth/csrf')) {
        return jsonResponse({ headerName: 'X-XSRF-TOKEN', token: 'csrf' });
      }
      return jsonResponse({ message: 'Unexpected server error' }, 500);
    });

    const run = runImport([movie(1)], vi.fn(), new AbortController().signal);
    const failure = expect(run).rejects.toThrow('Unexpected server error');
    await vi.advanceTimersByTimeAsync(5000);

    await failure;
    expect(importCalls()).toHaveLength(3);
  });

  test('stops sending when canceled', async () => {
    const controller = new AbortController();
    const onProgress = vi.fn((progress: { done: number }) => {
      if (progress.done > 0) controller.abort();
    });
    fetchMock.mockImplementation(async (input, init) => {
      if (String(input).includes('/api/auth/csrf')) {
        return jsonResponse({ headerName: 'X-XSRF-TOKEN', token: 'csrf' });
      }
      init?.signal?.throwIfAborted();
      return jsonResponse({ results: Array.from({ length: 25 }, () => ({ outcome: 'imported', title: 'A' })) });
    });

    await expect(runImport(Array.from({ length: 60 }, (_, index) => movie(index)), onProgress, controller.signal)).rejects.toBeDefined();

    expect(importCalls().length).toBeLessThanOrEqual(2);
  });
});
