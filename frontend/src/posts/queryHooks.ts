import { useInfiniteQuery, useMutation, useQuery, useQueryClient, type QueryClient } from '@tanstack/react-query';
import type { FeedItem } from '../feed/api';
import { mapFeedItems, type FeedCache } from '../feed/queryHooks';
import {
  createPostComment,
  deletePost,
  getPost,
  likePost,
  listPostComments,
  unlikePost,
} from './api';

export function usePost(postId: string | null) {
  return useQuery<FeedItem>({
    queryKey: ['post', postId],
    queryFn: ({ signal }) => getPost(postId!, { signal }),
    enabled: Boolean(postId),
    staleTime: 15_000,
  });
}

export function usePostComments(postId: string, size: number, sort: 'oldest' | 'recent') {
  return useInfiniteQuery({
    queryKey: ['post-comments', postId, size, sort],
    initialPageParam: 0,
    queryFn: ({ pageParam, signal }) => listPostComments(postId, pageParam, size, sort, { signal }),
    getNextPageParam: (lastPage) => (lastPage.last ? undefined : lastPage.page + 1),
    staleTime: 10_000,
  });
}

export function useLikePost() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (postId: string) => likePost(postId),
    onMutate: (postId) => optimisticallySetPostLike(qc, postId, true),
    onError: (_err, _postId, ctx) => rollbackPostLike(qc, ctx),
    onSuccess: (post) => updatePostCaches(qc, post),
  });
}

export function useUnlikePost() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (postId: string) => unlikePost(postId),
    onMutate: (postId) => optimisticallySetPostLike(qc, postId, false),
    onError: (_err, _postId, ctx) => rollbackPostLike(qc, ctx),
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
      qc.setQueriesData<FeedCache>({ queryKey: ['feed'] }, (data) =>
        mapFeedItems(data, (items) => items.filter((item) => item.id !== variables.postId)),
      );
    },
  });
}

interface PostLikeContext {
  postId: string;
  previousPost: FeedItem | undefined;
  previousFeeds: Array<readonly [readonly unknown[], FeedCache | undefined]>;
}

async function optimisticallySetPostLike(
  qc: QueryClient,
  postId: string,
  likedByViewer: boolean,
): Promise<PostLikeContext> {
  await Promise.all([
    qc.cancelQueries({ queryKey: ['post', postId] }),
    qc.cancelQueries({ queryKey: ['feed'] }),
  ]);
  const previousPost = qc.getQueryData<FeedItem>(['post', postId]);
  const previousFeeds = qc.getQueriesData<FeedCache>({ queryKey: ['feed'] });

  qc.setQueryData<FeedItem>(['post', postId], (current) =>
    current ? setPostLikedState(current, likedByViewer) : current,
  );
  qc.setQueriesData<FeedCache>({ queryKey: ['feed'] }, (current) =>
    mapFeedItems(current, (items) =>
      items.map((item) => (item.id === postId ? setPostLikedState(item, likedByViewer) : item)),
    ),
  );

  return { postId, previousPost, previousFeeds };
}

function rollbackPostLike(qc: QueryClient, ctx: PostLikeContext | undefined) {
  if (!ctx) return;
  if (ctx.previousPost) {
    qc.setQueryData(['post', ctx.postId], ctx.previousPost);
  }
  ctx.previousFeeds.forEach(([queryKey, data]) => {
    qc.setQueryData(queryKey, data);
  });
}

function updatePostCaches(qc: QueryClient, post: FeedItem) {
  qc.setQueryData(['post', post.id], post);
  qc.setQueriesData<FeedCache>({ queryKey: ['feed'] }, (data) =>
    mapFeedItems(data, (items) => items.map((item) => (item.id === post.id ? { ...item, ...post } : item))),
  );
}

function setPostLikedState(post: FeedItem, likedByViewer: boolean): FeedItem {
  if (post.likedByViewer === likedByViewer) {
    return post;
  }
  return {
    ...post,
    likedByViewer,
    likeCount: likedByViewer ? post.likeCount + 1 : Math.max(0, post.likeCount - 1),
  };
}
