import { apiFetch } from '../api/client';
import type { MediaType, MediaVariant, PagedResponse } from '../types';
import type { UserRole } from '../users/roles';

export type FeedScope = 'following' | 'global';
export type FeedType = 'status' | 'review' | 'post';

export const ALL_FEED_TYPES: readonly FeedType[] = ['status', 'review', 'post'];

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

export function listFeed(
  scope: FeedScope,
  page = 0,
  size = 20,
  types: readonly FeedType[] = ALL_FEED_TYPES,
  init?: RequestInit,
) {
  const params = new URLSearchParams({
    scope,
    page: String(page),
    size: String(size),
  });
  if (!isDefaultFeedTypes(types)) {
    params.set('types', types.join(','));
  }
  return apiFetch<PagedResponse<FeedItem>>(`/api/feed?${params.toString()}`, init);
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

function isDefaultFeedTypes(types: readonly FeedType[]) {
  return ALL_FEED_TYPES.every((type) => types.includes(type)) && types.length === ALL_FEED_TYPES.length;
}
