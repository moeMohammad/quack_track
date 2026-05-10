import { ApiError, apiFetch, parseApiError } from '../api/client';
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

export class AccountRestrictionError extends Error {
  restriction: AccountRestriction;

  constructor(restriction: AccountRestriction) {
    super(restriction.message);
    this.name = 'AccountRestrictionError';
    this.restriction = restriction;
  }
}

async function parseAuthError(response: Response): Promise<Error | string> {
  try {
    const payload = (await response.clone().json()) as { message?: string; accountStatus?: string };
    if (
      response.status === 403 &&
      (payload.accountStatus === 'suspended' || payload.accountStatus === 'banned')
    ) {
      return new AccountRestrictionError({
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
  } catch {
    // Fall through to the shared parser for non-JSON errors.
  }
  return parseApiError(response);
}

function authFetch<T>(path: string, init?: RequestInit): Promise<T> {
  return apiFetch<T>(path, {
    ...init,
    parseError: parseAuthError,
  });
}

function apiPost<T>(path: string, body: unknown): Promise<T> {
  return authFetch<T>(path, {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
    },
    body: JSON.stringify(body),
  });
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

export function deleteMe(input: DeleteAccountInput): Promise<void> {
  return authFetch<void>('/api/auth/me', {
    method: 'DELETE',
    headers: {
      'Content-Type': 'application/json',
    },
    body: JSON.stringify(input),
  });
}

export function updateMe(input: UpdateProfileInput): Promise<AuthUser> {
  return authFetch<AuthUser>('/api/auth/me', {
    method: 'PATCH',
    headers: {
      'Content-Type': 'application/json',
    },
    body: JSON.stringify(input),
  });
}

export async function getMe(): Promise<AuthUser | null> {
  try {
    return await authFetch<AuthUser>('/api/auth/me');
  } catch (error) {
    if (error instanceof ApiError && error.status === 401) {
      return null;
    }
    throw error;
  }
}
