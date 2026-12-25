import { buildQuery } from '../api/buildQuery';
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
  sort: 'top' | 'recent';
}

export interface ReviewDraft {
  body: string;
  sentiment: ReviewSentiment | null;
}

export interface DeleteReviewInput {
  reason: string | null;
  warnUser: boolean;
}

function targetQuery(target: ReviewTargetParams, extra: Record<string, string | number | undefined> = {}) {
  return buildQuery({
    target: target.targetType,
    season: target.seasonNumber ?? undefined,
    episode: target.episodeNumber ?? undefined,
    variant: target.mediaVariant === 'specials' ? 'specials' : undefined,
    ...extra,
  });
}

export function listReviews(params: ReviewListParams, page: number, init?: RequestInit) {
  return apiFetch<PagedResponse<MediaReview>>(
    `/api/media/${params.mediaType}/${params.tmdbId}/reviews${targetQuery(params, {
      sort: params.sort,
      page,
      size: 20,
    })}`,
    init,
  );
}

export async function getOwnReview(target: ReviewTargetParams, init?: RequestInit) {
  const page = await apiFetch<PagedResponse<MediaReview>>(
    `/api/media/${target.mediaType}/${target.tmdbId}/reviews${targetQuery(target, { mine: 'true' })}`,
    init,
  );
  return page.content.find((review) => review.ownedByViewer) ?? null;
}

export function getReview(reviewId: string, init?: RequestInit) {
  return apiFetch<MediaReview>(`/api/reviews/${encodeURIComponent(reviewId)}`, init);
}

export function upsertReview(target: ReviewTargetParams, draft: ReviewDraft) {
  return apiFetch<MediaReview>(
    `/api/media/${target.mediaType}/${target.tmdbId}/reviews${targetQuery(target)}`,
    {
      method: 'PUT',
      body: JSON.stringify(draft),
    },
  );
}

export function deleteReview(reviewId: string, input: DeleteReviewInput) {
  return apiFetch<void>(`/api/reviews/${reviewId}`, {
    method: 'DELETE',
    body: JSON.stringify(input),
  });
}

export function voteReview(reviewId: string, vote: ReviewVote) {
  return apiFetch<MediaReview>(`/api/reviews/${reviewId}/vote`, {
    method: 'PUT',
    body: JSON.stringify({ vote }),
  });
}

export function clearReviewVote(reviewId: string) {
  return apiFetch<void>(`/api/reviews/${reviewId}/vote`, { method: 'DELETE' });
}

export function listUserReviews(username: string, page: number, init?: RequestInit) {
  return apiFetch<PagedResponse<MediaReview>>(
    `/api/users/${encodeURIComponent(username)}/reviews${buildQuery({ page, size: 20 })}`,
    init,
  );
}
