import { lazy, Suspense, useEffect, useRef, useState } from 'react';
import { Link, useLocation, useNavigate } from 'react-router-dom';
import type { MediaSearchResult, PageId, Theme } from '../types';
import { useCatalogSearch } from '../catalog/queryHooks';
import {
  formatRating10,
  mediaImageAlt,
  searchResultHref,
  searchResultLabel,
  searchResultMeta,
  searchResultPosterStyle,
  tmdbImageDimensions,
  tmdbImageUrl,
} from '../catalog/utils';
import { useLogout, useMe } from '../auth/queryHooks';
import {
  useNotifications,
  useMarkAllNotificationsRead,
  useMarkNotificationRead,
  useUnreadNotificationCount,
} from '../notifications/queryHooks';
import {
  createEmailVerificationNotification,
  isEmailVerificationNotification,
  type DisplayNotificationItem,
} from '../notifications/emailVerification';
import { notificationHref } from '../notifications/utils';
import { VerificationEmailDialog } from '../notifications/VerificationEmailDialog';
import { HomeScreenBackButton } from '../pwa/HomeScreenBackButton';
import { pathForPage } from '../routes';
import { DuckMark } from './DuckMark';
import { Avatar } from './Avatar';
import { useDebouncedValue } from './useDebouncedValue';

const NotificationDropdown = lazy(() =>
  import('./NotificationDropdown').then(({ NotificationDropdown }) => ({ default: NotificationDropdown })),
);

interface Props {
  current: PageId;
  theme: Theme;
  onToggleTheme: () => void;
}

