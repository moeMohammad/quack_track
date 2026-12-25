// Cloudflare challenges API calls from browsers whose cf_clearance cookie has
// expired (a tab left open past the challenge passage). That challenge
// response carries no CORS headers, so fetch() rejects with a TypeError that
// looks exactly like a network failure. A same-origin request is challenged
// under the same cookie and its headers are readable, so probe one to tell
// the two apart, then reload so the visitor passes the page challenge again.
const PROBE_PATH = '/favicon.svg';
const RELOAD_STAMP_KEY = 'challenge-reload-at';
const RELOAD_COOLDOWN_MS = 60_000;

let probePromise: Promise<boolean> | null = null;

export async function recoverFromExpiredClearance(
  reload: () => void = () => window.location.reload(),
): Promise<boolean> {
  if (!(await isClearanceExpired())) {
    return false;
  }
  // Reloading would discard a draft; the caller surfaces an error asking the
  // visitor to reload instead.
  if (!hasUnsavedInput() && markReload(RELOAD_STAMP_KEY)) {
    reload();
  }
  return true;
}

function isClearanceExpired(): Promise<boolean> {
  if (!probePromise) {
    probePromise = fetch(PROBE_PATH, { method: 'HEAD', cache: 'no-store' })
      .then((response) => response.headers.get('cf-mitigated') === 'challenge')
      .catch(() => false)
      .finally(() => {
        probePromise = null;
      });
  }
  return probePromise;
}

// Checks every text field, not just the focused one: clicking Submit moves
// focus to the button while the draft is still in its field.
function hasUnsavedInput(): boolean {
  const fields = document.querySelectorAll<HTMLInputElement | HTMLTextAreaElement>(
    'textarea, input:not([type]), input:is([type="text"], [type="search"], [type="email"], [type="password"], [type="url"])',
  );
  return Array.from(fields).some((field) => field.value.trim() !== '');
}

// The sessionStorage stamp prevents a reload loop when reloading does not
// fix the failure.
export function markReload(stampKey: string): boolean {
  try {
    const reloadedAt = Number(sessionStorage.getItem(stampKey) || 0);
    if (Date.now() - reloadedAt < RELOAD_COOLDOWN_MS) {
      return false;
    }
    sessionStorage.setItem(stampKey, String(Date.now()));
  } catch {
    // sessionStorage unavailable; fall through and reload.
  }
  return true;
}
