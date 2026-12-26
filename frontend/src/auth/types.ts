import type { UserRole } from '../users/roles';

export interface AuthUser {
  id: string;
  email: string;
  username: string;
  role?: UserRole;
  isCritic?: boolean;
  bio: string | null;
  avatarUrl: string | null;
  bannerUrl: string | null;
  emailVerified?: boolean;
}

export interface RegisterInput {
  email: string;
  username: string;
  password: string;
  ageConfirmed: boolean;
  acceptedTerms: boolean;
}

export interface LoginInput {
  identifier: string;
  password: string;
}

export interface ForgotPasswordInput {
  email: string;
}

export interface ResetPasswordInput {
  token: string;
  newPassword: string;
  confirmPassword: string;
}

export interface UpdateProfileInput {
  bio?: string;
}

export interface DeleteAccountInput {
  password: string;
}
