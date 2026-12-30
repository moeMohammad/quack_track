import { Suspense, useEffect, useState, type ComponentProps } from 'react';
import { Link, Navigate, Route, Routes, useLocation, useNavigate, useParams } from 'react-router-dom';
import type { PageId, Theme } from './types';
import { Navbar } from './components/Navbar';
import { DuckMark } from './components/DuckMark';
import { ErrorBoundary } from './components/ErrorBoundary';
import { LoadError } from './components/LoadError';
import type { ProfileTab } from './pages/ProfilePage';
import { useMe } from './auth/queryHooks';
import { warmCsrfToken } from './api/client';
import { usePrefetchBrowseCatalog, usePrefetchMediaDetail } from './catalog/queryHooks';
import { lazyPage } from './routing/lazyPage';
import { buildCollectionHref, buildUserHref, buildUserTabHref, parseIdSlug } from './routing/seoUrls';
import { pathForPage } from './routes';

const HomePage = lazyPage(() => import('./pages/HomePage').then(({ HomePage }) => HomePage), RouteFallback);
const ProfilePage = lazyPage(() => import('./pages/ProfilePage').then(({ ProfilePage }) => ProfilePage), RouteFallback);
const BrowsePage = lazyPage(() => import('./pages/BrowsePage').then(({ BrowsePage }) => BrowsePage), RouteFallback);
const SearchResultsPage = lazyPage(() => import('./pages/SearchResultsPage').then(({ SearchResultsPage }) => SearchResultsPage), RouteFallback);
const MediaPage = lazyPage(() => import('./pages/MediaPage').then(({ MediaPage }) => MediaPage), RouteFallback);
const EpisodePage = lazyPage(() => import('./pages/EpisodePage').then(({ EpisodePage }) => EpisodePage), RouteFallback);
const PersonPage = lazyPage(() => import('./pages/PersonPage').then(({ PersonPage }) => PersonPage), RouteFallback);
const LoginPage = lazyPage(() => import('./pages/LoginPage').then(({ LoginPage }) => LoginPage), RouteFallback);
const SignupPage = lazyPage(() => import('./pages/SignupPage').then(({ SignupPage }) => SignupPage), RouteFallback);
const ForgotPasswordPage = lazyPage(() => import('./pages/ForgotPasswordPage').then(({ ForgotPasswordPage }) => ForgotPasswordPage), RouteFallback);
const ResetPasswordPage = lazyPage(() => import('./pages/ResetPasswordPage').then(({ ResetPasswordPage }) => ResetPasswordPage), RouteFallback);
const AboutPage = lazyPage(() => import('./pages/AboutPage').then(({ AboutPage }) => AboutPage), RouteFallback);
const ContactPage = lazyPage(() => import('./pages/ContactPage').then(({ ContactPage }) => ContactPage), RouteFallback);
const PrivacyPage = lazyPage(() => import('./pages/PrivacyPage').then(({ PrivacyPage }) => PrivacyPage), RouteFallback);
const TermsPage = lazyPage(() => import('./pages/TermsPage').then(({ TermsPage }) => TermsPage), RouteFallback);
const AccountSettingsPage = lazyPage(() => import('./pages/AccountSettingsPage').then(({ AccountSettingsPage }) => AccountSettingsPage), RouteFallback);
const SocialPage = lazyPage(() => import('./pages/SocialPage').then(({ SocialPage }) => SocialPage), RouteFallback);
const PostPage = lazyPage(() => import('./pages/PostPage').then(({ PostPage }) => PostPage), RouteFallback);
const ReviewPage = lazyPage(() => import('./pages/ReviewPage').then(({ ReviewPage }) => ReviewPage), RouteFallback);
const NotificationsPage = lazyPage(() => import('./pages/NotificationsPage').then(({ NotificationsPage }) => NotificationsPage), RouteFallback);
const CollectionPage = lazyPage(() => import('./collections/CollectionPage').then(({ CollectionPage }) => CollectionPage), RouteFallback);
const AdminShell = lazyPage(() => import('./admin/AdminShell').then(({ AdminShell }) => AdminShell), RouteFallback);
const NotFoundPage = lazyPage(() => import('./pages/NotFoundPage').then(({ NotFoundPage }) => NotFoundPage), RouteFallback);

