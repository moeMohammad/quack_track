import { apiFetch } from '../api/client';
import type {
  MediaReview,
  MediaType,
  MediaVariant,
  PagedResponse,
  ReviewSentiment,
  ReviewTargetType,
  ReviewVote,
} from '../types';

export interface ReviewTargetParams {
  mediaType: MediaType;
  mediaVariant?: MediaVariant;
  tmdbId: number;
  targetType: ReviewTargetType;
  seasonNumber?: number | null;
  episodeNumber?: number | null;
}

interface ReviewListParams extends ReviewTargetParams {
  sort?: 'top' | 'recent';
  page?: number;
  size?: number;
}

export interface ReviewDraft {
  body: string;
  sentiment?: ReviewSentiment | null;
}

export interface DeleteReviewInput {
  reason?: string | null;
  warnUser?: boolean;
}

function query(params: Record<string, string | number | undefined | null>) {
  const search = new URLSearchParams();
  Object.entries(params).forEach(([key, value]) => {
    if (value !== undefined && value !== null && value !== '') {
      search.set(key, String(value));
    }
  });
  const value = search.toString();
  return value ? `?${value}` : '';
}

function targetQuery(target: ReviewTargetParams, extra: Record<string, string | number | undefined> = {}) {
  return query({
    target: target.targetType,
    season: target.seasonNumber ?? undefined,
    episode: target.episodeNumber ?? undefined,
    variant: target.mediaVariant === 'specials' ? 'specials' : undefined,
    ...extra,
  });
}

export function listReviews(params: ReviewListParams, init?: RequestInit) {
  return apiFetch<PagedResponse<MediaReview>>(
    `/api/media/${params.mediaType}/${params.tmdbId}/reviews${targetQuery(params, {
      sort: params.sort ?? 'top',
      page: params.page ?? 0,
      size: params.size ?? 20,
    })}`,
    init,
  );
}

export function getReview(reviewId: string, init?: RequestInit) {
  return apiFetch<MediaReview>(`/api/reviews/${encodeURIComponent(reviewId)}`, init);
}

export function upsertReview(target: ReviewTargetParams, draft: ReviewDraft) {
  return apiFetch<MediaReview>(
    `/api/media/${target.mediaType}/${target.tmdbId}/reviews${targetQuery(target)}`,
    {
      method: 'PUT',
      headers: {
        'Content-Type': 'application/json',
      },
      body: JSON.stringify({
        body: draft.body,
        sentiment: draft.sentiment ?? null,
      }),
    },
  );
}

export function deleteReview(reviewId: string, input: DeleteReviewInput) {
  return apiFetch<void>(`/api/reviews/${reviewId}`, {
    method: 'DELETE',
    headers: {
      'Content-Type': 'application/json',
    },
    body: JSON.stringify({
      reason: input.reason ?? null,
      warnUser: Boolean(input.warnUser),
    }),
  });
}

export function voteReview(reviewId: string, vote: ReviewVote) {
  return apiFetch<MediaReview>(`/api/reviews/${reviewId}/vote`, {
    method: 'PUT',
    headers: {
      'Content-Type': 'application/json',
    },
    body: JSON.stringify({ vote }),
  });
}

export function clearReviewVote(reviewId: string) {
  return apiFetch<void>(`/api/reviews/${reviewId}/vote`, { method: 'DELETE' });
}

export function listUserReviews(username: string, page = 0, size = 20, init?: RequestInit) {
  return apiFetch<PagedResponse<MediaReview>>(
    `/api/users/${encodeURIComponent(username)}/reviews${query({ page, size })}`,
    init,
  );
}
