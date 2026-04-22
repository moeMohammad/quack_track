import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import type { PagedResponse } from '../types';
import { createPost, listFeed, type FeedItem, type FeedScope } from './api';

export function useFeed(scope: FeedScope) {
  return useQuery<PagedResponse<FeedItem>>({
    queryKey: ['feed', scope],
    queryFn: () => listFeed(scope),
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
