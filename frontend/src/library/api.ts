import { apiFetch } from '../api/client';
import type { MediaType, MediaVariant, PagedResponse } from '../types';

export type LibraryStatus = 'watching' | 'completed' | 'planning' | 'paused' | 'dropped';
export type ProfileLibrarySortField = 'default' | 'release' | 'watched' | 'rating';
export type SortDirection = 'asc' | 'desc';

export interface LibraryStatusCounts {
  all: number;
  watching: number;
  completed: number;
  planning: number;
  paused: number;
  dropped: number;
}

export interface LibraryItem {
  mediaType: MediaType;
  mediaVariant?: MediaVariant;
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
  completedAt?: string | null;
  rewatches?: number;
}

export interface FavoriteResult {
  mediaType: MediaType;
  mediaVariant?: MediaVariant;
  tmdbId: number;
  favorite: boolean;
}

export interface FollowingStatusItem {
  userId: string;
  username: string;
  avatarUrl: string | null;
  status: LibraryStatus;
}

export interface EpisodeProgressItem {
  episodeNumber: number;
  watched: boolean;
}

export interface EpisodeProgress {
  mediaType: MediaType;
  mediaVariant?: MediaVariant;
  tmdbId: number;
  seasonNumber: number;
  episodes: EpisodeProgressItem[];
}

export interface EpisodeProgressEntry {
  mediaType: MediaType;
  mediaVariant?: MediaVariant;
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
  mediaVariant?: MediaVariant;
  tmdbId: number;
  seasonNumber: number;
  accepted: EpisodeProgressEntry[];
  rejectedEpisodeNumbers: number[];
  seasonCompleted: boolean;
  activitySummary: string | null;
}

export interface RewatchPassResult {
  mediaType: MediaType;
  mediaVariant?: MediaVariant;
  parentTitle?: string | null;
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
  mediaVariant?: MediaVariant;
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
  mediaVariant?: MediaVariant;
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
  mediaVariant?: MediaVariant;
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
  mediaVariant?: MediaVariant;
  tmdbId: number;
  seasonNumber: number;
  status: LibraryStatus | null;
  score: number | null;
  watchedEpisodeCount: number;
  totalEpisodeCount: number | null;
  isCompleted: boolean;
  startedAt: string | null;
  completedAt: string | null;
  rewatches: number;
}

export interface SeasonEntryInput {
  status?: LibraryStatus | null;
  score?: number | null;
  rewatches?: number;
  startedAt?: string | null;
  completedAt?: string | null;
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
  mediaVariant?: MediaVariant;
  parentTitle?: string | null;
  tmdbId: number;
  title: string;
  releaseYear: number | null;
  releaseDate?: string | null;
  seasonCount?: number | null;
  airedSeasonCount?: number | null;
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
  hasUnwatchedAiredEpisode?: boolean | null;
  genres: string[];
}

export interface ListUserLibraryOptions {
  mediaType?: MediaType;
  status?: LibraryStatus;
  inProgress?: boolean;
}

export interface ListUserLibraryPageOptions {
  mediaType: MediaType;
  status: LibraryStatus;
  page?: number;
  size?: number;
  sort?: ProfileLibrarySortField;
  direction?: SortDirection;
}

function appendVariant(path: string, mediaVariant: MediaVariant = 'main') {
  if (mediaVariant !== 'specials') return path;
  return `${path}${path.includes('?') ? '&' : '?'}variant=specials`;
}

export function getLibraryItem(mediaType: MediaType, tmdbId: number, init?: RequestInit, mediaVariant: MediaVariant = 'main') {
  return apiFetch<LibraryItem>(appendVariant(`/api/library/${mediaType}/${tmdbId}`, mediaVariant), init);
}

export function getFollowingStatuses(
  mediaType: MediaType,
  tmdbId: number,
  init?: RequestInit,
  mediaVariant: MediaVariant = 'main',
) {
  return apiFetch<FollowingStatusItem[]>(
    appendVariant(`/api/library/${mediaType}/${tmdbId}/following`, mediaVariant),
    init,
  );
}

export function upsertLibraryItem(mediaType: MediaType, tmdbId: number, input: LibraryItemInput, mediaVariant: MediaVariant = 'main') {
  return apiFetch<LibraryItem>(appendVariant(`/api/library/${mediaType}/${tmdbId}`, mediaVariant), {
    method: 'PUT',
    body: JSON.stringify(input),
  });
}

export function removeLibraryItem(mediaType: MediaType, tmdbId: number, mediaVariant: MediaVariant = 'main') {
  return apiFetch<void>(appendVariant(`/api/library/${mediaType}/${tmdbId}`, mediaVariant), { method: 'DELETE' });
}

export function toggleFavorite(mediaType: MediaType, tmdbId: number, mediaVariant: MediaVariant = 'main') {
  return apiFetch<FavoriteResult>(appendVariant(`/api/library/${mediaType}/${tmdbId}/favorite`, mediaVariant), { method: 'POST' });
}

export function logMovieRewatch(mediaType: MediaType, tmdbId: number) {
  return apiFetch<RewatchPassResult>(`/api/library/${mediaType}/${tmdbId}/rewatches`, { method: 'POST' });
}

export function markNextEpisode(mediaType: MediaType, tmdbId: number, mediaVariant: MediaVariant = 'main') {
  return apiFetch<EpisodeProgressEntry | null>(
    appendVariant(`/api/library/${mediaType}/${tmdbId}/mark-next-episode`, mediaVariant),
    { method: 'POST' },
  );
}

