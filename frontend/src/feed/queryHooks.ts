import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import type { PagedResponse } from '../types';
import { createPost, listFeed, type FeedItem, type FeedScope } from './api';

const FEED_PAGE_SIZE = 20;

export function useFeed(scope: FeedScope) {
  return useQuery<PagedResponse<FeedItem>>({
    queryKey: ['feed', scope],
    queryFn: ({ signal }) => listFeed(scope, 0, FEED_PAGE_SIZE, { signal }),
    staleTime: 15_000,
  });
}

export function useInfiniteFeed(scope: FeedScope) {
  return useInfiniteQuery({
    queryKey: ['feed', scope, 'infinite'],
    initialPageParam: 0,
    queryFn: ({ pageParam, signal }) => listFeed(scope, pageParam, FEED_PAGE_SIZE, { signal }),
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
