import type { Mock } from 'vitest';
import { requestUrl } from '../testUtils';
import type { FeedItem } from './api';

export function feedFilterItems(): FeedItem[] {
  return [
    {
      id: 'status-1',
      feedItemType: 'post',
      actor: { id: 'user-2', username: 'goosefan', avatarUrl: null },
      media: {
        mediaType: 'tv',
        tmdbId: 202,
        title: 'Northwind',
        posterPath: '/northwind.jpg',
      },
      body: 'Watched Northwind',
      activityType: 'episode_watched',
      reviewId: null,
      seasonNumber: 1,
      episodeNumber: 1,
      createdAt: '2026-04-22T18:00:00Z',
      likeCount: 0,
      commentCount: 0,
      likedByViewer: false,
    },
    {
      id: 'review-1',
      feedItemType: 'activity_event',
      actor: { id: 'user-3', username: 'reviewfan', avatarUrl: null },
      media: {
        mediaType: 'movie',
        tmdbId: 303,
        title: 'Review Harbor',
        posterPath: '/review-harbor.jpg',
      },
      body: null,
      activityType: 'review_published',
      reviewId: 'review-1',
      seasonNumber: null,
      episodeNumber: null,
      createdAt: '2026-04-22T17:00:00Z',
      likeCount: 0,
      commentCount: 0,
      likedByViewer: false,
    },
    {
      id: 'post-plain',
      feedItemType: 'post',
      actor: { id: 'user-4', username: 'postfan', avatarUrl: null },
      media: null,
      body: 'Written update',
      activityType: null,
      reviewId: null,
      seasonNumber: null,
      episodeNumber: null,
      createdAt: '2026-04-22T16:00:00Z',
      likeCount: 0,
      commentCount: 0,
      likedByViewer: false,
    },
  ];
}

export function filterFeedItemsForRequest(items: FeedItem[], rawTypes: string | null): FeedItem[] {
  if (rawTypes == null) return items;
  const selected = rawTypes.split(',').filter(Boolean);
  if (selected.length === 0) return [];
  return items.filter((item) => selected.includes(feedCategoryForItem(item)));
}

function feedCategoryForItem(item: FeedItem): 'status' | 'review' | 'post' {
  if (item.activityType === 'review_published') return 'review';
  if (item.feedItemType === 'post' && item.activityType == null) return 'post';
  return 'status';
}

export function feedRequestUrls(fetchMock: Mock<typeof fetch>) {
  return fetchMock.mock.calls
    .map(([input]) => {
      const url = requestUrl(input);
      return `${url.pathname}${url.search}`;
    })
    .filter((url) => url.includes('/api/feed'));
}
