import { apiFetch } from '../api/client';
import type { PagedResponse } from '../types';
import type { FeedActor, FeedItem } from '../feed/api';

export interface PostComment {
  id: string;
  author: FeedActor;
  replyToUser: FeedActor | null;
  parentCommentId: string | null;
  body: string;
  createdAt: string;
}

export interface DeletePostInput {
  reason?: string | null;
  warnUser?: boolean;
}

export function getPost(postId: string, init?: RequestInit) {
  return apiFetch<FeedItem>(`/api/posts/${postId}`, init);
}

export function likePost(postId: string) {
  return apiFetch<FeedItem>(`/api/posts/${postId}/like`, { method: 'PUT' });
}

export function unlikePost(postId: string) {
  return apiFetch<FeedItem>(`/api/posts/${postId}/like`, { method: 'DELETE' });
}

export function deletePost(postId: string, input: DeletePostInput) {
  return apiFetch<void>(`/api/posts/${postId}`, {
    method: 'DELETE',
    headers: {
      'Content-Type': 'application/json',
    },
    body: JSON.stringify({
      reason: input.reason ?? null,
      warnUser: Boolean(input.warnUser),
    }),
  });
}

export function listPostComments(
  postId: string,
  page = 0,
  size = 20,
  sort: 'oldest' | 'recent' = 'oldest',
  init?: RequestInit,
) {
  return apiFetch<PagedResponse<PostComment>>(
    `/api/posts/${postId}/comments?page=${page}&size=${size}&sort=${sort}`,
    init,
  );
}

export function createPostComment(postId: string, body: string, parentCommentId?: string | null) {
  return apiFetch<PostComment>(`/api/posts/${postId}/comments`, {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
    },
    body: JSON.stringify({ body, parentCommentId: parentCommentId ?? null }),
  });
}
