import type {
  AccountRestriction,
  AuthUser,
  DeleteAccountInput,
  ForgotPasswordInput,
  LoginInput,
  RegisterInput,
  ResetPasswordInput,
  UpdateProfileInput,
} from './types';

const API_BASE_URL = (import.meta.env.VITE_API_BASE_URL || '').replace(/\/$/, '');

export class AccountRestrictionError extends Error {
  restriction: AccountRestriction;

  constructor(restriction: AccountRestriction) {
    super(restriction.message);
    this.name = 'AccountRestrictionError';
    this.restriction = restriction;
  }
}

async function parseError(response: Response): Promise<string> {
  try {
    const payload = (await response.json()) as { message?: string; accountStatus?: string };
    if (
      response.status === 403 &&
      (payload.accountStatus === 'suspended' || payload.accountStatus === 'banned')
    ) {
      throw new AccountRestrictionError({
        accountStatus: payload.accountStatus,
        reason: typeof (payload as { reason?: unknown }).reason === 'string' ? (payload as { reason: string }).reason : null,
        suspendedUntil:
          typeof (payload as { suspendedUntil?: unknown }).suspendedUntil === 'string'
            ? (payload as { suspendedUntil: string }).suspendedUntil
            : null,
        banDeleteAfter:
          typeof (payload as { banDeleteAfter?: unknown }).banDeleteAfter === 'string'
            ? (payload as { banDeleteAfter: string }).banDeleteAfter
            : null,
        message: payload.message || 'Your account is restricted',
      });
    }
    return payload.message || response.statusText || 'Request failed';
  } catch (error) {
    if (error instanceof AccountRestrictionError) {
      throw error;
    }
    return response.statusText || 'Request failed';
  }
}

async function apiPost<T>(path: string, body: unknown): Promise<T> {
  const response = await fetch(`${API_BASE_URL}${path}`, {
    method: 'POST',
    credentials: 'include',
    headers: {
      Accept: 'application/json',
      'Content-Type': 'application/json',
    },
    body: JSON.stringify(body),
  });

  if (!response.ok) {
    try {
      throw new Error(await parseError(response));
    } catch (error) {
      if (error instanceof AccountRestrictionError) {
        throw error;
      }
      throw error;
    }
  }

  if (response.status === 204) {
    return undefined as T;
  }

  const text = await response.text();
  if (!text) {
    return undefined as T;
  }

  return JSON.parse(text) as T;
}

export function register(input: RegisterInput): Promise<AuthUser> {
  return apiPost<AuthUser>('/api/auth/register', input);
}

export function login(input: LoginInput): Promise<AuthUser> {
  return apiPost<AuthUser>('/api/auth/login', input);
}

export function requestPasswordReset(input: ForgotPasswordInput): Promise<void> {
  return apiPost<void>('/api/auth/forgot-password', input);
}

export function resetPassword(input: ResetPasswordInput): Promise<void> {
  return apiPost<void>('/api/auth/reset-password', input);
}

export function resendVerificationEmail(): Promise<void> {
  return apiPost<void>('/api/auth/resend-verification-email', {});
}

export function logout(): Promise<void> {
  return apiPost<void>('/api/auth/logout', {});
}

export async function deleteMe(input: DeleteAccountInput): Promise<void> {
  const response = await fetch(`${API_BASE_URL}/api/auth/me`, {
    method: 'DELETE',
    credentials: 'include',
    headers: {
      Accept: 'application/json',
      'Content-Type': 'application/json',
    },
    body: JSON.stringify(input),
  });

  if (!response.ok) {
    throw new Error(await parseError(response));
  }
}

export async function updateMe(input: UpdateProfileInput): Promise<AuthUser> {
  const response = await fetch(`${API_BASE_URL}/api/auth/me`, {
    method: 'PATCH',
    credentials: 'include',
    headers: {
      Accept: 'application/json',
      'Content-Type': 'application/json',
    },
    body: JSON.stringify(input),
  });

  if (!response.ok) {
    throw new Error(await parseError(response));
  }

  return (await response.json()) as AuthUser;
}

export async function getMe(): Promise<AuthUser | null> {
  const response = await fetch(`${API_BASE_URL}/api/auth/me`, {
    credentials: 'include',
    headers: { Accept: 'application/json' },
  });

  if (response.status === 401) {
    return null;
  }

  if (!response.ok) {
    throw new Error(await parseError(response));
  }

  return (await response.json()) as AuthUser;
}
