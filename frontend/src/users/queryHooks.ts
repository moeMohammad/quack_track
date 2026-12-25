import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useMe } from '../auth/queryHooks';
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

export function useSetFollowing(username: string) {
  const qc = useQueryClient();
  const viewerUsername = useMe().data?.username.toLowerCase();
  const key = profileKey(username);
  return useMutation({
    mutationFn: (follow: boolean) => (follow ? followUser(username) : unfollowUser(username)),
    onMutate: async (follow) => {
      await qc.cancelQueries({ queryKey: key });
      const previous = qc.getQueryData<UserProfile>(key);
      if (previous && previous.isFollowing !== follow) {
        qc.setQueryData<UserProfile>(key, {
          ...previous,
          isFollowing: follow,
          followersCount: Math.max(0, previous.followersCount + (follow ? 1 : -1)),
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
      qc.invalidateQueries({ queryKey: ['users', username.toLowerCase(), 'followers'] });
      qc.invalidateQueries({ queryKey: ['users', viewerUsername, 'following'] });
      qc.invalidateQueries({ queryKey: ['user-profile', viewerUsername] });
    },
  });
}
