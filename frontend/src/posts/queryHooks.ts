import { useMutation, useQuery, useQueryClient, type QueryClient } from '@tanstack/react-query';
import type { PagedResponse } from '../types';
import type { FeedItem } from '../feed/api';
import {
  createPostComment,
  deletePost,
  getPost,
  likePost,
  listPostComments,
  unlikePost,
  type PostComment,
} from './api';

export function usePost(postId: string | null) {
  return useQuery<FeedItem>({
    queryKey: ['post', postId],
    queryFn: () => getPost(postId!),
    enabled: Boolean(postId),
    staleTime: 15_000,
  });
}

export function usePostComments(
  postId: string | null,
  options: { enabled?: boolean; size?: number; sort?: 'oldest' | 'recent' } = {},
) {
  const enabled = options.enabled ?? true;
  const size = options.size ?? 20;
  const sort = options.sort ?? 'oldest';
  return useQuery<PagedResponse<PostComment>>({
    queryKey: ['post-comments', postId, size, sort],
    queryFn: () => listPostComments(postId!, 0, size, sort),
    enabled: Boolean(postId) && enabled,
    staleTime: 10_000,
  });
}

export function useLikePost() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (postId: string) => likePost(postId),
    onSuccess: (post) => updatePostCaches(qc, post),
  });
}

export function useUnlikePost() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (postId: string) => unlikePost(postId),
    onSuccess: (post) => updatePostCaches(qc, post),
  });
}

export function useCreatePostComment() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ postId, body, parentCommentId }: { postId: string; body: string; parentCommentId?: string | null }) =>
      createPostComment(postId, body, parentCommentId),
    onSuccess: (_comment, variables) => {
      qc.invalidateQueries({ queryKey: ['post-comments', variables.postId] });
      qc.invalidateQueries({ queryKey: ['post', variables.postId] });
      qc.invalidateQueries({ queryKey: ['feed'] });
      qc.invalidateQueries({ queryKey: ['notifications'] });
    },
  });
}

export function useDeletePost() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ postId, reason, warnUser }: { postId: string; reason?: string | null; warnUser?: boolean }) =>
      deletePost(postId, { reason, warnUser }),
    onSuccess: (_result, variables) => {
      qc.removeQueries({ queryKey: ['post', variables.postId] });
      qc.setQueriesData<PagedResponse<FeedItem>>({ queryKey: ['feed'] }, (data) => {
        if (!data) return data;
        return {
          ...data,
          content: data.content.filter((item) => item.id !== variables.postId),
        };
      });
      qc.invalidateQueries({ queryKey: ['notifications'] });
    },
  });
}

function updatePostCaches(qc: QueryClient, post: FeedItem) {
  qc.setQueryData(['post', post.id], post);
  qc.setQueriesData<PagedResponse<FeedItem>>({ queryKey: ['feed'] }, (data) => {
    if (!data) return data;
    return {
      ...data,
      content: data.content.map((item) => (item.id === post.id ? { ...item, ...post } : item)),
    };
  });
  qc.invalidateQueries({ queryKey: ['notifications'] });
}
