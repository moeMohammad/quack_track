import type { FeedActor } from '../feed/api';

const API_BASE_URL = (import.meta.env.VITE_API_BASE_URL || '').replace(/\/$/, '');

export interface NotificationItem {
  id: string;
  notificationType:
    | 'post_liked'
    | 'post_commented'
    | 'comment_replied'
    | 'post_deleted'
    | 'review_deleted'
    | 'account_warning'
    | 'account_suspended'
    | 'account_banned'
    | 'account_reinstated';
  actor: FeedActor | null;
  postId: string | null;
  reviewId: string | null;
  commentId: string | null;
  preview: string | null;
  readAt: string | null;
  createdAt: string;
}

export interface NotificationPage {
  content: NotificationItem[];
  page: number;
  size: number;
  totalElements: number;
  totalPages: number;
  last: boolean;
  unreadCount: number;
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

export function listNotifications(page = 0, size = 10) {
  return apiFetch<NotificationPage>(`/api/notifications?page=${page}&size=${size}`);
}

export function markNotificationRead(notificationId: string) {
  return apiFetch<void>(`/api/notifications/${notificationId}/read`, { method: 'PATCH' });
}

export function markAllNotificationsRead() {
  return apiFetch<void>('/api/notifications/read-all', { method: 'PATCH' });
}
