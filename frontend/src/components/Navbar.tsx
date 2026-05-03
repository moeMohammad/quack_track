import { useDeferredValue, useEffect, useRef, useState } from 'react';
import { useLocation, useNavigate } from 'react-router-dom';
import type { MediaSearchResult, NavFn, PageId, Theme } from '../types';
import { useCatalogSearch } from '../catalog/queryHooks';
import {
  formatRating10,
  searchResultHref,
  searchResultLabel,
  searchResultMeta,
  searchResultPosterStyle,
  tmdbImageUrl,
} from '../catalog/utils';
import { useLogout, useMe } from '../auth/queryHooks';
import { useNotifications, useMarkAllNotificationsRead, useMarkNotificationRead } from '../notifications/queryHooks';
import type { NotificationItem } from '../notifications/api';
import { notificationHref, notificationLabel, timeAgo } from '../notifications/utils';
import { DuckMark } from './DuckMark';
import { Avatar } from './Avatar';
import { MarkdownContent } from './MarkdownContent';

interface Props {
  current: PageId;
  onNav: NavFn;
  theme: Theme;
  onToggleTheme: () => void;
}

export function Navbar({ current, onNav, theme, onToggleTheme }: Props) {
  const location = useLocation();

  return (
    <NavbarContent
      key={location.pathname}
      current={current}
      onNav={onNav}
      theme={theme}
      onToggleTheme={onToggleTheme}
    />
  );
}

