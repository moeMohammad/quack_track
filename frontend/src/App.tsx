import { useEffect, useRef, useState } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import { HelmetProvider } from 'react-helmet-async';
import { Link, Navigate, Route, Routes, useLocation, useNavigate, useParams } from 'react-router-dom';
import type { PageId, Theme } from './types';
import { Navbar } from './components/Navbar';
import { DuckMark } from './components/DuckMark';
import { HomePage } from './pages/HomePage';
import { ProfilePage, type ProfileTab } from './pages/ProfilePage';
import { BrowsePage } from './pages/BrowsePage';
import { MediaPage } from './pages/MediaPage';
import { EpisodePage } from './pages/EpisodePage';
import { PersonPage } from './pages/PersonPage';
import { LoginPage } from './pages/LoginPage';
import { SignupPage } from './pages/SignupPage';
import { ForgotPasswordPage } from './pages/ForgotPasswordPage';
import { ResetPasswordPage } from './pages/ResetPasswordPage';
import { AboutPage } from './pages/AboutPage';
import { ContactPage } from './pages/ContactPage';
import { PrivacyPage } from './pages/PrivacyPage';
import { TermsPage } from './pages/TermsPage';
import { AccountSettingsPage } from './pages/AccountSettingsPage';
import { SocialPage } from './pages/SocialPage';
import { PostPage } from './pages/PostPage';
import { ReviewPage } from './pages/ReviewPage';
import { NotificationsPage } from './pages/NotificationsPage';
import { CollectionPage } from './collections/CollectionPage';
import { AdminShell } from './admin/AdminShell';
import { useMe } from './auth/queryHooks';
import { buildCollectionHref, buildUserHref, buildUserTabHref } from './routing/seoUrls';

const STORAGE_THEME = 'qt-theme';
const ACCENT_HUE = 60;
const ACCENT_CHROMA = 0.15;

type EmailVerificationStatus = 'success' | 'failed' | null;

function emailVerificationStatusForSearch(search: string): EmailVerificationStatus {
  const status = new URLSearchParams(search).get('emailVerification');
  return status === 'success' || status === 'failed' ? status : null;
}

function pageForPath(pathname: string): PageId {
  if (pathname === '/about' || pathname === '/contact' || pathname === '/terms' || pathname === '/privacy') return 'legal';
  if (pathname.startsWith('/settings')) return 'settings';
  if (pathname.startsWith('/profile/shows')) return 'shows';
  if (pathname.startsWith('/profile/movies')) return 'movies';
  if (pathname === '/profile' || pathname.startsWith('/profile/')) return 'profile';
  if (pathname.startsWith('/u/') || pathname.startsWith('/user/')) return 'profile';
  if (pathname === '/browse') return 'browse';
  if (pathname === '/social') return 'social';
  if (pathname.startsWith('/admin')) return 'admin';
  if (pathname === '/notifications') return 'notifications';
  if (pathname === '/login' || pathname === '/forgot-password' || pathname === '/reset-password') return 'login';
  if (pathname === '/signup') return 'signup';
  if (pathname.startsWith('/posts/')) return 'social';
  if (pathname.startsWith('/reviews/')) return 'social';
  if (
    pathname.startsWith('/media/') ||
    pathname.startsWith('/movie/') ||
    pathname.startsWith('/tv/') ||
    pathname.startsWith('/people/')
  ) return 'browse';
  return 'home';
}

function pathForPage(page: PageId) {
  switch (page) {
    case 'profile':
      return '/profile';
    case 'browse':
      return '/browse';
    case 'shows':
      return '/profile/shows';
    case 'movies':
      return '/profile/movies';
    case 'social':
      return '/social';
    case 'admin':
      return '/admin';
    case 'notifications':
      return '/notifications';
    case 'login':
      return '/login';
    case 'signup':
      return '/signup';
    case 'legal':
      return '/about';
    case 'settings':
      return '/settings/account';
    case 'home':
    default:
      return '/';
  }
}

function ProfileTabRoute({ onNav, requireAuth }: { onNav: (page: PageId) => void; requireAuth?: boolean }) {
  const { tab } = useParams<{ tab?: string }>();
  const node = <ProfilePage onNav={onNav} tab={tab as ProfileTab | undefined} />;
  return requireAuth ? <RequireAuth>{node}</RequireAuth> : node;
}

