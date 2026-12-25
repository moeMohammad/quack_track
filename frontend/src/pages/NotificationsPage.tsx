import { useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { Avatar } from '../components/Avatar';
import { LoadError } from '../components/LoadError';
import { MarkdownContent } from '../components/MarkdownContent';
import { useMe } from '../auth/queryHooks';
import { useNotifications, useMarkAllNotificationsRead, useMarkNotificationRead } from '../notifications/queryHooks';
import {
  createEmailVerificationNotification,
  isEmailVerificationNotification,
  type DisplayNotificationItem,
} from '../notifications/emailVerification';
import { VerificationEmailDialog } from '../notifications/VerificationEmailDialog';
import { notificationHref, notificationLabel, timeAgo } from '../notifications/utils';
import { Seo } from '../seo/Seo';
import { NOINDEX_NOFOLLOW_ROBOTS } from '../seo/robots';

export function NotificationsPage() {
  const navigate = useNavigate();
  const meQuery = useMe();
  const notifications = useNotifications({ enabled: Boolean(meQuery.data), size: 50 });
  const markRead = useMarkNotificationRead();
  const markAll = useMarkAllNotificationsRead();
  const [verificationDialogOpen, setVerificationDialogOpen] = useState(false);
  const emailVerificationNotification = createEmailVerificationNotification(meQuery.data);
  const items: DisplayNotificationItem[] = emailVerificationNotification
    ? [emailVerificationNotification, ...(notifications.data?.content ?? [])]
    : (notifications.data?.content ?? []);
  const loading = meQuery.isLoading || notifications.isLoading;

  const openNotification = (item: DisplayNotificationItem) => {
    if (isEmailVerificationNotification(item)) {
      setVerificationDialogOpen(true);
      return;
    }

    if (!item.readAt) {
      markRead.mutate(item.id);
    }
    navigate(notificationHref(item));
  };

  return (
    <div className="container page-shell" style={{ maxWidth: 820 }}>
      <Seo
        title="Notifications | QuackTrack"
        description="View your QuackTrack activity notifications."
        robots={NOINDEX_NOFOLLOW_ROBOTS}
        type="website"
      />
      <div className="section-head" style={{ alignItems: 'center' }}>
        <h1 style={{ margin: 0, fontSize: 22, fontWeight: 600, letterSpacing: '-0.02em' }}>Notifications</h1>
        <button
          className="btn btn-ghost"
          type="button"
          disabled={!notifications.data?.unreadCount || markAll.isPending}
          onClick={() => markAll.mutate()}
          style={{ padding: '6px 10px', fontSize: 12 }}
        >
          Mark all as read
        </button>
      </div>

      {loading ? (
        <div className="card" style={{ padding: 24, color: 'var(--text-dim)', textAlign: 'center', fontSize: 13 }}>
          Loading notifications…
        </div>
      ) : items.length === 0 && !notifications.isError ? (
        <div className="card" style={{ padding: 24, color: 'var(--text-dim)', textAlign: 'center', fontSize: 13 }}>
          No notifications yet
        </div>
      ) : items.length > 0 ? (
        <div className="card" style={{ padding: 0, overflow: 'hidden' }}>
          {items.map((item, index) => (
            <button
              key={item.id}
              type="button"
              onClick={() => openNotification(item)}
              style={{
                width: '100%',
                display: 'flex',
                gap: 12,
                alignItems: 'flex-start',
                padding: '14px 16px',
                borderTop: index === 0 ? 'none' : '1px solid var(--border-soft)',
                textAlign: 'left',
                background: item.readAt ? 'transparent' : 'color-mix(in srgb, var(--accent) 8%, transparent)',
              }}
            >
              {isEmailVerificationNotification(item) ? (
                <span className="email-verification-icon email-verification-icon-large" aria-hidden="true">
                  <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2">
                    <path d="M4 6h16v12H4z" />
                    <path d="m4 7 8 6 8-6" />
                  </svg>
                </span>
              ) : (
                <Avatar
                  name={item.actor?.username ?? 'QuackTrack'}
                  imageUrl={item.actor?.avatarUrl ?? null}
                  hue={28}
                  size={34}
                />
              )}
              <NotificationCopy item={item} />
            </button>
          ))}
        </div>
      ) : null}
      {notifications.isLoadingError && (
        <LoadError message="Could not load notifications." onRetry={() => void notifications.refetch()} />
      )}
      {verificationDialogOpen && meQuery.data && (
        <VerificationEmailDialog
          email={meQuery.data.email}
          onClose={() => setVerificationDialogOpen(false)}
        />
      )}
    </div>
  );
}

function NotificationCopy({ item }: { item: DisplayNotificationItem }) {
  return (
    <div style={{ minWidth: 0, flex: 1 }}>
      <span style={{ display: 'block', color: 'var(--text)', fontSize: 13, fontWeight: item.readAt ? 500 : 700 }}>
        {notificationLabel(item)}
      </span>
      {item.preview && (
        <div style={{ color: 'var(--text-dim)', fontSize: 12, marginTop: 4, lineHeight: 1.4 }}>
          <MarkdownContent className="comment-body-markdown-inline" content={item.preview} />
        </div>
      )}
      <span style={{ display: 'block', color: 'var(--text-mute)', fontSize: 11, marginTop: 5 }}>
        {isEmailVerificationNotification(item) ? 'Action required' : `${timeAgo(item.createdAt)} ago`}
      </span>
    </div>
  );
}
