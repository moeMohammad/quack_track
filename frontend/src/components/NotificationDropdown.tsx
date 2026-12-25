import { Link } from 'react-router-dom';
import {
  isEmailVerificationNotification,
  type DisplayNotificationItem,
} from '../notifications/emailVerification';
import { notificationLabel, timeAgo } from '../notifications/utils';
import { pathForPage } from '../routes';
import { Avatar } from './Avatar';
import { LoadError } from './LoadError';
import { MarkdownContent } from './MarkdownContent';

function EmailVerificationIcon() {
  return (
    <span className="email-verification-icon" aria-hidden="true">
      <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2">
        <path d="M4 6h16v12H4z" />
        <path d="m4 7 8 6 8-6" />
      </svg>
    </span>
  );
}

export function NotificationDropdown({
  items,
  canMarkAll,
  loading,
  failed,
  onRetry,
  onOpen,
  onShowAll,
  onMarkAll,
}: {
  items: DisplayNotificationItem[];
  canMarkAll: boolean;
  loading: boolean;
  failed: boolean;
  onRetry: () => void;
  onOpen: (item: DisplayNotificationItem) => void;
  onShowAll: () => void;
  onMarkAll: () => void;
}) {
  return (
    <div
      role="menu"
      style={{
        position: 'absolute',
        top: 'calc(100% + 8px)',
        right: 0,
        width: 340,
        maxWidth: 'calc(100vw - 24px)',
        background: 'var(--bg-elev)',
        border: '1px solid var(--border)',
        borderRadius: 10,
        boxShadow: 'var(--shadow)',
        padding: 6,
        zIndex: 200,
      }}
    >
      <div
        style={{
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'space-between',
          gap: 10,
          padding: '8px 10px',
          borderBottom: '1px solid var(--border-soft)',
          marginBottom: 4,
        }}
      >
        <div style={{ fontSize: 13, fontWeight: 700 }}>Notifications</div>
        <button
          type="button"
          disabled={!canMarkAll}
          onClick={onMarkAll}
          style={{ color: canMarkAll ? 'var(--accent)' : 'var(--text-mute)', fontSize: 11.5, fontWeight: 700, padding: 0 }}
        >
          Mark all as read
        </button>
      </div>

      {loading ? (
        <div style={{ padding: 12, color: 'var(--text-dim)', fontSize: 12 }}>Loading notifications…</div>
      ) : items.length === 0 && !failed ? (
        <div style={{ padding: 12, color: 'var(--text-dim)', fontSize: 12 }}>No notifications yet</div>
      ) : (
        <div style={{ display: 'flex', flexDirection: 'column', gap: 2 }}>
          {items.map((item) => (
            <button
              key={item.id}
              type="button"
              role="menuitem"
              onClick={() => onOpen(item)}
              style={{
                display: 'flex',
                alignItems: 'flex-start',
                gap: 10,
                width: '100%',
                padding: 8,
                borderRadius: 6,
                textAlign: 'left',
                background: item.readAt ? 'transparent' : 'color-mix(in srgb, var(--accent) 8%, transparent)',
              }}
            >
              {isEmailVerificationNotification(item) ? (
                <EmailVerificationIcon />
              ) : (
                <Avatar
                  name={item.actor?.username ?? 'QuackTrack'}
                  imageUrl={item.actor?.avatarUrl ?? null}
                  hue={28}
                  size={30}
                />
              )}
              <div style={{ flex: 1, minWidth: 0 }}>
                <span style={{ display: 'block', color: 'var(--text)', fontSize: 12.5, fontWeight: item.readAt ? 500 : 700 }}>
                  {notificationLabel(item)}
                </span>
                {item.preview && (
                  <div
                    style={{
                      color: 'var(--text-dim)',
                      fontSize: 11.5,
                      lineHeight: 1.35,
                      marginTop: 3,
                      whiteSpace: 'nowrap',
                      overflow: 'hidden',
                      textOverflow: 'ellipsis',
                    }}
                  >
                    <MarkdownContent className="comment-body-markdown-inline" content={item.preview} />
                  </div>
                )}
                <span style={{ display: 'block', color: 'var(--text-mute)', fontSize: 10.5, marginTop: 4 }}>
                  {isEmailVerificationNotification(item) ? 'Action required' : `${timeAgo(item.createdAt)} ago`}
                </span>
              </div>
            </button>
          ))}
        </div>
      )}
      {failed && <LoadError message="Could not load notifications." onRetry={onRetry} />}

      <Link
        to={pathForPage('notifications')}
        onClick={onShowAll}
        style={{
          display: 'block',
          width: '100%',
          marginTop: 4,
          padding: '8px 10px',
          borderTop: '1px solid var(--border-soft)',
          color: 'var(--accent)',
          fontSize: 12,
          fontWeight: 700,
          textAlign: 'center',
        }}
      >
        Show all
      </Link>
    </div>
  );
}
