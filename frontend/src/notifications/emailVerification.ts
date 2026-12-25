import type { AuthUser } from '../auth/types';
import type { NotificationItem } from './api';

export const EMAIL_VERIFICATION_NOTIFICATION_ID = 'email-verification';

export interface EmailVerificationNotification {
  id: typeof EMAIL_VERIFICATION_NOTIFICATION_ID;
  notificationType: 'email_verification';
  preview: string;
  readAt: null;
}

export type DisplayNotificationItem = NotificationItem | EmailVerificationNotification;

export function createEmailVerificationNotification(user: AuthUser | null | undefined) {
  if (!user || user.emailVerified !== false) {
    return null;
  }

  return {
    id: EMAIL_VERIFICATION_NOTIFICATION_ID,
    notificationType: 'email_verification',
    preview: 'Click to resend your verification email.',
    readAt: null,
  } satisfies EmailVerificationNotification;
}

export function isEmailVerificationNotification(
  item: DisplayNotificationItem,
): item is EmailVerificationNotification {
  return item.notificationType === 'email_verification';
}
