import { useNavigate } from 'react-router-dom';
import { Avatar } from '../components/Avatar';
import { MarkdownContent } from '../components/MarkdownContent';
import { useNotifications, useMarkAllNotificationsRead, useMarkNotificationRead } from '../notifications/queryHooks';
import type { NotificationItem } from '../notifications/api';
import { notificationHref, notificationLabel, timeAgo } from '../notifications/utils';

export function NotificationsPage() {
  const navigate = useNavigate();
  const notifications = useNotifications({ enabled: true, size: 50 });
  const markRead = useMarkNotificationRead();
  const markAll = useMarkAllNotificationsRead();
  const items = notifications.data?.content ?? [];

  const openNotification = async (item: NotificationItem) => {
    if (!item.readAt) {
      await markRead.mutateAsync(item.id);
    }
    navigate(notificationHref(item));
  };

  return (
    <div className="container" style={{ paddingTop: 32, paddingBottom: 80, maxWidth: 820 }}>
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

      {notifications.isLoading ? (
        <div className="card" style={{ padding: 24, color: 'var(--text-dim)', textAlign: 'center', fontSize: 13 }}>
          Loading notifications…
        </div>
      ) : items.length === 0 ? (
        <div className="card" style={{ padding: 24, color: 'var(--text-dim)', textAlign: 'center', fontSize: 13 }}>
          No notifications yet
        </div>
      ) : (
        <div className="card" style={{ padding: 0, overflow: 'hidden' }}>
          {items.map((item, index) => (
            <button
              key={item.id}
              type="button"
              onClick={() => void openNotification(item)}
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
              <Avatar name={item.actor.username} imageUrl={item.actor.avatarUrl} hue={28} size={34} />
              <NotificationCopy item={item} />
            </button>
          ))}
        </div>
      )}
    </div>
  );
}

function NotificationCopy({ item }: { item: NotificationItem }) {
  return (
    <div style={{ minWidth: 0, flex: 1 }}>
      <span style={{ display: 'block', color: 'var(--text)', fontSize: 13, fontWeight: item.readAt ? 500 : 700 }}>
        {notificationLabel(item)}
      </span>
      {item.preview && (
        <div className="notification-preview" style={{ color: 'var(--text-dim)', fontSize: 12, marginTop: 4, lineHeight: 1.4 }}>
          <MarkdownContent className="notification-preview-markdown" content={item.preview} />
        </div>
      )}
      <span style={{ display: 'block', color: 'var(--text-mute)', fontSize: 11, marginTop: 5 }}>
        {timeAgo(item.createdAt)} ago
      </span>
    </div>
  );
}
