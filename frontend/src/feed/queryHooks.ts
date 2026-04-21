import { useQuery } from '@tanstack/react-query';
import type { PagedResponse } from '../types';
import { listFeed, type FeedItem, type FeedScope } from './api';

export function useFeed(scope: FeedScope) {
  return useQuery<PagedResponse<FeedItem>>({
    queryKey: ['feed', scope],
    queryFn: () => listFeed(scope),
    staleTime: 15_000,
  });
}
