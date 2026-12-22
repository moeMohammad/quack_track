import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  followUser,
  getUserFollowers,
  getUserFollowing,
  getUserProfile,
  searchUsers,
  unfollowUser,
  type UserProfile,
  type UserSummary,
} from './api';

function profileKey(username: string) {
  return ['user-profile', username.toLowerCase()] as const;
}

export function useUserProfile(username: string | null | undefined) {
  return useQuery<UserProfile>({
    queryKey: username ? profileKey(username) : ['user-profile', 'none'],
    queryFn: ({ signal }) => getUserProfile(username as string, { signal }),
    enabled: Boolean(username),
    staleTime: 30_000,
  });
}

export function useUserSearch(query: string) {
  const trimmed = query.trim();
  return useQuery<UserSummary[]>({
    queryKey: ['users', 'search', trimmed],
    queryFn: ({ signal }) => searchUsers(trimmed, { signal }),
    enabled: trimmed.length >= 2,
    staleTime: 30_000,
  });
}

export function useUserFollowing(username: string | null | undefined) {
  return useQuery<UserSummary[]>({
    queryKey: username ? ['users', username.toLowerCase(), 'following'] : ['users', 'none', 'following'],
    queryFn: ({ signal }) => getUserFollowing(username as string, { signal }),
    enabled: Boolean(username),
    staleTime: 30_000,
  });
}

export function useUserFollowers(username: string | null | undefined) {
  return useQuery<UserSummary[]>({
    queryKey: username ? ['users', username.toLowerCase(), 'followers'] : ['users', 'none', 'followers'],
    queryFn: ({ signal }) => getUserFollowers(username as string, { signal }),
    enabled: Boolean(username),
    staleTime: 30_000,
  });
}

export function useFollowUser(username: string) {
  const qc = useQueryClient();
  const key = profileKey(username);
  return useMutation({
    mutationFn: () => followUser(username),
    onMutate: async () => {
      await qc.cancelQueries({ queryKey: key });
      const previous = qc.getQueryData<UserProfile>(key);
      if (previous && !previous.isFollowing) {
        qc.setQueryData<UserProfile>(key, {
          ...previous,
          isFollowing: true,
          followersCount: previous.followersCount + 1,
        });
      }
      return { previous };
    },
    onError: (_err, _vars, ctx) => {
      if (ctx?.previous) {
        qc.setQueryData(key, ctx.previous);
      }
    },
    onSuccess: (data) => {
      qc.setQueryData(key, data);
      qc.invalidateQueries({ queryKey: ['library-following'] });
    },
  });
}

export function useUnfollowUser(username: string) {
  const qc = useQueryClient();
  const key = profileKey(username);
  return useMutation({
    mutationFn: () => unfollowUser(username),
    onMutate: async () => {
      await qc.cancelQueries({ queryKey: key });
      const previous = qc.getQueryData<UserProfile>(key);
      if (previous && previous.isFollowing) {
        qc.setQueryData<UserProfile>(key, {
          ...previous,
          isFollowing: false,
          followersCount: Math.max(0, previous.followersCount - 1),
        });
      }
      return { previous };
    },
    onError: (_err, _vars, ctx) => {
      if (ctx?.previous) {
        qc.setQueryData(key, ctx.previous);
      }
    },
    onSuccess: (data) => {
      qc.setQueryData(key, data);
      qc.invalidateQueries({ queryKey: ['library-following'] });
    },
  });
}
