import { useMutation, useQuery, useQueryClient, type InfiniteData, type QueryClient } from '@tanstack/react-query';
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
    queryFn: ({ signal }) => getPost(postId!, { signal }),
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
    queryFn: ({ signal }) => listPostComments(postId!, 0, size, sort, { signal }),
    enabled: Boolean(postId) && enabled,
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
        removeFeedCachePost(data, variables.postId),
      );
    },
  });
}

type FeedCache = PagedResponse<FeedItem> | InfiniteData<PagedResponse<FeedItem>>;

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
    updateFeedCachePost(current, postId, (item) => setPostLikedState(item, likedByViewer)),
  );

  return { postId, previousPost, previousFeeds };
}

function rollbackPostLike(qc: QueryClient, ctx: PostLikeContext | undefined) {
  if (!ctx) return;
  if (ctx.previousPost) {
    qc.setQueryData(['post', ctx.postId], ctx.previousPost);
  } else {
    qc.removeQueries({ queryKey: ['post', ctx.postId], exact: true });
  }
  ctx.previousFeeds.forEach(([queryKey, data]) => {
    qc.setQueryData(queryKey, data);
  });
}

function updatePostCaches(qc: QueryClient, post: FeedItem) {
  qc.setQueryData(['post', post.id], post);
  qc.setQueriesData<FeedCache>({ queryKey: ['feed'] }, (data) =>
    updateFeedCachePost(data, post.id, (item) => ({ ...item, ...post })),
  );
}

function removeFeedCachePost(data: FeedCache | undefined, postId: string): FeedCache | undefined {
  if (!data) return data;
  if ('pages' in data) {
    return {
      ...data,
      pages: data.pages.map((page) => ({
        ...page,
        content: page.content.filter((item) => item.id !== postId),
      })),
    };
  }
  return {
    ...data,
    content: data.content.filter((item) => item.id !== postId),
  };
}

function updateFeedCachePost(
  data: FeedCache | undefined,
  postId: string,
  update: (item: FeedItem) => FeedItem,
): FeedCache | undefined {
  if (!data) return data;
  if ('pages' in data) {
    return {
      ...data,
      pages: data.pages.map((page) => updateFeedPagePost(page, postId, update)),
    };
  }
  return updateFeedPagePost(data, postId, update);
}

function updateFeedPagePost(
  page: PagedResponse<FeedItem>,
  postId: string,
  update: (item: FeedItem) => FeedItem,
): PagedResponse<FeedItem> {
  return {
    ...page,
    content: page.content.map((item) => (item.id === postId ? update(item) : item)),
  };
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
