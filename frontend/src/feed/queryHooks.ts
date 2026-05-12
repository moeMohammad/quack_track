import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import type { PagedResponse } from '../types';
import { ALL_FEED_TYPES, createPost, listFeed, type FeedItem, type FeedScope, type FeedType } from './api';

const FEED_PAGE_SIZE = 20;

export function useFeed(scope: FeedScope, types: readonly FeedType[] = ALL_FEED_TYPES) {
  return useQuery<PagedResponse<FeedItem>>({
    queryKey: ['feed', scope, feedTypesKey(types)],
    queryFn: ({ signal }) => listFeed(scope, 0, FEED_PAGE_SIZE, types, { signal }),
    staleTime: 15_000,
  });
}

export function useInfiniteFeed(scope: FeedScope, types: readonly FeedType[] = ALL_FEED_TYPES) {
  return useInfiniteQuery({
    queryKey: ['feed', scope, 'infinite', feedTypesKey(types)],
    initialPageParam: 0,
    queryFn: ({ pageParam, signal }) => listFeed(scope, pageParam, FEED_PAGE_SIZE, types, { signal }),
    getNextPageParam: (lastPage) => (lastPage.last ? undefined : lastPage.page + 1),
    staleTime: 15_000,
  });
}

export function useCreatePost() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: string) => createPost(body),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['feed'] });
    },
  });
}

function feedTypesKey(types: readonly FeedType[]) {
  return types.join(',');
}
