import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  deleteMe,
  getMe,
  login,
  logout,
  register,
  requestPasswordReset,
  resendVerificationEmail,
  resetPassword,
  updateMe,
} from './api';
import type {
  AuthUser,
  DeleteAccountInput,
  ForgotPasswordInput,
  LoginInput,
  RegisterInput,
  ResetPasswordInput,
  UpdateProfileInput,
} from './types';
import type { UserProfile } from '../users/api';

const ME_KEY = ['auth', 'me'] as const;

export function useMe() {
  return useQuery<AuthUser | null>({
    queryKey: ME_KEY,
    queryFn: getMe,
    staleTime: Infinity,
    retry: false,
    // Routes gate on isLoading and mount children that call useMe again; a
    // refetch on mount after an error flips the query back to pending, which
    // unmounts those children and loops forever while the API is down.
    retryOnMount: false,
  });
}

export function useLogin() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: LoginInput) => login(input),
    onSuccess: (user) => {
      qc.setQueryData(ME_KEY, user);
    },
  });
}

export function useRegister() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: RegisterInput) => register(input),
    onSuccess: (user) => {
      qc.setQueryData(ME_KEY, user);
    },
  });
}

export function useRequestPasswordReset() {
  return useMutation({
    mutationFn: (input: ForgotPasswordInput) => requestPasswordReset(input),
  });
}

export function useResetPassword() {
  return useMutation({
    mutationFn: (input: ResetPasswordInput) => resetPassword(input),
  });
}

export function useResendVerificationEmail() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => resendVerificationEmail(),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ME_KEY });
      qc.invalidateQueries({ queryKey: ['notifications'] });
    },
  });
}

export function useUpdateMe() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: UpdateProfileInput) => updateMe(input),
    onSuccess: (user) => {
      qc.setQueryData(ME_KEY, user);
      qc.setQueriesData<UserProfile>({ queryKey: ['user-profile'] }, (profile) => {
        if (!profile || profile.id !== user.id) {
          return profile;
        }
        return {
          ...profile,
          username: user.username,
          role: user.role,
          bio: user.bio,
          avatarUrl: user.avatarUrl,
          bannerUrl: user.bannerUrl,
          emailVerified: Boolean(user.emailVerified),
        };
      });
    },
  });
}

function isNotMeQuery(queryKey: readonly unknown[]) {
  return queryKey[0] !== ME_KEY[0] || queryKey[1] !== ME_KEY[1];
}

export function useLogout() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => logout(),
    onSuccess: () => {
      qc.setQueryData(ME_KEY, null);
      qc.invalidateQueries({ predicate: (query) => isNotMeQuery(query.queryKey) });
    },
  });
}

export function useDeleteMe() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: DeleteAccountInput) => deleteMe(input),
    onSuccess: () => {
      qc.setQueryData(ME_KEY, null);
      qc.invalidateQueries({ predicate: (query) => isNotMeQuery(query.queryKey) });
    },
  });
}
