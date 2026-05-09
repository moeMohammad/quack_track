import type {
  MediaReview,
  MediaType,
  MediaVariant,
  PagedResponse,
  ReviewSentiment,
  ReviewTargetType,
  ReviewVote,
} from '../types';

const API_BASE_URL = (import.meta.env.VITE_API_BASE_URL || '').replace(/\/$/, '');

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

function targetQuery(target: ReviewTargetParams, extra: Record<string, string | number | undefined> = {}) {
  return query({
    target: target.targetType,
    season: target.seasonNumber ?? undefined,
    episode: target.episodeNumber ?? undefined,
    variant: target.mediaVariant === 'specials' ? 'specials' : undefined,
    ...extra,
  });
}

export function listReviews(params: ReviewListParams) {
  return apiFetch<PagedResponse<MediaReview>>(
    `/api/media/${params.mediaType}/${params.tmdbId}/reviews${targetQuery(params, {
      sort: params.sort ?? 'top',
      page: params.page ?? 0,
      size: params.size ?? 20,
    })}`,
  );
}

export function getReview(reviewId: string) {
  return apiFetch<MediaReview>(`/api/reviews/${encodeURIComponent(reviewId)}`);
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

export function listUserReviews(username: string, page = 0, size = 20) {
  return apiFetch<PagedResponse<MediaReview>>(
    `/api/users/${encodeURIComponent(username)}/reviews${query({ page, size })}`,
  );
}
