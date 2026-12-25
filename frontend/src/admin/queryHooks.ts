import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  actionReportGroup,
  changeRole,
  createAnnouncement,
  getAdminStats,
  listAdminAnnouncements,
  listAuditLog,
  listReportGroups,
  lookupAdminUser,
  publishAnnouncement,
  unpublishAnnouncement,
  userAction,
} from './api';
import type {
  AdminAnnouncementInput,
  AdminPeriod,
  AdminReportActionInput,
  AdminReportTargetType,
  AdminUserAction,
  AdminUserActionInput,
} from './types';

const announcementKeys = [['admin', 'announcements'], ['announcements']];

function useAdminMutation<TData, TVariables>(
  mutationFn: (variables: TVariables) => Promise<TData>,
  ...queryKeys: string[][]
) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn,
    onSuccess: () => {
      queryKeys.forEach((queryKey) => qc.invalidateQueries({ queryKey }));
    },
  });
}

export function useAdminStats(period: AdminPeriod) {
  return useQuery({
    queryKey: ['admin', 'stats', period],
    queryFn: ({ signal }) => getAdminStats(period, { signal }),
    staleTime: 30_000,
  });
}

export function useAdminReportGroups(filters: {
  status?: string;
  targetType?: AdminReportTargetType | '';
  page?: number;
  size?: number;
}) {
  return useQuery({
    queryKey: ['admin', 'report-groups', filters],
    queryFn: ({ signal }) => listReportGroups(filters, { signal }),
    staleTime: 15_000,
  });
}

export function useActionReportGroup() {
  return useAdminMutation((input: AdminReportActionInput) => actionReportGroup(input), ['admin']);
}

export function useAdminUserLookup(identifier: string | null) {
  return useQuery({
    queryKey: ['admin', 'user-lookup', identifier],
    queryFn: ({ signal }) => lookupAdminUser(identifier ?? '', { signal }),
    enabled: Boolean(identifier),
    retry: false,
  });
}

export function useAdminUserAction(action: AdminUserAction) {
  return useAdminMutation(
    ({ userId, input }: { userId: string; input: AdminUserActionInput }) => userAction(userId, action, input),
    ['admin'],
  );
}

export function useRoleChange() {
  return useAdminMutation(
    ({ userId, role, reason }: { userId: string; role: 'user' | 'moderator' | 'admin'; reason: string }) =>
      changeRole(userId, role, reason),
    ['admin'],
  );
}

export function useAdminAnnouncements() {
  return useQuery({
    queryKey: ['admin', 'announcements'],
    queryFn: ({ signal }) => listAdminAnnouncements({ signal }),
  });
}

export function useCreateAnnouncement() {
  return useAdminMutation((input: AdminAnnouncementInput) => createAnnouncement(input), ...announcementKeys);
}

export function usePublishAnnouncement() {
  return useAdminMutation(publishAnnouncement, ...announcementKeys);
}

export function useUnpublishAnnouncement() {
  return useAdminMutation(unpublishAnnouncement, ...announcementKeys);
}

export function useAdminAuditLog(filters: {
  actionType?: string;
  targetType?: string;
  page?: number;
  size?: number;
}) {
  return useQuery({
    queryKey: ['admin', 'audit-log', filters],
    queryFn: ({ signal }) => listAuditLog(filters, { signal }),
    staleTime: 15_000,
  });
}
