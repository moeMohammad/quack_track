export function VerifiedBadge() {
  return (
    <span className="verified-badge" aria-label="Verified email address">
      <span className="verified-badge-icon" aria-hidden="true">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="3">
          <path d="m5 12 4 4 10-10" />
        </svg>
      </span>
      <span>Verified</span>
    </span>
  );
}
