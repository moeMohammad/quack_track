import { apiFetch } from '../api/client';

export type AnnouncementPlacement = 'home' | 'social';
export type AnnouncementStatus = 'draft' | 'scheduled' | 'published' | 'unpublished';

export interface Announcement {
  id: string;
  title: string;
  body: string;
  placements: AnnouncementPlacement[];
  status: AnnouncementStatus;
  startsAt: string | null;
  expiresAt: string | null;
  publishedAt: string | null;
  unpublishedAt?: string | null;
  createdAt?: string;
  updatedAt?: string;
}

export function listActiveAnnouncements(placement: AnnouncementPlacement, init?: RequestInit) {
  return apiFetch<Announcement[]>(`/api/announcements/active?placement=${placement}`, init);
}
