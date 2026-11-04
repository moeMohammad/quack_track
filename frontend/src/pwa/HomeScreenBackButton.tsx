import { useLocation, useNavigate } from 'react-router-dom';
import { isIosHomeScreenApp } from './platform';

// The Home Screen app has no browser toolbar, and iOS has no system back button.
export function HomeScreenBackButton() {
  const navigate = useNavigate();
  useLocation(); // Re-render on navigation so the history position below stays current.

  // React Router records its position in the history stack as `idx`.
  const historyIndex = (window.history.state as { idx?: number } | null)?.idx ?? 0;
  if (!isIosHomeScreenApp() || historyIndex < 1) {
    return null;
  }

  return (
    <button
      type="button"
      className="btn btn-ghost navbar-back-button"
      aria-label="Go back"
      onClick={() => navigate(-1)}
    >
      <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" aria-hidden="true">
        <path d="m15 18-6-6 6-6" />
      </svg>
    </button>
  );
}
