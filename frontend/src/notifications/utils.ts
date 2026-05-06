import { isEmailVerificationNotification, type DisplayNotificationItem } from './emailVerification';

export function notificationHref(item: DisplayNotificationItem) {
  if (isEmailVerificationNotification(item)) {
    return '/notifications';
  }
  if (
    item.notificationType === 'post_deleted' ||
    item.notificationType === 'review_deleted' ||
    item.notificationType.startsWith('account_')
  ) {
    return '/notifications';
  }
  return `/posts/${item.postId}${item.commentId ? `#comment-${item.commentId}` : ''}`;
}

export function notificationLabel(item: DisplayNotificationItem) {
  if (isEmailVerificationNotification(item)) {
    return 'Please verify your email address';
  }

  switch (item.notificationType) {
    case 'post_liked':
      return `${item.actor?.username ?? 'Someone'} liked your post`;
    case 'post_commented':
      return `${item.actor?.username ?? 'Someone'} commented on your post`;
    case 'comment_replied':
      return `${item.actor?.username ?? 'Someone'} replied to your comment`;
    case 'post_deleted':
      return 'Your post was deleted';
    case 'review_deleted':
      return 'Your review was deleted';
    case 'account_warning':
      return 'Account warning issued';
    case 'account_suspended':
      return 'Your account was suspended';
    case 'account_banned':
      return 'Your account was banned';
    case 'account_reinstated':
      return 'Your account was reinstated';
  }
}

export function timeAgo(iso: string): string {
  const then = new Date(iso).getTime();
  if (Number.isNaN(then)) return '';
  const seconds = Math.max(0, Math.floor((Date.now() - then) / 1000));
  if (seconds < 60) return `${seconds}s`;
  const minutes = Math.floor(seconds / 60);
  if (minutes < 60) return `${minutes}m`;
  const hours = Math.floor(minutes / 60);
  if (hours < 24) return `${hours}h`;
  const days = Math.floor(hours / 24);
  if (days < 30) return `${days}d`;
  const months = Math.floor(days / 30);
  if (months < 12) return `${months}mo`;
  return `${Math.floor(months / 12)}y`;
}