const STORAGE_THEME = 'qt-theme';

type EmailVerificationStatus = 'success' | 'failed' | 'error' | null;

const EMAIL_VERIFICATION_MESSAGES = {
  success: {
    title: 'Email verified',
    detail: 'Your account is now marked Verified.',
  },
  failed: {
    title: 'Verification link is invalid or expired',
    detail: 'Request a new verification email from the notification in your account.',
  },
  error: {
    title: "We couldn't verify your email",
    detail: 'Something went wrong on our side. Please try the link again in a few minutes.',
  },
};

function emailVerificationStatusForSearch(search: string): EmailVerificationStatus {
  const status = new URLSearchParams(search).get('emailVerification');
  return status === 'success' || status === 'failed' || status === 'error' ? status : null;
}

function pageForPath(pathname: string): PageId | null {
  if (pathname === '/contact') return 'contact';
  if (pathname.startsWith('/profile/shows')) return 'shows';
  if (pathname.startsWith('/profile/movies')) return 'movies';
  if (pathname === '/profile' || pathname.startsWith('/profile/')) return 'profile';
  if (pathname.startsWith('/u/') || pathname.startsWith('/user/')) return 'profile';
  if (pathname === '/browse' || pathname === '/search') return 'browse';
  if (pathname === '/social') return 'social';
  if (pathname.startsWith('/posts/')) return 'social';
  if (pathname.startsWith('/reviews/')) return 'social';
  if (
    pathname.startsWith('/media/') ||
    pathname.startsWith('/movie/') ||
    pathname.startsWith('/tv/') ||
    pathname.startsWith('/people/')
  ) return 'browse';
  return pathname === '/' ? 'home' : null;
}

