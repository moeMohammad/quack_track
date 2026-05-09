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
  completedAt: string | null;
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

export interface EpisodeProgressChange {
  episodeNumber: number;
  watched: boolean;
}

export interface EpisodeProgressBatchResult {
  mediaType: MediaType;
  tmdbId: number;
  seasonNumber: number;
  accepted: EpisodeProgressEntry[];
  rejectedEpisodeNumbers: number[];
  seasonCompleted: boolean;
  activitySummary: string | null;
}

export interface RewatchPassResult {
  mediaType: MediaType;
  tmdbId: number;
  scope: 'movie' | 'season';
  seasonNumber: number | null;
  status: 'active' | 'completed';
  startedAt: string | null;
  completedAt: string | null;
  rewatches: number;
  showRewatches: number;
}

export interface RewatchProgress {
  mediaType: MediaType;
  tmdbId: number;
  seasonNumber: number;
  status: 'active' | 'completed' | null;
  startedAt: string | null;
  completedAt: string | null;
  seasonRewatches: number;
  showRewatches: number;
  episodes: EpisodeProgressItem[];
}

export interface RewatchEpisodeProgressEntry {
  mediaType: MediaType;
  tmdbId: number;
  seasonNumber: number;
  episodeNumber: number;
  watched: boolean;
  passCompleted: boolean;
  seasonRewatches: number;
  showRewatches: number;
}

export interface RewatchEpisodeProgressBatchResult {
  mediaType: MediaType;
  tmdbId: number;
  seasonNumber: number;
  accepted: RewatchEpisodeProgressEntry[];
  rejectedEpisodeNumbers: number[];
  passCompleted: boolean;
  seasonRewatches: number;
  showRewatches: number;
  activitySummary: string | null;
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

export interface LibrarySeasonSummary {
  seasonNumber: number;
  status: LibraryStatus | null;
  score: number | null;
  completed: boolean;
  watchedEpisodeCount: number;
  totalEpisodeCount: number | null;
  startedAt: string | null;
  completedAt: string | null;
  rewatches: number;
}

export interface LibraryEntryDetail {
  mediaType: MediaType;
  tmdbId: number;
  title: string;
  releaseYear: number | null;
  posterPath: string | null;
  backdropPath: string | null;
  rating10: number | null;
  status: LibraryStatus | null;
  favorite: boolean;
  score: number | null;
  startedAt: string | null;
  completedAt: string | null;
  lastInteractedAt: string | null;
  seasons: LibrarySeasonSummary[];
  watchedEpisodeCount: number;
  rewatches: number;
  activeRewatch: {
    seasonNumber: number;
    nextEpisodeNumber: number | null;
    watchedEpisodeCount: number;
    totalEpisodeCount: number | null;
    startedAt: string | null;
  } | null;
  genres: string[];
}

export interface ListUserLibraryOptions {
  mediaType?: MediaType;
  status?: LibraryStatus;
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
    ...init,
    headers: {
      Accept: 'application/json',
      ...(init?.body ? { 'Content-Type': 'application/json' } : {}),
      ...(init?.headers ?? {}),
    },
  });

  if (!response.ok) {
    throw new Error(await parseError(response));
  }

  if (response.status === 204) {
    return undefined as T;
  }

  return (await response.json()) as T;
}

export function getLibraryItem(mediaType: MediaType, tmdbId: number, init?: RequestInit) {
  return apiFetch<LibraryItem>(`/api/library/${mediaType}/${tmdbId}`, init);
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

export function logMovieRewatch(mediaType: MediaType, tmdbId: number) {
  return apiFetch<RewatchPassResult>(`/api/library/${mediaType}/${tmdbId}/rewatches`, { method: 'POST' });
}

export function markNextEpisode(mediaType: MediaType, tmdbId: number) {
  return apiFetch<EpisodeProgressEntry | null>(
    `/api/library/${mediaType}/${tmdbId}/mark-next-episode`,
    { method: 'POST' },
  );
}

export interface NextEpisodeInfo {
  canAdvance: boolean;
  lastWatched: { seasonNumber: number; episodeNumber: number } | null;
}

export function peekNextEpisode(mediaType: MediaType, tmdbId: number, init?: RequestInit) {
  return apiFetch<NextEpisodeInfo>(
    `/api/library/${mediaType}/${tmdbId}/next-episode`,
    init,
  );
}

export interface AiringSoonItem {
  mediaType: MediaType;
  tmdbId: number;
  title: string;
  posterPath: string | null;
  seasonNumber: number;
  episodeNumber: number;
  airDate: string | null;
}

export function listAiringSoon(init?: RequestInit) {
  return apiFetch<AiringSoonItem[]>(`/api/library/airing-soon`, init);
}

export function getEpisodeProgress(mediaType: MediaType, tmdbId: number, season: number, init?: RequestInit) {
  return apiFetch<EpisodeProgress>(`/api/library/${mediaType}/${tmdbId}/episodes?season=${season}`, init);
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

export function setEpisodeWatchedBatch(
  mediaType: MediaType,
  tmdbId: number,
  seasonNumber: number,
  changes: EpisodeProgressChange[],
) {
  return apiFetch<EpisodeProgressBatchResult>(
    `/api/library/${mediaType}/${tmdbId}/episodes/${seasonNumber}`,
    {
      method: 'PUT',
      body: JSON.stringify({ changes }),
    },
  );
}

export function getSeasonEntry(mediaType: MediaType, tmdbId: number, seasonNumber: number, init?: RequestInit) {
  return apiFetch<SeasonEntry>(`/api/library/${mediaType}/${tmdbId}/seasons/${seasonNumber}`, init);
}

export function getSeasonRewatch(mediaType: MediaType, tmdbId: number, seasonNumber: number, init?: RequestInit) {
  return apiFetch<RewatchProgress>(`/api/library/${mediaType}/${tmdbId}/seasons/${seasonNumber}/rewatch`, init);
}

export function startSeasonRewatch(mediaType: MediaType, tmdbId: number, seasonNumber: number) {
  return apiFetch<RewatchProgress>(
    `/api/library/${mediaType}/${tmdbId}/seasons/${seasonNumber}/rewatch/start`,
    { method: 'POST' },
  );
}

export function setRewatchEpisodeWatched(
  mediaType: MediaType,
  tmdbId: number,
  seasonNumber: number,
  episodeNumber: number,
  watched: boolean,
) {
  return apiFetch<RewatchEpisodeProgressEntry>(
    `/api/library/${mediaType}/${tmdbId}/seasons/${seasonNumber}/rewatch/episodes/${episodeNumber}`,
    {
      method: 'PUT',
      body: JSON.stringify({ watched }),
    },
  );
}

export function setRewatchEpisodeWatchedBatch(
  mediaType: MediaType,
  tmdbId: number,
  seasonNumber: number,
  changes: EpisodeProgressChange[],
) {
  return apiFetch<RewatchEpisodeProgressBatchResult>(
    `/api/library/${mediaType}/${tmdbId}/seasons/${seasonNumber}/rewatch/episodes`,
    {
      method: 'PUT',
      body: JSON.stringify({ changes }),
    },
  );
}

export function listUserLibrary(username: string, options: ListUserLibraryOptions = {}, init?: RequestInit) {
  const params = new URLSearchParams();
  if (options.mediaType) params.set('mediaType', options.mediaType);
  if (options.status) params.set('status', options.status);
  const query = params.toString();
  const suffix = query ? `?${query}` : '';
  return apiFetch<LibraryEntryDetail[]>(
    `/api/users/${encodeURIComponent(username)}/library${suffix}`,
    init,
  );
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
