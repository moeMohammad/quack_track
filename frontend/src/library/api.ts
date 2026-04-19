import type { MediaType } from '../types';

const API_BASE_URL = (import.meta.env.VITE_API_BASE_URL || '').replace(/\/$/, '');

export type LibraryStatus = 'watching' | 'completed' | 'planning' | 'paused' | 'dropped';

export interface LibraryItem {
  mediaType: MediaType;
  tmdbId: number;
  status: LibraryStatus | null;
  favorite: boolean;
  score: number | null;
  startedAt: string | null;
  rewatches: number;
}

export interface LibraryItemInput {
  status?: LibraryStatus | null;
  score?: number | null;
  startedAt?: string | null;
  rewatches?: number;
}

export interface FavoriteResult {
  mediaType: MediaType;
  tmdbId: number;
  favorite: boolean;
}

export interface EpisodeProgressItem {
  episodeNumber: number;
  watched: boolean;
}

export interface EpisodeProgress {
  mediaType: MediaType;
  tmdbId: number;
  seasonNumber: number;
  episodes: EpisodeProgressItem[];
}

export interface EpisodeProgressEntry {
  mediaType: MediaType;
  tmdbId: number;
  seasonNumber: number;
  episodeNumber: number;
  watched: boolean;
}

export interface SeasonEntry {
  mediaType: MediaType;
  tmdbId: number;
  seasonNumber: number;
  status: LibraryStatus | null;
  score: number | null;
  watchedEpisodeCount: number;
  totalEpisodeCount: number | null;
  isCompleted: boolean;
  startedAt: string | null;
  rewatches: number;
}

export interface SeasonEntryInput {
  status?: LibraryStatus | null;
  score?: number | null;
  rewatches?: number;
}

async function parseError(response: Response): Promise<string> {
  try {
    const payload = (await response.json()) as { message?: string };
    return payload.message || response.statusText || 'Request failed';
  } catch {
    return response.statusText || 'Request failed';
  }
}

async function apiFetch<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await fetch(`${API_BASE_URL}${path}`, {
    credentials: 'include',
    headers: {
      Accept: 'application/json',
      ...(init?.body ? { 'Content-Type': 'application/json' } : {}),
    },
    ...init,
  });

  if (!response.ok) {
    throw new Error(await parseError(response));
  }

  if (response.status === 204) {
    return undefined as T;
  }

  return (await response.json()) as T;
}

export function getLibraryItem(mediaType: MediaType, tmdbId: number) {
  return apiFetch<LibraryItem>(`/api/library/${mediaType}/${tmdbId}`);
}

export function upsertLibraryItem(mediaType: MediaType, tmdbId: number, input: LibraryItemInput) {
  return apiFetch<LibraryItem>(`/api/library/${mediaType}/${tmdbId}`, {
    method: 'PUT',
    body: JSON.stringify(input),
  });
}

export function removeLibraryItem(mediaType: MediaType, tmdbId: number) {
  return apiFetch<void>(`/api/library/${mediaType}/${tmdbId}`, { method: 'DELETE' });
}

export function toggleFavorite(mediaType: MediaType, tmdbId: number) {
  return apiFetch<FavoriteResult>(`/api/library/${mediaType}/${tmdbId}/favorite`, { method: 'POST' });
}

export function getEpisodeProgress(mediaType: MediaType, tmdbId: number, season: number) {
  return apiFetch<EpisodeProgress>(`/api/library/${mediaType}/${tmdbId}/episodes?season=${season}`);
}

export function setEpisodeWatched(
  mediaType: MediaType,
  tmdbId: number,
  seasonNumber: number,
  episodeNumber: number,
  watched: boolean,
) {
  return apiFetch<EpisodeProgressEntry>(
    `/api/library/${mediaType}/${tmdbId}/episodes/${seasonNumber}/${episodeNumber}`,
    {
      method: 'PUT',
      body: JSON.stringify({ watched }),
    },
  );
}

export function getSeasonEntry(mediaType: MediaType, tmdbId: number, seasonNumber: number) {
  return apiFetch<SeasonEntry>(`/api/library/${mediaType}/${tmdbId}/seasons/${seasonNumber}`);
}

export function upsertSeasonEntry(
  mediaType: MediaType,
  tmdbId: number,
  seasonNumber: number,
  input: SeasonEntryInput,
) {
  return apiFetch<SeasonEntry>(`/api/library/${mediaType}/${tmdbId}/seasons/${seasonNumber}`, {
    method: 'PUT',
    body: JSON.stringify(input),
  });
}
