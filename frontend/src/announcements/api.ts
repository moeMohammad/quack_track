const API_BASE_URL = (import.meta.env.VITE_API_BASE_URL || '').replace(/\/$/, '');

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

async function parseError(response: Response): Promise<string> {
  try {
    const payload = (await response.json()) as { message?: string };
    return payload.message || response.statusText || 'Request failed';
  } catch {
    return response.statusText || 'Request failed';
  }
}

export async function listActiveAnnouncements(placement: AnnouncementPlacement) {
  const response = await fetch(`${API_BASE_URL}/api/announcements/active?placement=${placement}`, {
    credentials: 'include',
    headers: { Accept: 'application/json' },
  });

  if (!response.ok) {
    throw new Error(await parseError(response));
  }

  return (await response.json()) as Announcement[];
}
