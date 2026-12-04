import { apiFetch } from '../api/client';
import type { FeedActor } from '../feed/api';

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

export interface UnreadCountResponse {
  unreadCount: number;
}

export function listNotifications(page = 0, size = 10, init?: RequestInit) {
  return apiFetch<NotificationPage>(`/api/notifications?page=${page}&size=${size}`, init);
}

export function getUnreadNotificationCount(init?: RequestInit) {
  return apiFetch<UnreadCountResponse>('/api/notifications/unread-count', init);
}

export function markNotificationRead(notificationId: string) {
  return apiFetch<void>(`/api/notifications/${notificationId}/read`, { method: 'PATCH' });
}

export function markAllNotificationsRead() {
  return apiFetch<void>('/api/notifications/read-all', { method: 'PATCH' });
}
