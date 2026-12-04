import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  getUnreadNotificationCount,
  listNotifications,
  markAllNotificationsRead,
  markNotificationRead,
  type NotificationPage,
  type UnreadCountResponse,
} from './api';

export function useUnreadNotificationCount({ enabled }: { enabled: boolean }) {
  return useQuery<UnreadCountResponse>({
    queryKey: ['notifications', 'unread-count'],
    queryFn: ({ signal }) => getUnreadNotificationCount({ signal }),
    enabled,
    refetchInterval: enabled ? 30_000 : false,
    staleTime: 25_000,
    refetchOnWindowFocus: true,
  });
}

export function useNotifications({ enabled, size = 10, page = 0 }: { enabled: boolean; size?: number; page?: number }) {
  return useQuery<NotificationPage>({
    queryKey: ['notifications', 'list', page, size],
    queryFn: ({ signal }) => listNotifications(page, size, { signal }),
    enabled,
    staleTime: 10_000,
    refetchOnWindowFocus: true,
  });
}

export function useMarkNotificationRead() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (notificationId: string) => markNotificationRead(notificationId),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['notifications'] });
    },
  });
}

export function useMarkAllNotificationsRead() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => markAllNotificationsRead(),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['notifications'] });
    },
  });
}
