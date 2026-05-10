import { apiFetch } from '../api/client';
import type { MediaType, MediaVariant, PagedResponse } from '../types';
import type { UserRole } from '../users/roles';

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