function NavbarContent({ current, onNav, theme, onToggleTheme }: Props) {
  const [searchFocus, setSearchFocus] = useState(false);
  const [searchQ, setSearchQ] = useState('');
  const deferredSearchQ = useDeferredValue(searchQ.trim());
  const navigate = useNavigate();
  const searchQuery = useCatalogSearch(deferredSearchQ);
  const results = (searchQuery.data?.content ?? []).filter(
    (result): result is MediaSearchResult => result.resultType === 'media',
  );

  const meQuery = useMe();
  const logoutMutation = useLogout();
  const notifications = useNotifications({ enabled: Boolean(meQuery.data), size: 5 });
  const markNotificationRead = useMarkNotificationRead();
  const markAllNotificationsRead = useMarkAllNotificationsRead();
  const [menuOpen, setMenuOpen] = useState(false);
  const [notificationOpen, setNotificationOpen] = useState(false);
  const menuRef = useRef<HTMLDivElement>(null);
  const notificationRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!menuOpen) return;
    const onMouseDown = (event: MouseEvent) => {
      if (menuRef.current && !menuRef.current.contains(event.target as Node)) {
        setMenuOpen(false);
      }
    };
    document.addEventListener('mousedown', onMouseDown);
    return () => document.removeEventListener('mousedown', onMouseDown);
  }, [menuOpen]);

  useEffect(() => {
    if (!notificationOpen) return;
    const onMouseDown = (event: MouseEvent) => {
      if (notificationRef.current && !notificationRef.current.contains(event.target as Node)) {
        setNotificationOpen(false);
      }
    };
    document.addEventListener('mousedown', onMouseDown);
    return () => document.removeEventListener('mousedown', onMouseDown);
  }, [notificationOpen]);

  const items: { id: PageId; label: string }[] = meQuery.data
    ? [
        { id: 'home', label: 'Home' },
        { id: 'profile', label: 'Profile' },
        { id: 'shows', label: 'Shows List' },
        { id: 'movies', label: 'Movies List' },
        { id: 'browse', label: 'Browse' },
        { id: 'social', label: 'Social' },
      ]
    : [
        { id: 'browse', label: 'Browse' },
        { id: 'social', label: 'Social' },
      ];

  return (
    <nav
      style={{
        position: 'sticky',
        top: 0,
        zIndex: 100,
        background: 'var(--bg)',
        borderBottom: '1px solid var(--border-soft)',
      }}
    >
      <div className="container" style={{ display: 'flex', alignItems: 'center', gap: 24, height: 60 }}>
        <button
          onClick={() => onNav('home')}
          style={{ display: 'flex', alignItems: 'center', gap: 8, fontWeight: 700, fontSize: 16, letterSpacing: '-0.01em' }}
        >
          <span style={{ color: 'var(--accent)', display: 'inline-flex' }}>
            <DuckMark size={22} />
          </span>
          <span>QuackTrack</span>
        </button>

        <div style={{ display: 'flex', gap: 2, marginLeft: 12 }}>
          {items.map((i) => (
            <button
              key={i.id}
              onClick={() => onNav(i.id)}
              style={{
                padding: '8px 14px',
                fontSize: 13,
                fontWeight: 500,
                color: current === i.id ? 'var(--text)' : 'var(--text-dim)',
                borderRadius: 6,
                position: 'relative',
              }}
            >
              {i.label}
              {current === i.id && (
                <div
                  style={{
                    position: 'absolute',
                    bottom: -19,
                    left: 14,
                    right: 14,
                    height: 2,
                    background: 'var(--accent)',
                    borderRadius: 2,
                  }}
                />
              )}
            </button>
          ))}
        </div>

        <div style={{ flex: 1, maxWidth: 360, marginLeft: 'auto', position: 'relative' }}>
          <div
            style={{
              display: 'flex',
              alignItems: 'center',
              gap: 8,
              padding: '8px 12px',
              background: 'var(--bg-card)',
              border: `1px solid ${searchFocus ? 'var(--accent)' : 'var(--border)'}`,
              borderRadius: 8,
              transition: 'border-color 0.15s',
            }}
          >
            <svg
              width="14"
              height="14"
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              strokeWidth="2"
              style={{ color: 'var(--text-mute)' }}
            >
              <circle cx="11" cy="11" r="8" />
              <path d="m21 21-4.35-4.35" />
            </svg>
            <input
              placeholder="Search shows and movies…"
              value={searchQ}
              onChange={(e) => setSearchQ(e.target.value)}
              onFocus={() => setSearchFocus(true)}
              onBlur={() => setSearchFocus(false)}
              style={{
                flex: 1,
                background: 'transparent',
                border: 'none',
                outline: 'none',
                color: 'var(--text)',
                fontSize: 13,
                fontFamily: 'inherit',
              }}
            />
          </div>

          {deferredSearchQ.length >= 2 && (
            <div
              style={{
                position: 'absolute',
                top: 'calc(100% + 6px)',
                left: 0,
                right: 0,
                background: 'var(--bg-elev)',
                border: '1px solid var(--border)',
                borderRadius: 10,
                boxShadow: 'var(--shadow)',
                padding: 6,
                zIndex: 200,
              }}
            >
              {searchQuery.isLoading && (
                <div style={{ padding: 10, fontSize: 12, color: 'var(--text-dim)' }}>Searching TMDB…</div>
              )}

              {searchQuery.isError && (
                <div style={{ padding: 10, fontSize: 12, color: 'var(--text-dim)' }}>
                  Search is live now, but this request failed.
                </div>
              )}

              {!searchQuery.isLoading && !searchQuery.isError && results.length === 0 && (
                <div style={{ padding: 10, fontSize: 12, color: 'var(--text-dim)' }}>No results yet.</div>
              )}

              {results.map((result) => {
                const imageUrl = tmdbImageUrl(result.posterPath, 'w185');

                return (
                  <button
                    key={`${result.resultType}-${result.id}`}
                    onMouseDown={() => {
                      navigate(searchResultHref(result));
                      setSearchQ('');
                    }}
                    style={{
                      display: 'flex',
                      alignItems: 'center',
                      gap: 10,
                      width: '100%',
                      padding: 8,
                      borderRadius: 6,
                      textAlign: 'left',
                    }}
                  >
                    <div
                      style={{
                        width: 30,
                        height: 44,
                        borderRadius: 4,
                        flexShrink: 0,
                        overflow: 'hidden',
                        background: 'var(--bg-hover)',
                        ...(!imageUrl ? searchResultPosterStyle(result) : {}),
                      }}
                    >
                      {imageUrl ? (
                        <img
                          src={imageUrl}
                          alt={searchResultLabel(result)}
                          style={{ width: '100%', height: '100%', objectFit: 'cover', display: 'block' }}
                        />
                      ) : null}
                    </div>
                    <div style={{ flex: 1, minWidth: 0 }}>
                      <div
                        style={{
                          fontSize: 13,
                          fontWeight: 600,
                          whiteSpace: 'nowrap',
                          overflow: 'hidden',
                          textOverflow: 'ellipsis',
                        }}
                      >
                        {searchResultLabel(result)}
                      </div>
                      <div style={{ fontSize: 11, color: 'var(--text-dim)' }}>{searchResultMeta(result)}</div>
                    </div>
                    <div style={{ fontSize: 11, color: 'var(--accent)', fontWeight: 700 }}>
                      {formatRating10(result.rating10)}
                    </div>
                  </button>
                );
              })}
            </div>
          )}
        </div>

        <div style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
          <button className="btn-ghost btn" onClick={onToggleTheme} title="Toggle theme" style={{ padding: 8 }}>
            {theme === 'dark' ? (
              <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2">
                <circle cx="12" cy="12" r="4" />
                <path d="M12 2v2M12 20v2M4.93 4.93l1.41 1.41M17.66 17.66l1.41 1.41M2 12h2M20 12h2M6.34 17.66l-1.41 1.41M19.07 4.93l-1.41 1.41" />
              </svg>
            ) : (
              <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2">
                <path d="M21 12.79A9 9 0 1 1 11.21 3 7 7 0 0 0 21 12.79z" />
              </svg>
            )}
          </button>
          {meQuery.data && (
            <div ref={notificationRef} style={{ position: 'relative' }}>
              <button
                className="btn-ghost btn"
                style={{ padding: 8, position: 'relative' }}
                aria-haspopup="menu"
                aria-expanded={notificationOpen}
                aria-label="Notifications"
                title="Notifications"
                onClick={() => {
                  setMenuOpen(false);
                  setNotificationOpen((open) => !open);
                }}
              >
                <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2">
                  <path d="M6 8a6 6 0 0 1 12 0c0 7 3 9 3 9H3s3-2 3-9" />
                  <path d="M10.3 21a1.94 1.94 0 0 0 3.4 0" />
                </svg>
                {(notifications.data?.unreadCount ?? 0) > 0 && (
                  <span
                    style={{
                      position: 'absolute',
                      top: 4,
                      right: 4,
                      minWidth: 14,
                      height: 14,
                      padding: '0 3px',
                      borderRadius: 7,
                      background: 'var(--accent)',
                      color: 'var(--bg)',
                      fontSize: 9,
                      lineHeight: '14px',
                      fontWeight: 800,
                    }}
                  >
                    {Math.min(notifications.data?.unreadCount ?? 0, 9)}
                  </span>
                )}
              </button>
              {notificationOpen && (
                <NotificationDropdown
                  items={notifications.data?.content ?? []}
                  unreadCount={notifications.data?.unreadCount ?? 0}
                  loading={notifications.isLoading}
                  onShowAll={() => {
                    setNotificationOpen(false);
                    navigate('/notifications');
                  }}
                  onMarkAll={() => markAllNotificationsRead.mutate()}
                  onOpen={(item) => {
                    const href = notificationHref(item);
                    const afterRead = () => {
                      setNotificationOpen(false);
                      navigate(href);
                    };
                    if (item.readAt) {
                      afterRead();
                    } else {
                      markNotificationRead.mutate(item.id, { onSettled: afterRead });
                    }
                  }}
                />
              )}
            </div>
          )}
          {meQuery.isPending ? (
            <div style={{ width: 30, height: 30 }} />
          ) : !meQuery.data ? (
            <>
              <button className="btn btn-ghost" onClick={() => onNav('login')} style={{ padding: '6px 12px', fontSize: 13 }}>
                Log in
              </button>
              <button className="btn btn-primary" onClick={() => onNav('signup')} style={{ padding: '6px 14px', fontSize: 13 }}>
                Sign up
              </button>
            </>
          ) : (
            <div ref={menuRef} style={{ position: 'relative' }}>
              <button
                onClick={() => setMenuOpen((o) => !o)}
                style={{ display: 'inline-flex', borderRadius: '50%' }}
                aria-haspopup="menu"
                aria-expanded={menuOpen}
              >
                <Avatar
                  name={meQuery.data.username}
                  imageUrl={meQuery.data.avatarUrl}
                  hue={28}
                  size={30}
                />
              </button>
              {menuOpen && (
                <div
                  role="menu"
                  style={{
                    position: 'absolute',
                    top: 'calc(100% + 8px)',
                    right: 0,
                    minWidth: 180,
                    background: 'var(--bg-elev)',
                    border: '1px solid var(--border)',
                    borderRadius: 10,
                    boxShadow: 'var(--shadow)',
                    padding: 6,
                    zIndex: 200,
                  }}
                >
                  <div style={{ padding: '8px 10px', borderBottom: '1px solid var(--border-soft)', marginBottom: 4 }}>
                    <div style={{ fontSize: 13, fontWeight: 600 }}>{meQuery.data.username}</div>
                    <div style={{ fontSize: 11, color: 'var(--text-dim)' }}>{meQuery.data.email}</div>
                  </div>
                  <button
                    role="menuitem"
                    onClick={() => {
                      setMenuOpen(false);
                      onNav('profile');
                    }}
                    style={menuItemStyle}
                  >
                    Profile
                  </button>
                  <button
                    role="menuitem"
                    onClick={() => {
                      setMenuOpen(false);
                      navigate('/settings/account');
                    }}
                    style={menuItemStyle}
                  >
                    Account settings
                  </button>
                  <button
                    role="menuitem"
                    disabled={logoutMutation.isPending}
                    onClick={() => {
                      logoutMutation.mutate(undefined, {
                        onSettled: () => {
                          setMenuOpen(false);
                          navigate('/');
                        },
                      });
                    }}
                    style={menuItemStyle}
                  >
                    {logoutMutation.isPending ? 'Logging out…' : 'Log out'}
                  </button>
                </div>
              )}
            </div>
          )}
        </div>
      </div>
    </nav>
  );
}

