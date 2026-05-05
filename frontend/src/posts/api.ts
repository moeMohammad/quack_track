import type { PagedResponse } from '../types';
import type { FeedActor, FeedItem } from '../feed/api';

const API_BASE_URL = (import.meta.env.VITE_API_BASE_URL || '').replace(/\/$/, '');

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

async function parseError(response: Response): Promise<string> {
  try {
    const payload = (await response.json()) as { message?: string };
    return payload.message || response.statusText || 'Request failed';
  } catch {
    return response.statusText || 'Request failed';
  }
}

async function apiFetch<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await fetch(`${API_BASE_URL}${path}`, {
    credentials: 'include',
    headers: {
      Accept: 'application/json',
      ...(init?.headers ?? {}),
    },
    ...init,
  });
  if (!response.ok) {
    throw new Error(await parseError(response));
  }
  if (response.status === 204) {
    return undefined as T;
  }
  return (await response.json()) as T;
}

export function getPost(postId: string) {
  return apiFetch<FeedItem>(`/api/posts/${postId}`);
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

export function listPostComments(postId: string, page = 0, size = 20, sort: 'oldest' | 'recent' = 'oldest') {
  return apiFetch<PagedResponse<PostComment>>(
    `/api/posts/${postId}/comments?page=${page}&size=${size}&sort=${sort}`,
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
