import { useEffect, useState } from 'react';
import { Navigate, Route, Routes, useLocation, useNavigate, useParams } from 'react-router-dom';
import type { PageId, Theme } from './types';
import { Navbar } from './components/Navbar';
import { DuckMark } from './components/DuckMark';
import { HomePage } from './pages/HomePage';
import { ProfilePage } from './pages/ProfilePage';
import { BrowsePage } from './pages/BrowsePage';
import { ShowsListPage, MoviesListPage } from './pages/MyListPage';
import { MediaPage } from './pages/MediaPage';
import { PersonPage } from './pages/PersonPage';
import { LoginPage } from './pages/LoginPage';
import { SignupPage } from './pages/SignupPage';
import { SocialPage } from './pages/SocialPage';
import { useMe } from './auth/queryHooks';

const STORAGE_THEME = 'qt-theme';
const ACCENT_HUE = 60;
const ACCENT_CHROMA = 0.15;

function pageForPath(pathname: string): PageId {
  if (pathname === '/profile') return 'profile';
  if (pathname === '/browse') return 'browse';
  if (pathname === '/shows') return 'shows';
  if (pathname === '/movies') return 'movies';
  if (pathname === '/social') return 'social';
  if (pathname === '/login') return 'login';
  if (pathname === '/signup') return 'signup';
  if (pathname.startsWith('/media/') || pathname.startsWith('/people/')) return 'browse';
  return 'home';
}

function pathForPage(page: PageId) {
  switch (page) {
    case 'profile':
      return '/profile';
    case 'browse':
      return '/browse';
    case 'shows':
      return '/shows';
    case 'movies':
      return '/movies';
    case 'social':
      return '/social';
    case 'login':
      return '/login';
    case 'signup':
      return '/signup';
    case 'home':
    default:
      return '/';
  }
}

function UserProfileRoute({ onNav }: { onNav: (page: PageId) => void }) {
  const { username } = useParams<{ username: string }>();
  return <ProfilePage onNav={onNav} username={username} />;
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

function App() {
  const location = useLocation();
  const navigate = useNavigate();
  const [theme, setTheme] = useState<Theme>(() => {
    const stored = localStorage.getItem(STORAGE_THEME);
    return stored === 'dark' ? 'dark' : 'light';
  });

  useEffect(() => {
    window.scrollTo(0, 0);
  }, [location.pathname]);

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
    <div>
      <Navbar current={currentPage} onNav={nav} theme={theme} onToggleTheme={toggleTheme} />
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
        <Route path="/u/:username" element={<UserProfileRoute onNav={nav} />} />
        <Route
          path="/shows"
          element={
            <RequireAuth>
              <ShowsListPage onNav={nav} />
            </RequireAuth>
          }
        />
        <Route
          path="/movies"
          element={
            <RequireAuth>
              <MoviesListPage onNav={nav} />
            </RequireAuth>
          }
        />
        <Route path="/browse" element={<BrowsePage />} />
        <Route path="/social" element={<SocialPage onNav={nav} />} />
        <Route path="/media/:mediaType/:tmdbId" element={<MediaPage />} />
        <Route path="/people/:personId" element={<PersonPage />} />
        <Route path="/login" element={<LoginPage />} />
        <Route path="/signup" element={<SignupPage />} />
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
        <div
          className="container"
          style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}
        >
          <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
            <span style={{ color: 'var(--accent)', display: 'inline-flex' }}>
              <DuckMark size={14} />
            </span>
            <span>QuackTrack · 2026</span>
          </div>
          <div style={{ display: 'flex', gap: 18 }}>
            <span>About</span>
            <span>API</span>
            <span>Terms</span>
            <span>Privacy</span>
          </div>
        </div>
      </footer>
    </div>
  );
}

export default App;
