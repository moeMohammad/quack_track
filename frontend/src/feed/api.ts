import type { MediaType, PagedResponse } from '../types';

const API_BASE_URL = (import.meta.env.VITE_API_BASE_URL || '').replace(/\/$/, '');

export type FeedScope = 'following' | 'global';

export interface FeedActor {
  id: string;
  username: string;
  avatarUrl: string | null;
}

export interface FeedMedia {
  mediaType: MediaType;
  tmdbId: number;
  title: string;
  posterPath: string | null;
}

export interface FeedItem {
  id: string;
  feedItemType: 'post' | 'activity_event';
  actor: FeedActor;
  media: FeedMedia | null;
  body: string | null;
  activityType: string | null;
  seasonNumber: number | null;
  episodeNumber: number | null;
  createdAt: string;
}

async function apiFetch<T>(path: string): Promise<T> {
  const response = await fetch(`${API_BASE_URL}${path}`, {
    credentials: 'include',
    headers: { Accept: 'application/json' },
  });
  if (!response.ok) {
    throw new Error(response.statusText || 'Request failed');
  }
  return (await response.json()) as T;
}

export function listFeed(scope: FeedScope, page = 0, size = 20) {
  return apiFetch<PagedResponse<FeedItem>>(`/api/feed?scope=${scope}&page=${page}&size=${size}`);
}
