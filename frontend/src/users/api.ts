import { apiFetch } from '../api/client';
import type { UserRole } from './roles';
import type { ContentVisibility } from '../seo/robots';

export interface ProfileStats {
  totalShows: number;
  totalMovies: number;
  episodesWatched: number;
  meanScore: number | null;
  daysWatched: number;
  watchingCount: number;
  completedCount: number;
  planningCount: number;
  pausedCount: number;
  droppedCount: number;
  reviewsWritten: number;
}

export interface UserProfile {
  id: string;
  username: string;
  role?: UserRole;
  bio: string | null;
  avatarUrl: string | null;
  bannerUrl: string | null;
  emailVerified: boolean;
  createdAt: string;
  followersCount: number;
  followingCount: number;
  isFollowing: boolean;
  isSelf: boolean;
  stats: ProfileStats;
  visibility: ContentVisibility;
}

export interface UserSummary {
  id: string;
  username: string;
  role?: UserRole;
  avatarUrl: string | null;
}

export function getUserProfile(username: string) {
  return apiFetch<UserProfile>(`/api/users/${encodeURIComponent(username)}`);
}

export function searchUsers(query: string) {
  return apiFetch<UserSummary[]>(`/api/users?q=${encodeURIComponent(query)}`);
}

export function getUserFollowing(username: string) {
  return apiFetch<UserSummary[]>(`/api/users/${encodeURIComponent(username)}/following`);
}

export function getUserFollowers(username: string) {
  return apiFetch<UserSummary[]>(`/api/users/${encodeURIComponent(username)}/followers`);
}

export function followUser(username: string) {
  return apiFetch<UserProfile>(`/api/users/${encodeURIComponent(username)}/follow`, {
    method: 'POST',
  });
}

export function unfollowUser(username: string) {
  return apiFetch<UserProfile>(`/api/users/${encodeURIComponent(username)}/follow`, {
    method: 'DELETE',
  });
}
