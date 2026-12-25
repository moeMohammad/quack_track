import { ApiError, apiFetch } from '../api/client';
import type {
  AuthUser,
  DeleteAccountInput,
  ForgotPasswordInput,
  LoginInput,
  RegisterInput,
  ResetPasswordInput,
  UpdateProfileInput,
} from './types';

function apiPost<T>(path: string, body: unknown): Promise<T> {
  return apiFetch<T>(path, {
    method: 'POST',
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
  return apiFetch<void>('/api/auth/me', {
    method: 'DELETE',
    body: JSON.stringify(input),
  });
}

export function updateMe(input: UpdateProfileInput): Promise<AuthUser> {
  return apiFetch<AuthUser>('/api/auth/me', {
    method: 'PATCH',
    body: JSON.stringify(input),
  });
}

export async function getMe(): Promise<AuthUser | null> {
  try {
    return await apiFetch<AuthUser>('/api/auth/me');
  } catch (error) {
    if (error instanceof ApiError && error.status === 401) {
      return null;
    }
    throw error;
  }
}
