import { apiFetch } from '../api/client';
import type { MediaSummary } from '../types';

export interface RecommendationItem extends MediaSummary {
  reason: string;
  sourceCount: number;
}

export interface BrowseRecommendations {
  generatedAt: string | null;
  recommendedForYou: RecommendationItem[];
  peopleYouFollowWatched: RecommendationItem[];
}

export function getBrowseRecommendations() {
  return apiFetch<BrowseRecommendations>('/api/recommendations/browse');
}
