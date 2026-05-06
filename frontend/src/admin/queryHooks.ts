import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  actionReportGroup,
  anonymizeAfterBan,
  banUser,
  changeRole,
  clearRestriction,
  createAnnouncement,
  getAdminStats,
  listAdminAnnouncements,
  listAuditLog,
  listReportGroups,
  lookupAdminUser,
  publishAnnouncement,
  suspendUser,
  unpublishAnnouncement,
  updateAnnouncement,
  warnUser,
} from './api';
import type {
  AdminAnnouncementInput,
  AdminPeriod,
  AdminReportActionInput,
  AdminReportTargetType,
  AdminUserActionInput,
} from './types';

export function useAdminStats(period: AdminPeriod) {
  return useQuery({
    queryKey: ['admin', 'stats', period],
    queryFn: () => getAdminStats(period),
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
    queryFn: () => listReportGroups(filters),
    staleTime: 15_000,
  });
}

export function useActionReportGroup() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: AdminReportActionInput) => actionReportGroup(input),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['admin'] });
    },
  });
}

export function useAdminUserLookup(identifier: string | null) {
  return useQuery({
    queryKey: ['admin', 'user-lookup', identifier],
    queryFn: () => lookupAdminUser(identifier ?? ''),
    enabled: Boolean(identifier),
    retry: false,
  });
}

export function useAdminUserAction(action: 'warn' | 'suspend' | 'ban' | 'clear' | 'anonymize') {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ userId, input }: { userId: string; input: AdminUserActionInput }) => {
      switch (action) {
        case 'warn':
          return warnUser(userId, input);
        case 'suspend':
          return suspendUser(userId, input);
        case 'ban':
          return banUser(userId, input);
        case 'anonymize':
          return anonymizeAfterBan(userId, input);
        case 'clear':
        default:
          return clearRestriction(userId, input);
      }
    },
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['admin'] });
    },
  });
}

export function useRoleChange() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ userId, role, reason }: { userId: string; role: 'user' | 'moderator' | 'admin'; reason: string }) =>
      changeRole(userId, role, reason),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['admin'] });
    },
  });
}

export function useAdminAnnouncements() {
  return useQuery({
    queryKey: ['admin', 'announcements'],
    queryFn: listAdminAnnouncements,
  });
}

export function useCreateAnnouncement() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: AdminAnnouncementInput) => createAnnouncement(input),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['admin', 'announcements'] });
      qc.invalidateQueries({ queryKey: ['announcements'] });
    },
  });
}

export function useUpdateAnnouncement() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, input }: { id: string; input: AdminAnnouncementInput }) => updateAnnouncement(id, input),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['admin', 'announcements'] });
      qc.invalidateQueries({ queryKey: ['announcements'] });
    },
  });
}

export function usePublishAnnouncement() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: publishAnnouncement,
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['admin', 'announcements'] });
      qc.invalidateQueries({ queryKey: ['announcements'] });
    },
  });
}

export function useUnpublishAnnouncement() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: unpublishAnnouncement,
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['admin', 'announcements'] });
      qc.invalidateQueries({ queryKey: ['announcements'] });
    },
  });
}

export function useAdminAuditLog(filters: {
  actionType?: string;
  targetType?: string;
  page?: number;
  size?: number;
}) {
  return useQuery({
    queryKey: ['admin', 'audit-log', filters],
    queryFn: () => listAuditLog(filters),
    staleTime: 15_000,
  });
}
