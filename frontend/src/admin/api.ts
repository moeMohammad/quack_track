import { apiFetch } from '../api/client';
import type {
  AdminAnnouncementInput,
  AdminAuditPage,
  AdminPeriod,
  AdminReportActionInput,
  AdminReportGroupPage,
  AdminReportTargetType,
  AdminStats,
  AdminUserAction,
  AdminUserActionInput,
  AdminUserDetail,
  Announcement,
} from './types';

export function getAdminStats(period: AdminPeriod) {
  return apiFetch<AdminStats>(`/api/admin/stats?period=${period}`);
}

export function listReportGroups(params: {
  status?: string;
  targetType?: AdminReportTargetType | '';
  page?: number;
  size?: number;
}) {
  const query = new URLSearchParams();
  if (params.status) query.set('status', params.status);
  if (params.targetType) query.set('targetType', params.targetType);
  query.set('page', String(params.page ?? 0));
  query.set('size', String(params.size ?? 20));
  return apiFetch<AdminReportGroupPage>(`/api/admin/report-groups?${query.toString()}`);
}

export function actionReportGroup(input: AdminReportActionInput) {
  return apiFetch<void>('/api/admin/report-groups/action', {
    method: 'POST',
    body: JSON.stringify(input),
  });
}

export function lookupAdminUser(identifier: string) {
  return apiFetch<AdminUserDetail>(`/api/admin/users/lookup?identifier=${encodeURIComponent(identifier)}`);
}

export function changeRole(userId: string, role: 'user' | 'moderator' | 'admin', reason: string) {
  return apiFetch<void>(`/api/admin/users/${userId}/role`, {
    method: 'PATCH',
    body: JSON.stringify({ role, reason }),
  });
}

export function userAction(userId: string, action: AdminUserAction, input: AdminUserActionInput) {
  return apiFetch<void>(`/api/admin/users/${userId}/${action}`, {
    method: 'POST',
    body: JSON.stringify(input),
  });
}

export function listAdminAnnouncements() {
  return apiFetch<Announcement[]>('/api/admin/announcements');
}

export function createAnnouncement(input: AdminAnnouncementInput) {
  return apiFetch<Announcement>('/api/admin/announcements', {
    method: 'POST',
    body: JSON.stringify(input),
  });
}

export function publishAnnouncement(announcementId: string) {
  return apiFetch<Announcement>(`/api/admin/announcements/${announcementId}/publish`, { method: 'POST' });
}

export function unpublishAnnouncement(announcementId: string) {
  return apiFetch<Announcement>(`/api/admin/announcements/${announcementId}/unpublish`, { method: 'POST' });
}

export function listAuditLog(params: {
  actionType?: string;
  targetType?: string;
  page?: number;
  size?: number;
}) {
  const query = new URLSearchParams();
  if (params.actionType) query.set('actionType', params.actionType);
  if (params.targetType) query.set('targetType', params.targetType);
  query.set('page', String(params.page ?? 0));
  query.set('size', String(params.size ?? 25));
  return apiFetch<AdminAuditPage>(`/api/admin/audit-log?${query.toString()}`);
}
