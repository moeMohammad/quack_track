import { recoverFromExpiredClearance } from './challengeRecovery';

const SAFE_METHODS = new Set(['GET', 'HEAD', 'OPTIONS', 'TRACE']);

interface CsrfTokenPayload {
  headerName: string;
  token: string;
}

export class ApiError extends Error {
  status: number;
  retryAfter?: number;

  constructor(message: string, status: number, retryAfter?: number) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
    this.retryAfter = retryAfter;
  }
}

export function isNotFoundError(error: unknown) {
  return error instanceof ApiError && error.status === 404;
}

let csrfToken: CsrfTokenPayload | null = null;
let csrfTokenPromise: Promise<CsrfTokenPayload> | null = null;

interface ApiRequestInit extends Omit<RequestInit, 'headers'> {
  // Set on polls the visitor did not ask for, so that a failed one never
  // reloads the page they are reading.
  background?: boolean;
}

export async function apiFetch<T>(
  path: string,
  { background = false, ...init }: ApiRequestInit = {},
): Promise<T> {
  const method = (init.method ?? 'GET').toUpperCase();
  const attachCsrf = shouldAttachCsrf(path, method);

  for (let attempt = 0; ; attempt += 1) {
    const headers: Record<string, string> = {
      Accept: 'application/json',
    };
    if (typeof init.body === 'string') {
      headers['Content-Type'] = 'application/json';
    }

    if (attachCsrf) {
      const csrf = await getCsrfToken();
      headers[csrf.headerName] = csrf.token;
    }

    const response = await fetchApi(apiUrl(path), {
      ...init,
      credentials: 'include',
      headers,
    }, background);

    if (!response.ok) {
      // The cached token can drift from the qt_csrf cookie: another tab
      // rotates the shared cookie via /api/auth/csrf, or the cookie expires
      // while this tab stays open. Refresh the token and replay the request
      // once before surfacing the failure.
      if (attachCsrf && attempt === 0 && (await isCsrfRejection(response))) {
        csrfToken = null;
        continue;
      }
      throw await parseApiError(response);
    }

    if (response.status === 204) {
      return undefined as T;
    }

    const text = await response.text();
    return (text ? JSON.parse(text) : undefined) as T;
  }
}

async function isCsrfRejection(response: Response): Promise<boolean> {
  if (response.status !== 403) {
    return false;
  }
  try {
    const payload = (await response.clone().json()) as { message?: unknown };
    return typeof payload.message === 'string' && payload.message.toLowerCase().includes('csrf');
  } catch {
    return false;
  }
}

export function apiUrl(path: string): string {
  return `${apiBaseUrl()}${path}`;
}

export async function parseApiError(response: Response): Promise<ApiError> {
  let message = response.statusText || 'Request failed';
  const text = await response.text();
  if (text) {
    try {
      const payload = JSON.parse(text) as { message?: string; error?: string };
      message = payload.message || payload.error || message;
    } catch {
      message = text;
    }
  }
  return new ApiError(message, response.status, retryAfter(response));
}

export function clearCsrfTokenForTests() {
  csrfToken = null;
  csrfTokenPromise = null;
}

export function warmCsrfToken() {
  if (import.meta.env.MODE === 'test' || csrfToken || csrfTokenPromise) {
    return;
  }
  void getCsrfToken().catch(() => {
    // Best-effort warmup; mutations will retry lazily if this fails.
  });
}

async function getCsrfToken(): Promise<CsrfTokenPayload> {
  if (csrfToken) {
    return csrfToken;
  }
  if (!csrfTokenPromise) {
    csrfTokenPromise = fetchApi(apiUrl('/api/auth/csrf'), {
      credentials: 'include',
    })
      .then(async (response) => {
        if (!response.ok) {
          throw await parseApiError(response);
        }
        return response.json() as Promise<CsrfTokenPayload>;
      })
      .then((payload) => {
        csrfToken = payload;
        csrfTokenPromise = null;
        return payload;
      })
      .catch((error) => {
        csrfTokenPromise = null;
        throw error;
      });
  }
  return csrfTokenPromise;
}

async function fetchApi(url: string, init: RequestInit, background = false): Promise<Response> {
  try {
    return await fetch(url, init);
  } catch (error) {
    // fetch() rejects with a TypeError both when the network is down and when
    // Cloudflare challenges the request; only the latter is recoverable.
    if (!background && error instanceof TypeError && (await recoverFromExpiredClearance())) {
      throw new ApiError('Security check expired. Reload the page to continue.', 403);
    }
    throw error;
  }
}

function isMutatingBackendRequest(path: string, method: string): boolean {
  return !SAFE_METHODS.has(method) && path.startsWith('/api/');
}

function shouldAttachCsrf(path: string, method: string): boolean {
  if (!isMutatingBackendRequest(path, method)) {
    return false;
  }
  return import.meta.env.MODE !== 'test' || import.meta.env.VITE_TEST_ENABLE_CSRF === 'true';
}

function apiBaseUrl(): string {
  return (import.meta.env.VITE_API_BASE_URL || '').replace(/\/$/, '');
}

function retryAfter(response: Response): number | undefined {
  const header = response.headers.get('Retry-After');
  if (!header) {
    return undefined;
  }
  const seconds = Number.parseInt(header, 10);
  return Number.isFinite(seconds) ? seconds : undefined;
}
