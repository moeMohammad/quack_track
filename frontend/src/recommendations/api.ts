import { apiFetch } from '../api/client';
import type { MediaSummary } from '../types';

export interface RecommendationItem extends MediaSummary {
  reason: string;
  sourceCount: number;
  reasonCode?: string | null;
  sourceTypes?: string[];
  exploration?: boolean;
}

export interface BrowseRecommendations {
  generatedAt: string | null;
  recommendedForYou: RecommendationItem[];
  peopleYouFollowWatched: RecommendationItem[];
}

export function getBrowseRecommendations(init?: RequestInit) {
  return apiFetch<BrowseRecommendations>('/api/recommendations/browse', init);
}

export interface RecommendationEventRequest {
  eventType: 'impression' | 'open' | 'add_to_library' | 'favorite' | 'hide' | 'not_interested';
  mediaType: RecommendationItem['mediaType'];
  tmdbId: number;
  section?: string;
  rank?: number;
  reasonCode?: string | null;
  requestId?: string;
}

export function recordRecommendationEvent(request: RecommendationEventRequest) {
  return apiFetch<void>('/api/recommendations/events', {
    method: 'POST',
    body: JSON.stringify(request),
  });
}

export function recordRecommendationEventsBatch(events: RecommendationEventRequest[]) {
  if (events.length === 0) {
    return Promise.resolve();
  }
  return apiFetch<void>('/api/recommendations/events/batch', {
    method: 'POST',
    body: JSON.stringify({ events }),
  });
}