function ProfileTabRoute({ onNav }: { onNav: (page: PageId) => void }) {
  const { tab } = useParams<{ tab?: string }>();
  return (
    <RequireAuth>
      <ProfilePage onNav={onNav} tab={tab as ProfileTab | undefined} />
    </RequireAuth>
  );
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

// These two start the page's main API calls while its chunk is still loading.
function BrowseRoute() {
  usePrefetchBrowseCatalog();
  return <BrowsePage />;
}

function MediaRoute(props: ComponentProps<typeof MediaPage>) {
  const { mediaSlug } = useParams<{ mediaSlug: string }>();
  usePrefetchMediaDetail(
    props.mediaTypeOverride ?? null,
    parseIdSlug(mediaSlug)?.id ?? null,
    props.mediaVariantOverride,
  );
  return <MediaPage {...props} />;
}

function RootRoute({ onNav }: { onNav: (page: PageId) => void }) {
  const me = useMe();
  useEffect(() => {
    if (me.isLoading) {
      void BrowsePage.preload();
      void HomePage.preload();
    }
  }, [me.isLoading]);
  if (me.isLoading) {
    return <RouteFallback />;
  }
  if (!me.data) {
    return <BrowseRoute />;
  }
  return <HomePage onNav={onNav} />;
}

function RequireAuth({ children }: { children: React.ReactElement }) {
  const me = useMe();
  if (me.isPending) {
    return <RouteFallback />;
  }
  if (me.isLoadingError) {
    return null;
  }
  if (!me.data) {
    return <Navigate to="/browse" replace />;
  }
  return children;
}

function RequireAdmin({ children }: { children: React.ReactElement }) {
  const me = useMe();
  if (me.data && me.data.role !== 'admin' && me.data.role !== 'owner') {
    return <Navigate to="/" replace />;
  }
  return <RequireAuth>{children}</RequireAuth>;
}

function App() {
  const location = useLocation();
  const navigate = useNavigate();
  const meQuery = useMe();
  const emailVerificationStatus = emailVerificationStatusForSearch(location.search);
  const [theme, setTheme] = useState<Theme>(() => {
    try {
      return localStorage.getItem(STORAGE_THEME) === 'light' ? 'light' : 'dark';
    } catch {
      return 'dark';
    }
  });

  useEffect(() => {
    window.scrollTo(0, 0);
  }, [location.pathname]);

  useEffect(() => {
    document.documentElement.setAttribute('data-theme', theme);
    try {
      localStorage.setItem(STORAGE_THEME, theme);
    } catch {
      // Storage can be blocked; the theme then lasts until the page is reloaded.
    }
  }, [theme]);

  useEffect(() => {
    if (!meQuery.data) {
      return;
    }
    if (typeof window.requestIdleCallback === 'function') {
      const id = window.requestIdleCallback(() => warmCsrfToken());
      return () => window.cancelIdleCallback(id);
    }
    const timer = globalThis.setTimeout(() => warmCsrfToken(), 250);
    return () => globalThis.clearTimeout(timer);
  }, [meQuery.data]);

  const toggleTheme = () => setTheme((t) => (t === 'dark' ? 'light' : 'dark'));
  const nav = (page: PageId) => navigate(pathForPage(page));
  const currentPage = pageForPath(location.pathname);

  return (
    <div>
      <Navbar current={currentPage} theme={theme} onToggleTheme={toggleTheme} />
      <EmailVerificationStatusBanner status={emailVerificationStatus} />
      {meQuery.isLoadingError && (
        <div className="container" style={{ paddingTop: 20 }}>
          <LoadError message="Could not load your account." onRetry={() => void meQuery.refetch()} />
        </div>
      )}
      <ErrorBoundary resetKey={location.pathname}>
      <Suspense fallback={<RouteFallback />}>
      <Routes>
        <Route
          path="/"
          element={<RootRoute onNav={nav} />}
        />
        <Route path="/profile" element={<ProfileTabRoute onNav={nav} />} />
        <Route path="/profile/:tab" element={<ProfileTabRoute onNav={nav} />} />
        <Route path="/user/:username" element={<UserProfileRoute onNav={nav} />} />
        <Route path="/user/:username/collection/:collectionSlug" element={<CollectionPage />} />
        <Route path="/user/:username/:tab" element={<UserProfileRoute onNav={nav} />} />
        <Route path="/u/:username" element={<LegacyUserProfileRoute />} />
        <Route path="/u/:username/collections/:collectionSlug" element={<LegacyCollectionRoute />} />
        <Route path="/u/:username/:tab" element={<LegacyUserProfileRoute />} />
        <Route path="/shows" element={<Navigate to="/profile/shows" replace />} />
        <Route path="/movies" element={<Navigate to="/profile/movies" replace />} />
        <Route path="/browse" element={<BrowseRoute />} />
        <Route path="/search" element={<SearchResultsPage />} />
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
          path="/tv/:mediaSlug/specials/episode/:episodeSlug"
          element={<EpisodePage mediaTypeOverride="tv" mediaVariantOverride="specials" />}
        />
        <Route
          path="/tv/:mediaSlug/season/:seasonNumber/episode/:episodeSlug"
          element={<EpisodePage mediaTypeOverride="tv" />}
        />
        <Route path="/movie/:mediaSlug" element={<MediaRoute mediaTypeOverride="movie" />} />
        <Route path="/tv/:mediaSlug/specials" element={<MediaRoute mediaTypeOverride="tv" mediaVariantOverride="specials" />} />
        <Route path="/tv/:mediaSlug" element={<MediaRoute mediaTypeOverride="tv" />} />
        <Route path="/media/:mediaType/:tmdbId" element={<MediaRoute />} />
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
        <Route path="*" element={<NotFoundPage />} />
      </Routes>
      </Suspense>
      </ErrorBoundary>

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
  );
}

function RouteFallback() {
  return (
    <main className="container page-shell" style={{ minHeight: '70vh', color: 'var(--text-dim)', fontSize: 13 }}>
      Loading…
    </main>
  );
}

function EmailVerificationStatusBanner({ status }: { status: EmailVerificationStatus }) {
  if (!status) {
    return null;
  }

  const { title, detail } = EMAIL_VERIFICATION_MESSAGES[status];

  return (
    <div
      className={`email-verification-status email-verification-status-${status}`}
      role={status === 'success' ? 'status' : 'alert'}
    >
      <strong>{title}</strong>
      <span>{detail}</span>
    </div>
  );
}

const footerLinkStyle: React.CSSProperties = {
  color: 'var(--text-mute)',
  textDecoration: 'none',
};

export default App;