function UserProfileRoute({ onNav }: { onNav: (page: PageId) => void }) {
  const { username, tab } = useParams<{ username: string; tab?: string }>();
  return <ProfilePage onNav={onNav} username={username} tab={tab as ProfileTab | undefined} />;
}

function LegacyUserProfileRoute() {
  const { username, tab } = useParams<{ username: string; tab?: string }>();
  if (!username) {
    return <Navigate to="/browse" replace />;
  }
  return <Navigate to={tab ? buildUserTabHref(username, tab) : buildUserHref(username)} replace />;
}

function LegacyCollectionRoute() {
  const { username, collectionSlug } = useParams<{ username: string; collectionSlug: string }>();
  if (!username || !collectionSlug) {
    return <Navigate to="/browse" replace />;
  }
  return <Navigate to={buildCollectionHref(username, collectionSlug)} replace />;
}

function RequireAuth({ children }: { children: React.ReactElement }) {
  const me = useMe();
  if (me.isLoading) {
    return null;
  }
  if (!me.data) {
    return <Navigate to="/browse" replace />;
  }
  return children;
}

function RequireAdmin({ children }: { children: React.ReactElement }) {
  const me = useMe();
  if (me.isLoading) {
    return null;
  }
  if (!me.data) {
    return <Navigate to="/browse" replace />;
  }
  if (me.data.role !== 'admin' && me.data.role !== 'owner') {
    return <Navigate to="/" replace />;
  }
  return children;
}

