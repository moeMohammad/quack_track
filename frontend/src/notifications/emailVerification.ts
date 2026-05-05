import type { AuthUser } from '../auth/types';
import type { NotificationItem } from './api';

export const EMAIL_VERIFICATION_NOTIFICATION_ID = 'email-verification';

export interface EmailVerificationNotification {
  id: typeof EMAIL_VERIFICATION_NOTIFICATION_ID;
  notificationType: 'email_verification';
  actor: null;
  postId: null;
  reviewId: null;
  commentId: null;
  preview: string;
  readAt: null;
  createdAt: string;
  email: string;
}

export type DisplayNotificationItem = NotificationItem | EmailVerificationNotification;

export function createEmailVerificationNotification(user: AuthUser | null | undefined) {
  if (!user || user.emailVerified !== false) {
    return null;
  }

  return {
    id: EMAIL_VERIFICATION_NOTIFICATION_ID,
    notificationType: 'email_verification',
    actor: null,
    postId: null,
    reviewId: null,
    commentId: null,
    preview: 'Click to resend your verification email.',
    readAt: null,
    createdAt: new Date().toISOString(),
    email: user.email,
  } satisfies EmailVerificationNotification;
}

export function isEmailVerificationNotification(
  item: DisplayNotificationItem,
): item is EmailVerificationNotification {
  return item.notificationType === 'email_verification';
}