export interface NextEpisodeInfo {
  canAdvance: boolean;
  nextEpisode: { seasonNumber: number; episodeNumber: number } | null;
  lastWatched: { seasonNumber: number; episodeNumber: number } | null;
}

export function peekNextEpisode(mediaType: MediaType, tmdbId: number, init?: RequestInit, mediaVariant: MediaVariant = 'main') {
  return apiFetch<NextEpisodeInfo>(
    appendVariant(`/api/library/${mediaType}/${tmdbId}/next-episode`, mediaVariant),
    init,
  );
}

export interface AiringSoonItem {
  mediaType: MediaType;
  mediaVariant?: MediaVariant;
  parentTitle?: string | null;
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

export function getEpisodeProgress(mediaType: MediaType, tmdbId: number, season: number, init?: RequestInit, mediaVariant: MediaVariant = 'main') {
  return apiFetch<EpisodeProgress>(appendVariant(`/api/library/${mediaType}/${tmdbId}/episodes?season=${season}`, mediaVariant), init);
}

export function setEpisodeWatched(
  mediaType: MediaType,
  tmdbId: number,
  seasonNumber: number,
  episodeNumber: number,
  watched: boolean,
  mediaVariant: MediaVariant = 'main',
) {
  return apiFetch<EpisodeProgressEntry>(
    appendVariant(`/api/library/${mediaType}/${tmdbId}/episodes/${seasonNumber}/${episodeNumber}`, mediaVariant),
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
  mediaVariant: MediaVariant = 'main',
) {
  return apiFetch<EpisodeProgressBatchResult>(
    appendVariant(`/api/library/${mediaType}/${tmdbId}/episodes/${seasonNumber}`, mediaVariant),
    {
      method: 'PUT',
      body: JSON.stringify({ changes }),
    },
  );
}

export function getSeasonEntry(mediaType: MediaType, tmdbId: number, seasonNumber: number, init?: RequestInit, mediaVariant: MediaVariant = 'main') {
  return apiFetch<SeasonEntry>(appendVariant(`/api/library/${mediaType}/${tmdbId}/seasons/${seasonNumber}`, mediaVariant), init);
}

export function getSeasonRewatch(mediaType: MediaType, tmdbId: number, seasonNumber: number, init?: RequestInit, mediaVariant: MediaVariant = 'main') {
  return apiFetch<RewatchProgress>(appendVariant(`/api/library/${mediaType}/${tmdbId}/seasons/${seasonNumber}/rewatch`, mediaVariant), init);
}

export function startSeasonRewatch(mediaType: MediaType, tmdbId: number, seasonNumber: number, mediaVariant: MediaVariant = 'main') {
  return apiFetch<RewatchProgress>(
    appendVariant(`/api/library/${mediaType}/${tmdbId}/seasons/${seasonNumber}/rewatch/start`, mediaVariant),
    { method: 'POST' },
  );
}

export function setRewatchEpisodeWatched(
  mediaType: MediaType,
  tmdbId: number,
  seasonNumber: number,
  episodeNumber: number,
  watched: boolean,
  mediaVariant: MediaVariant = 'main',
) {
  return apiFetch<RewatchEpisodeProgressEntry>(
    appendVariant(`/api/library/${mediaType}/${tmdbId}/seasons/${seasonNumber}/rewatch/episodes/${episodeNumber}`, mediaVariant),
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
  mediaVariant: MediaVariant = 'main',
) {
  return apiFetch<RewatchEpisodeProgressBatchResult>(
    appendVariant(`/api/library/${mediaType}/${tmdbId}/seasons/${seasonNumber}/rewatch/episodes`, mediaVariant),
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
  if (options.inProgress) params.set('inProgress', 'true');
  const query = params.toString();
  const suffix = query ? `?${query}` : '';
  return apiFetch<LibraryEntryDetail[]>(
    `/api/users/${encodeURIComponent(username)}/library${suffix}`,
    init,
  );
}

export function getUserLibraryCounts(username: string, mediaType: MediaType, init?: RequestInit) {
  const params = new URLSearchParams();
  params.set('mediaType', mediaType);
  return apiFetch<LibraryStatusCounts>(
    `/api/users/${encodeURIComponent(username)}/library/counts?${params.toString()}`,
    init,
  );
}

export function listUserLibraryPage(
  username: string,
  options: ListUserLibraryPageOptions,
  init?: RequestInit,
) {
  const params = new URLSearchParams();
  params.set('mediaType', options.mediaType);
  params.set('status', options.status);
  params.set('page', String(options.page ?? 0));
  params.set('size', String(options.size ?? 50));
  params.set('sort', options.sort ?? 'default');
  params.set('direction', options.direction ?? 'desc');
  return apiFetch<PagedResponse<LibraryEntryDetail>>(
    `/api/users/${encodeURIComponent(username)}/library/page?${params.toString()}`,
    init,
  );
}

export function upsertSeasonEntry(
  mediaType: MediaType,
  tmdbId: number,
  seasonNumber: number,
  input: SeasonEntryInput,
  mediaVariant: MediaVariant = 'main',
) {
  return apiFetch<SeasonEntry>(appendVariant(`/api/library/${mediaType}/${tmdbId}/seasons/${seasonNumber}`, mediaVariant), {
    method: 'PUT',
    body: JSON.stringify(input),
  });
}
