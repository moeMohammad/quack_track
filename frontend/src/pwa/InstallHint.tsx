import { useState } from 'react';
import { canAddToHomeScreenFromSafari } from './platform';

const STORAGE_DISMISSED = 'qt-install-hint-dismissed';

function wasDismissed() {
  try {
    return localStorage.getItem(STORAGE_DISMISSED) !== null;
  } catch {
    return false;
  }
}

function rememberDismissal() {
  try {
    localStorage.setItem(STORAGE_DISMISSED, '1');
  } catch {
    // Storage unavailable; the hint returns on the next visit.
  }
}

// iOS never prompts people to install a web app, so the steps have to come from us.
export function InstallHint() {
  const [visible, setVisible] = useState(() => canAddToHomeScreenFromSafari() && !wasDismissed());

  if (!visible) {
    return null;
  }

  return (
    <aside className="install-hint" aria-label="Install QuackTrack">
      <ShareIcon />
      <p>
        <strong>Add QuackTrack to your Home Screen.</strong>{' '}
        In Safari's Share menu, choose Add to Home Screen.
      </p>
      <button
        type="button"
        className="btn btn-ghost install-hint-dismiss"
        aria-label="Dismiss"
        onClick={() => {
          rememberDismissal();
          setVisible(false);
        }}
      >
        <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" aria-hidden="true">
          <path d="M18 6 6 18M6 6l12 12" />
        </svg>
      </button>
    </aside>
  );
}

function ShareIcon() {
  return (
    <svg className="install-hint-icon" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" aria-hidden="true">
      <path d="M12 15V3M8 7l4-4 4 4" />
      <path d="M8 11H6v10h12V11h-2" />
    </svg>
  );
}