function App() {
  const location = useLocation();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const meQuery = useMe();
  const emailVerificationRefreshStarted = useRef(false);
  const emailVerificationStatus = emailVerificationStatusForSearch(location.search);
  const [theme, setTheme] = useState<Theme>(() => {
    const stored = localStorage.getItem(STORAGE_THEME);
    return stored === 'light' ? 'light' : 'dark';
  });

  useEffect(() => {
    window.scrollTo(0, 0);
  }, [location.pathname]);

  useEffect(() => {
    if (emailVerificationStatus !== 'success') {
      emailVerificationRefreshStarted.current = false;
      return;
    }
    if (emailVerificationRefreshStarted.current || meQuery.isFetching) {
      return;
    }
    emailVerificationRefreshStarted.current = true;
    void queryClient.invalidateQueries({ queryKey: ['auth', 'me'] });
  }, [emailVerificationStatus, meQuery.isFetching, queryClient]);

  useEffect(() => {
    document.documentElement.setAttribute('data-theme', theme);
    localStorage.setItem(STORAGE_THEME, theme);
    const root = document.documentElement;
    const L = theme === 'dark' ? 75 : 62;
    root.style.setProperty('--accent', `oklch(${L}% ${ACCENT_CHROMA} ${ACCENT_HUE})`);
    root.style.setProperty('--accent-soft', `oklch(${Math.min(L + 12, 92)}% ${ACCENT_CHROMA * 0.8} ${ACCENT_HUE})`);
    root.style.setProperty('--accent-deep', `oklch(${L - 15}% ${ACCENT_CHROMA} ${ACCENT_HUE})`);
  }, [theme]);

  const toggleTheme = () => setTheme((t) => (t === 'dark' ? 'light' : 'dark'));
  const nav = (page: PageId) => navigate(pathForPage(page));
  const currentPage = pageForPath(location.pathname);

  return (
    <HelmetProvider>
    <div>
      <Navbar current={currentPage} onNav={nav} theme={theme} onToggleTheme={toggleTheme} />
      <EmailVerificationStatusBanner status={emailVerificationStatus} />
      <Routes>
        <Route
          path="/"
          element={
            <RequireAuth>
              <HomePage onNav={nav} />
            </RequireAuth>
          }
        />
        <Route
          path="/profile"
          element={
            <RequireAuth>
              <ProfilePage onNav={nav} />
            </RequireAuth>
          }
        />
        <Route path="/profile/:tab" element={<ProfileTabRoute onNav={nav} requireAuth />} />
        <Route path="/user/:username" element={<UserProfileRoute onNav={nav} />} />
        <Route path="/user/:username/collection/:collectionSlug" element={<CollectionPage />} />
        <Route path="/user/:username/:tab" element={<UserProfileRoute onNav={nav} />} />
        <Route path="/u/:username" element={<LegacyUserProfileRoute />} />
        <Route path="/u/:username/collections/:collectionSlug" element={<LegacyCollectionRoute />} />
        <Route path="/u/:username/:tab" element={<LegacyUserProfileRoute />} />
        <Route path="/shows" element={<Navigate to="/profile/shows" replace />} />
        <Route path="/movies" element={<Navigate to="/profile/movies" replace />} />
        <Route path="/browse" element={<BrowsePage />} />
        <Route path="/social" element={<SocialPage onNav={nav} />} />
        <Route path="/posts/:postId" element={<PostPage />} />
        <Route path="/reviews/:reviewId" element={<ReviewPage />} />
        <Route
          path="/notifications"
          element={
            <RequireAuth>
              <NotificationsPage />
            </RequireAuth>
          }
        />
        <Route
          path="/admin/*"
          element={
            <RequireAdmin>
              <AdminShell />
            </RequireAdmin>
          }
        />
        <Route
          path="/tv/:mediaSlug/season/:seasonNumber/episode/:episodeSlug"
          element={<EpisodePage mediaTypeOverride="tv" />}
        />
        <Route path="/movie/:mediaSlug" element={<MediaPage mediaTypeOverride="movie" />} />
        <Route path="/tv/:mediaSlug" element={<MediaPage mediaTypeOverride="tv" />} />
        <Route path="/media/:mediaType/:tmdbId" element={<MediaPage />} />
        <Route
          path="/media/:mediaType/:tmdbId/seasons/:seasonNumber/episodes/:episodeNumber"
          element={<EpisodePage />}
        />
        <Route path="/people/:personId" element={<PersonPage />} />
        <Route path="/login" element={<LoginPage />} />
        <Route path="/signup" element={<SignupPage />} />
        <Route path="/forgot-password" element={<ForgotPasswordPage />} />
        <Route path="/reset-password" element={<ResetPasswordPage />} />
        <Route path="/about" element={<AboutPage />} />
        <Route path="/contact" element={<ContactPage />} />
        <Route path="/privacy" element={<PrivacyPage />} />
        <Route path="/terms" element={<TermsPage />} />
        <Route
          path="/settings/account"
          element={
            <RequireAuth>
              <AccountSettingsPage />
            </RequireAuth>
          }
        />
        <Route path="*" element={<Navigate to="/" replace />} />
      </Routes>

      <footer
        style={{
          borderTop: '1px solid var(--border-soft)',
          padding: '28px 0',
          marginTop: 40,
          color: 'var(--text-mute)',
          fontSize: 12,
        }}
      >
        <div className="container footer-inner">
          <div className="footer-brand">
            <span style={{ color: 'var(--accent)', display: 'inline-flex' }}>
              <DuckMark size={14} />
            </span>
            <span>QuackTrack · 2026</span>
          </div>
          <div className="footer-links">
            <Link to="/about" style={footerLinkStyle}>About</Link>
            <Link to="/contact" style={footerLinkStyle}>Contact</Link>
            <Link to="/terms" style={footerLinkStyle}>Terms</Link>
            <Link to="/privacy" style={footerLinkStyle}>Privacy</Link>
          </div>
        </div>
      </footer>
    </div>
    </HelmetProvider>
  );
}

function EmailVerificationStatusBanner({ status }: { status: EmailVerificationStatus }) {
  if (!status) {
    return null;
  }

  const success = status === 'success';

  return (
    <div
      className={`email-verification-status email-verification-status-${status}`}
      role={success ? 'status' : 'alert'}
    >
      <strong>{success ? 'Email verified' : 'Verification link is invalid or expired'}</strong>
      <span>
        {success
          ? 'Your account is now marked Verified.'
          : 'Request a new verification email from the notification in your account.'}
      </span>
    </div>
  );
}

const footerLinkStyle: React.CSSProperties = {
  color: 'var(--text-mute)',
  textDecoration: 'none',
};

export default App;
