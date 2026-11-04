import { ApiError, apiFetch } from '../api/client';
import type { ImportItem } from './parsers';

// These match the backend's limits. A batch is small enough to finish quickly,
// which is what lets the browser show progress and stop partway.
const MAX_BATCH_ITEMS = 25;
const MAX_BATCH_EPISODES = 3000;
const MAX_ATTEMPTS = 3;
const DEFAULT_RETRY_SECONDS = 5;

export type ImportOutcome = 'imported' | 'exists' | 'unmatched' | 'failed';

export interface ImportResult {
  outcome: ImportOutcome;
  title: string | null;
}

export interface ImportProgress {
  done: number;
  total: number;
  counts: Record<ImportOutcome, number>;
  unmatched: string[];
}

export function buildImportBatches(items: ImportItem[]): ImportItem[][] {
  const batches: ImportItem[][] = [];
  let batch: ImportItem[] = [];
  let episodes = 0;

  for (const item of items.flatMap(splitLongShow)) {
    const count = item.episodes?.length ?? 0;
    if (batch.length === MAX_BATCH_ITEMS || episodes + count > MAX_BATCH_EPISODES) {
      batches.push(batch);
      batch = [];
      episodes = 0;
    }
    batch.push(item);
    episodes += count;
  }
  if (batch.length > 0) batches.push(batch);
  return batches;
}

/** Later parts land on the entry the first part created, so nothing is lost. */
function splitLongShow(item: ImportItem): ImportItem[] {
  const episodes = item.episodes ?? [];
  if (episodes.length <= MAX_BATCH_EPISODES) return [item];
  const parts: ImportItem[] = [];
  for (let start = 0; start < episodes.length; start += MAX_BATCH_EPISODES) {
    parts.push({ ...item, episodes: episodes.slice(start, start + MAX_BATCH_EPISODES) });
  }
  return parts;
}

export async function runImport(
  items: ImportItem[],
  onProgress: (progress: ImportProgress) => void,
  signal: AbortSignal,
): Promise<ImportProgress> {
  const batches = buildImportBatches(items);
  const progress: ImportProgress = {
    done: 0,
    total: batches.reduce((sum, batch) => sum + batch.length, 0),
    counts: { imported: 0, exists: 0, unmatched: 0, failed: 0 },
    unmatched: [],
  };
  onProgress(progress);

  for (const batch of batches) {
    const results = await sendBatch(batch, signal);
    results.forEach((result, index) => {
      progress.counts[result.outcome] += 1;
      if (result.outcome === 'unmatched') {
        progress.unmatched.push(result.title ?? batch[index].imdbId ?? 'Unknown title');
      }
    });
    progress.done += batch.length;
    onProgress({ ...progress });
  }
  return progress;
}

async function sendBatch(items: ImportItem[], signal: AbortSignal): Promise<ImportResult[]> {
  for (let attempt = 1; ; attempt += 1) {
    try {
      const response = await apiFetch<{ results: ImportResult[] }>('/api/library/import', {
        method: 'POST',
        body: JSON.stringify({ items }),
        signal,
      });
      return response.results;
    } catch (error) {
      if (signal.aborted) throw error;
      // Waiting out the rate limit is expected on long imports, so it doesn't
      // use up an attempt.
      if (error instanceof ApiError && error.status === 429) {
        await wait((error.retryAfter ?? DEFAULT_RETRY_SECONDS) * 1000, signal);
        attempt -= 1;
        continue;
      }
      if (attempt >= MAX_ATTEMPTS) throw error;
      await wait(attempt * 1000, signal);
    }
  }
}

function wait(milliseconds: number, signal: AbortSignal): Promise<void> {
  return new Promise((resolve, reject) => {
    const timer = setTimeout(resolve, milliseconds);
    signal.addEventListener(
      'abort',
      () => {
        clearTimeout(timer);
        reject(new DOMException('Import canceled', 'AbortError'));
      },
      { once: true },
    );
  });
}
