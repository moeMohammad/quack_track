import type { MediaSummary } from '../types';

const API_BASE_URL = (import.meta.env.VITE_API_BASE_URL || '').replace(/\/$/, '');

export interface RecommendationItem extends MediaSummary {
  reason: string;
  sourceCount: number;
}

export interface BrowseRecommendations {
  generatedAt: string | null;
  recommendedForYou: RecommendationItem[];
  peopleYouFollowWatched: RecommendationItem[];
}

async function parseError(response: Response): Promise<string> {
  try {
    const payload = (await response.json()) as { message?: string };
    return payload.message || response.statusText || 'Request failed';
  } catch {
    return response.statusText || 'Request failed';
  }
}

async function apiFetch<T>(path: string): Promise<T> {
  const response = await fetch(`${API_BASE_URL}${path}`, {
    credentials: 'include',
    headers: {
      Accept: 'application/json',
    },
  });

  if (!response.ok) {
    throw new Error(await parseError(response));
  }

  return (await response.json()) as T;
}

export function getBrowseRecommendations() {
  return apiFetch<BrowseRecommendations>('/api/recommendations/browse');
}