export function Navbar({ current, theme, onToggleTheme }: Props) {
  const location = useLocation();
  const pathname = location.pathname;
  const [searchFocusPath, setSearchFocusPath] = useState<string | null>(null);
  const [searchState, setSearchState] = useState<{ pathname: string; value: string }>({ pathname, value: '' });
  const searchFocus = searchFocusPath === pathname;
  const searchQ = searchState.pathname === pathname ? searchState.value : '';
  const setSearchFocus = (focused: boolean) => setSearchFocusPath(focused ? pathname : null);
  const setSearchQ = (value: string) => setSearchState({ pathname, value });

  const trimmedSearchQ = searchQ.trim();
  const debouncedSearchQ = useDebouncedValue(trimmedSearchQ, 220);
  const navigate = useNavigate();
  const searchQuery = useCatalogSearch(debouncedSearchQ);
  const results = (searchQuery.data?.content ?? []).filter(
    (result): result is MediaSearchResult => result.resultType === 'media',
  );

  const meQuery = useMe();
  const logoutMutation = useLogout();
  const [menuOpenPath, setMenuOpenPath] = useState<string | null>(null);
  const [notificationOpenPath, setNotificationOpenPath] = useState<string | null>(null);
  const [verificationDialogOpenPath, setVerificationDialogOpenPath] = useState<string | null>(null);
  const [mobileNavOpenPath, setMobileNavOpenPath] = useState<string | null>(null);

  const menuOpen = menuOpenPath === pathname;
  const notificationOpen = notificationOpenPath === pathname;
  const verificationDialogOpen = verificationDialogOpenPath === pathname;
  const mobileNavOpen = mobileNavOpenPath === pathname;

  const setMenuOpen = (open: boolean | ((prev: boolean) => boolean)) =>
    setMenuOpenPath((prev) => {
      const next = typeof open === 'function' ? open(prev === pathname) : open;
      return next ? pathname : null;
    });
  const setNotificationOpen = (open: boolean | ((prev: boolean) => boolean)) =>
    setNotificationOpenPath((prev) => {
      const next = typeof open === 'function' ? open(prev === pathname) : open;
      return next ? pathname : null;
    });
  const setVerificationDialogOpen = (open: boolean) => setVerificationDialogOpenPath(open ? pathname : null);
  const setMobileNavOpen = (open: boolean) => setMobileNavOpenPath(open ? pathname : null);

  const unreadQuery = useUnreadNotificationCount({ enabled: Boolean(meQuery.data) });
  const notifications = useNotifications({ enabled: Boolean(meQuery.data) && notificationOpen, size: 5 });
  const markNotificationRead = useMarkNotificationRead();
  const markAllNotificationsRead = useMarkAllNotificationsRead();
  const menuRef = useRef<HTMLDivElement>(null);
  const notificationRef = useRef<HTMLDivElement>(null);
  const emailVerificationNotification = createEmailVerificationNotification(meQuery.data);
  const serverUnreadCount = unreadQuery.data?.unreadCount ?? 0;
  const displayUnreadCount = serverUnreadCount + (emailVerificationNotification ? 1 : 0);
  const canAccessAdmin = meQuery.data?.role === 'admin' || meQuery.data?.role === 'owner';
  const isSignedOut = !meQuery.isPending && !meQuery.data;
  const notificationItems: DisplayNotificationItem[] = emailVerificationNotification
    ? [emailVerificationNotification, ...(notifications.data?.content ?? [])]
    : (notifications.data?.content ?? []);

  useEffect(() => {
    if (!menuOpen) return;
    const onMouseDown = (event: MouseEvent) => {
      if (menuRef.current && !menuRef.current.contains(event.target as Node)) {
        setMenuOpenPath(null);
      }
    };
    document.addEventListener('mousedown', onMouseDown);
    return () => document.removeEventListener('mousedown', onMouseDown);
  }, [menuOpen]);

  useEffect(() => {
    if (!notificationOpen) return;
    const onMouseDown = (event: MouseEvent) => {
      if (notificationRef.current && !notificationRef.current.contains(event.target as Node)) {
        setNotificationOpenPath(null);
      }
    };
    document.addEventListener('mousedown', onMouseDown);
    return () => document.removeEventListener('mousedown', onMouseDown);
  }, [notificationOpen]);

  useEffect(() => {
    if (!mobileNavOpen) return;
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        setMobileNavOpenPath(null);
      }
    };
    document.addEventListener('keydown', onKeyDown);
    return () => document.removeEventListener('keydown', onKeyDown);
  }, [mobileNavOpen]);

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
        { id: 'contact', label: 'Contact us' },
      ];

  const handleSearchResultOpen = (result: MediaSearchResult) => {
    navigate(searchResultHref(result));
    setSearchQ('');
    setMobileNavOpen(false);
  };

  const handleShowAllResults = () => {
    const query = trimmedSearchQ;
    if (!query) return;
    navigate(`/search?q=${encodeURIComponent(query)}`);
    setSearchQ('');
    setMobileNavOpen(false);
  };

  return (
    <nav className="navbar">
      <div className="container navbar-inner">
        <HomeScreenBackButton />
        <button
          type="button"
          className="btn btn-ghost navbar-menu-button"
          aria-label="Open navigation"
          aria-expanded={mobileNavOpen}
          onClick={() => {
            setMenuOpen(false);
            setNotificationOpen(false);
            setMobileNavOpen(true);
          }}
        >
          <MenuIcon />
        </button>
        <Link to={pathForPage('home')} className="navbar-brand">
          <span className="navbar-brand-mark">
            <DuckMark size={22} />
          </span>
          <span>QuackTrack</span>
        </Link>

        <div className="navbar-links">
          {items.map((i) => (
            <Link
              key={i.id}
              to={pathForPage(i.id)}
              className={`navbar-link${current === i.id ? ' navbar-link-active' : ''}`}
            >
              {i.label}
            </Link>
          ))}
        </div>

        <NavbarSearch
          className="navbar-search navbar-search-header"
          searchFocus={searchFocus}
          searchQ={searchQ}
          trimmedSearchQ={trimmedSearchQ}
          searchQuery={searchQuery}
          results={results}
          onFocusChange={setSearchFocus}
          onSearchChange={setSearchQ}
          onOpenResult={handleSearchResultOpen}
          onShowAll={handleShowAllResults}
        />

        <div className="navbar-actions">
          <button
            className={`btn-ghost btn navbar-theme-toggle${isSignedOut ? ' navbar-theme-toggle-signed-out' : ''}`}
            onClick={onToggleTheme}
            title="Toggle color scheme"
            aria-label="Toggle color scheme"
            style={{ padding: 8 }}
          >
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
                {displayUnreadCount > 0 && (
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
                    {Math.min(displayUnreadCount, 9)}
                  </span>
                )}
              </button>
              {notificationOpen && (
                <Suspense fallback={null}>
                  <NotificationDropdown
                    items={notificationItems}
                    canMarkAll={serverUnreadCount > 0}
                    loading={notifications.isLoading}
                    onShowAll={() => setNotificationOpen(false)}
                    onMarkAll={() => markAllNotificationsRead.mutate()}
                    onOpen={(item) => {
                      if (isEmailVerificationNotification(item)) {
                        setNotificationOpen(false);
                        setVerificationDialogOpen(true);
                        return;
                      }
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
                </Suspense>
              )}
            </div>
          )}
          {meQuery.isPending ? (
            <div style={{ width: 30, height: 30 }} />
          ) : !meQuery.data ? (
            <>
              <Link to={pathForPage('login')} className="btn btn-ghost navbar-header-auth" style={{ padding: '6px 12px', fontSize: 13 }}>
                Log in
              </Link>
              <Link to={pathForPage('signup')} className="btn btn-primary navbar-header-auth navbar-phone-signup" style={{ padding: '6px 14px', fontSize: 13 }}>
                Sign up
              </Link>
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
                  eager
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
                  <Link
                    role="menuitem"
                    to={pathForPage('profile')}
                    onClick={() => setMenuOpen(false)}
                    style={menuItemStyle}
                  >
                    Profile
                  </Link>
                  <Link
                    role="menuitem"
                    to={pathForPage('settings')}
                    onClick={() => setMenuOpen(false)}
                    style={menuItemStyle}
                  >
                    Account settings
                  </Link>
                  {canAccessAdmin && (
                    <Link
                      role="menuitem"
                      to={pathForPage('admin')}
                      onClick={() => setMenuOpen(false)}
                      style={menuItemStyle}
                    >
                      Admin dashboard
                    </Link>
                  )}
                  <Link
                    role="menuitem"
                    to={pathForPage('contact')}
                    onClick={() => setMenuOpen(false)}
                    style={menuItemStyle}
                  >
                    Contact us
                  </Link>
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
      {mobileNavOpen && (
        <>
          <div
            className="navbar-drawer-backdrop"
            role="presentation"
            onMouseDown={() => setMobileNavOpen(false)}
          />
          <div className="navbar-drawer" role="dialog" aria-modal="true" aria-label="Navigation">
            <div className="navbar-drawer-head">
              <Link to={pathForPage('home')} className="navbar-brand" onClick={() => setMobileNavOpen(false)}>
                <span className="navbar-brand-mark">
                  <DuckMark size={22} />
                </span>
                <span>QuackTrack</span>
              </Link>
              <button
                type="button"
                className="btn btn-ghost"
                aria-label="Close navigation"
                onClick={() => setMobileNavOpen(false)}
                style={{ width: 34, height: 34, padding: 0, justifyContent: 'center' }}
              >
                <CloseIcon />
              </button>
            </div>

            <NavbarSearch
              className="navbar-search navbar-drawer-search"
              searchFocus={searchFocus}
              searchQ={searchQ}
              trimmedSearchQ={trimmedSearchQ}
              searchQuery={searchQuery}
              results={results}
              onFocusChange={setSearchFocus}
              onSearchChange={setSearchQ}
              onOpenResult={handleSearchResultOpen}
              onShowAll={handleShowAllResults}
            />

            <div className="navbar-drawer-links">
              {items.map((i) => (
                <Link
                  key={i.id}
                  to={pathForPage(i.id)}
                  onClick={() => setMobileNavOpen(false)}
                  className={`navbar-drawer-link${current === i.id ? ' navbar-drawer-link-active' : ''}`}
                >
                  {i.label}
                </Link>
              ))}
            </div>

            {!meQuery.isPending && !meQuery.data && (
              <div className="navbar-drawer-actions">
                <Link to={pathForPage('login')} className="btn btn-ghost" onClick={() => setMobileNavOpen(false)}>
                  Log in
                </Link>
                <Link to={pathForPage('signup')} className="btn btn-primary" onClick={() => setMobileNavOpen(false)}>
                  Sign up
                </Link>
              </div>
            )}
          </div>
        </>
      )}
      {verificationDialogOpen && meQuery.data && (
        <VerificationEmailDialog
          email={meQuery.data.email}
          onClose={() => setVerificationDialogOpen(false)}
        />
      )}
    </nav>
  );
}

const MAX_DROPDOWN_RESULTS = 6;

function NavbarSearch({
  className,
  searchFocus,
  searchQ,
  trimmedSearchQ,
  searchQuery,
  results,
  onFocusChange,
  onSearchChange,
  onOpenResult,
  onShowAll,
}: {
  className: string;
  searchFocus: boolean;
  searchQ: string;
  trimmedSearchQ: string;
  searchQuery: ReturnType<typeof useCatalogSearch>;
  results: MediaSearchResult[];
  onFocusChange: (focused: boolean) => void;
  onSearchChange: (value: string) => void;
  onOpenResult: (result: MediaSearchResult) => void;
  onShowAll: () => void;
}) {
  const visibleResults = results.slice(0, MAX_DROPDOWN_RESULTS);
  return (
    <div className={className}>
      <div className={`navbar-search-box${searchFocus ? ' navbar-search-box-focused' : ''}`}>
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
          className="navbar-search-input"
          placeholder="Search shows and movies…"
          value={searchQ}
          onChange={(e) => onSearchChange(e.target.value)}
          onFocus={() => onFocusChange(true)}
          onBlur={() => onFocusChange(false)}
        />
      </div>

      {trimmedSearchQ.length >= 2 && (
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
            zIndex: 260,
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

          {visibleResults.map((result) => {
            const imageUrl = tmdbImageUrl(result.posterPath, 'w92');
            const imageDimensions = tmdbImageDimensions('w92', 'poster');

            return (
              <button
                key={`${result.resultType}-${result.id}`}
                onMouseDown={() => onOpenResult(result)}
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
                      alt={mediaImageAlt(searchResultLabel(result), result.mediaType)}
                      width={imageDimensions.width}
                      height={imageDimensions.height}
                      loading="lazy"
                      decoding="async"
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

          {!searchQuery.isLoading && !searchQuery.isError && results.length > 0 && (
            <button
              type="button"
              onMouseDown={onShowAll}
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
              Show all results
            </button>
          )}
        </div>
      )}
    </div>
  );
}

function MenuIcon() {
  return (
    <span className="navbar-menu-lines" aria-hidden="true">
      <span className="navbar-menu-line" />
      <span className="navbar-menu-line" />
      <span className="navbar-menu-line" />
    </span>
  );
}

function CloseIcon() {
  return (
    <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2">
      <path d="M18 6 6 18M6 6l12 12" />
    </svg>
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
