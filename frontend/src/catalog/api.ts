import type {
  EpisodeDetail,
  MediaDetail,
  MediaSummary,
  MediaType,
  PagedResponse,
  PersonDetail,
  SearchResult,
  SeasonEpisode,
} from '../types';

interface DiscoverParams {
  type: MediaType;
  sort?: string;
  genre?: number;
  year?: number;
  page?: number;
}

interface TrendingParams {
  type?: MediaType | 'all';
  window?: 'day' | 'week';
  page?: number;
}

const API_BASE_URL = (import.meta.env.VITE_API_BASE_URL || '').replace(/\/$/, '');

function buildQuery(params: Record<string, string | number | undefined>) {
  const searchParams = new URLSearchParams();

  Object.entries(params).forEach(([key, value]) => {
    if (value !== undefined && value !== '') {
      searchParams.set(key, String(value));
    }
  });

  const query = searchParams.toString();
  return query ? `?${query}` : '';
}

async function apiFetch<T>(
  path: string,
  params?: Record<string, string | number | undefined>,
  init?: RequestInit,
): Promise<T> {
  const response = await fetch(`${API_BASE_URL}${path}${params ? buildQuery(params) : ''}`, {
    credentials: 'include',
    ...init,
    headers: {
      Accept: 'application/json',
      ...(init?.headers ?? {}),
    },
  });

  if (!response.ok) {
    let message = 'Request failed';

    try {
      const errorPayload = (await response.json()) as { message?: string };
      message = errorPayload.message || message;
    } catch {
      message = response.statusText || message;
    }

    throw new Error(message);
  }

  return (await response.json()) as T;
}

export function searchMulti(query: string, page = 1, init?: RequestInit) {
  return apiFetch<PagedResponse<SearchResult>>('/api/search/multi', { q: query, page }, init);
}

export function getTrendingMedia(params: TrendingParams = {}, init?: RequestInit) {
  return apiFetch<PagedResponse<MediaSummary>>('/api/media/trending', {
    type: params.type ?? 'all',
    window: params.window ?? 'week',
    page: params.page ?? 1,
  }, init);
}

export function discoverMedia(params: DiscoverParams, init?: RequestInit) {
  return apiFetch<PagedResponse<MediaSummary>>('/api/media/discover', {
    type: params.type,
    sort: params.sort ?? 'popularity.desc',
    genre: params.genre,
    year: params.year,
    page: params.page ?? 1,
  }, init);
}

export function getMediaDetail(mediaType: MediaType, tmdbId: number, init?: RequestInit) {
  return apiFetch<MediaDetail>(`/api/media/${mediaType}/${tmdbId}`, undefined, init);
}

export function getSpecialsDetail(tmdbId: number, init?: RequestInit) {
  return apiFetch<MediaDetail>(`/api/media/tv/${tmdbId}/specials`, undefined, init);
}

export function getSeasonEpisodes(mediaType: MediaType, tmdbId: number, season: number, init?: RequestInit) {
  return apiFetch<SeasonEpisode[]>(`/api/media/${mediaType}/${tmdbId}/episodes`, { season }, init);
}

export function getEpisodeDetail(mediaType: MediaType, tmdbId: number, season: number, episode: number, init?: RequestInit) {
  return apiFetch<EpisodeDetail>(`/api/media/${mediaType}/${tmdbId}/seasons/${season}/episodes/${episode}`, undefined, init);
}

export function getPersonDetail(personId: number, init?: RequestInit) {
  return apiFetch<PersonDetail>(`/api/people/${personId}`, undefined, init);
}