const menuItemStyle: React.CSSProperties = {
  display: 'block',
  width: '100%',
  textAlign: 'left',
  padding: '8px 10px',
  borderRadius: 6,
  fontSize: 13,
  color: 'var(--text)',
};

function NotificationDropdown({
  items,
  unreadCount,
  loading,
  onOpen,
  onShowAll,
  onMarkAll,
}: {
  items: NotificationItem[];
  unreadCount: number;
  loading: boolean;
  onOpen: (item: NotificationItem) => void;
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
          disabled={unreadCount === 0}
          onClick={onMarkAll}
          style={{ color: unreadCount === 0 ? 'var(--text-mute)' : 'var(--accent)', fontSize: 11.5, fontWeight: 700, padding: 0 }}
        >
          Mark all as read
        </button>
      </div>

      {loading ? (
        <div style={{ padding: 12, color: 'var(--text-dim)', fontSize: 12 }}>Loading notifications…</div>
      ) : items.length === 0 ? (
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
              <Avatar name={item.actor.username} imageUrl={item.actor.avatarUrl} hue={28} size={30} />
              <div style={{ flex: 1, minWidth: 0 }}>
                <span style={{ display: 'block', color: 'var(--text)', fontSize: 12.5, fontWeight: item.readAt ? 500 : 700 }}>
                  {notificationLabel(item)}
                </span>
                {item.preview && (
                  <div
                    className="notification-preview"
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
                    <MarkdownContent className="notification-preview-markdown" content={item.preview} />
                  </div>
                )}
                <span style={{ display: 'block', color: 'var(--text-mute)', fontSize: 10.5, marginTop: 4 }}>
                  {timeAgo(item.createdAt)} ago
                </span>
              </div>
            </button>
          ))}
        </div>
      )}

      <button
        type="button"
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
      </button>
    </div>
  );
}
