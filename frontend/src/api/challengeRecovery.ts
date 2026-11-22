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
  // Reloading would discard a draft the visitor is still typing; the caller
  // surfaces an error asking them to reload instead.
  if (!hasUnsavedInput() && markReload()) {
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

function hasUnsavedInput(): boolean {
  const active = document.activeElement;
  if (active instanceof HTMLInputElement || active instanceof HTMLTextAreaElement) {
    return active.value.trim() !== '';
  }
  return active instanceof HTMLElement && active.isContentEditable && (active.textContent ?? '').trim() !== '';
}

// The sessionStorage stamp prevents a reload loop when reloading does not
// restore clearance.
function markReload(): boolean {
  try {
    const reloadedAt = Number(sessionStorage.getItem(RELOAD_STAMP_KEY) || 0);
    if (Date.now() - reloadedAt < RELOAD_COOLDOWN_MS) {
      return false;
    }
    sessionStorage.setItem(RELOAD_STAMP_KEY, String(Date.now()));
  } catch {
    // sessionStorage unavailable; fall through and reload.
  }
  return true;
}
