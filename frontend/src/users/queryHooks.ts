import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { followUser, getUserProfile, unfollowUser, type UserProfile } from './api';

function profileKey(username: string) {
  return ['user-profile', username.toLowerCase()] as const;
}

export function useUserProfile(username: string | null | undefined) {
  return useQuery<UserProfile>({
    queryKey: username ? profileKey(username) : ['user-profile', 'none'],
    queryFn: () => getUserProfile(username as string),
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
    },
  });
}
