import type { MediaType, MediaVariant, PagedResponse } from '../types';
import type { UserRole } from '../users/roles';

const API_BASE_URL = (import.meta.env.VITE_API_BASE_URL || '').replace(/\/$/, '');

export type FeedScope = 'following' | 'global';

export interface FeedActor {
  id: string;
  username: string;
  role?: UserRole;
  avatarUrl: string | null;
}

export interface FeedMedia {
  mediaType: MediaType;
  mediaVariant?: MediaVariant;
  parentTitle?: string | null;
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
  reviewId?: string | null;
  seasonNumber: number | null;
  episodeNumber: number | null;
  createdAt: string;
  likeCount: number;
  commentCount: number;
  likedByViewer: boolean;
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

export function listFeed(scope: FeedScope, page = 0, size = 20, init?: RequestInit) {
  return apiFetch<PagedResponse<FeedItem>>(`/api/feed?scope=${scope}&page=${page}&size=${size}`, init);
}

export function createPost(body: string) {
  return apiFetch<FeedItem>('/api/feed', {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
    },
    body: JSON.stringify({ body }),
  });
}
