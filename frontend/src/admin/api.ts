import type {
  AdminAnnouncementInput,
  AdminAuditPage,
  AdminPeriod,
  AdminReportActionInput,
  AdminReportGroupPage,
  AdminReportTargetType,
  AdminStats,
  AdminUserActionInput,
  AdminUserDetail,
  Announcement,
} from './types';

const API_BASE_URL = (import.meta.env.VITE_API_BASE_URL || '').replace(/\/$/, '');

async function parseError(response: Response): Promise<string> {
  try {
    const payload = (await response.json()) as { message?: string };
    return payload.message || response.statusText || 'Request failed';
  } catch {
    return response.statusText || 'Request failed';
  }
}

async function apiFetch<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await fetch(`${API_BASE_URL}${path}`, {
    credentials: 'include',
    headers: {
      Accept: 'application/json',
      ...(init?.body ? { 'Content-Type': 'application/json' } : {}),
      ...(init?.headers ?? {}),
    },
    ...init,
  });
  if (!response.ok) {
    throw new Error(await parseError(response));
  }
  if (response.status === 204) {
    return undefined as T;
  }
  return (await response.json()) as T;
}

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

export function warnUser(userId: string, input: AdminUserActionInput) {
  return userAction(userId, 'warn', input);
}

export function suspendUser(userId: string, input: AdminUserActionInput) {
  return userAction(userId, 'suspend', input);
}

export function banUser(userId: string, input: AdminUserActionInput) {
  return userAction(userId, 'ban', input);
}

export function clearRestriction(userId: string, input: AdminUserActionInput) {
  return userAction(userId, 'clear-restriction', input);
}

export function anonymizeAfterBan(userId: string, input: AdminUserActionInput) {
  return userAction(userId, 'anonymize-after-ban', input);
}

export function changeRole(userId: string, role: 'user' | 'moderator' | 'admin', reason: string) {
  return apiFetch<void>(`/api/admin/users/${userId}/role`, {
    method: 'PATCH',
    body: JSON.stringify({ role, reason }),
  });
}

function userAction(userId: string, action: string, input: AdminUserActionInput) {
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

export function updateAnnouncement(announcementId: string, input: AdminAnnouncementInput) {
  return apiFetch<Announcement>(`/api/admin/announcements/${announcementId}`, {
    method: 'PATCH',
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
