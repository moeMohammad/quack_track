import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import type { MediaReview, PagedResponse, ReviewVote } from '../types';
import {
  clearReviewVote,
  deleteReview,
  getReview,
  listReviews,
  listUserReviews,
  upsertReview,
  voteReview,
  type DeleteReviewInput,
  type ReviewDraft,
  type ReviewTargetParams,
} from './api';

function targetKey(target: ReviewTargetParams, sort: 'top' | 'recent') {
  return [
    'reviews',
    target.mediaType,
    target.tmdbId,
    target.targetType,
    target.seasonNumber ?? null,
    target.episodeNumber ?? null,
    target.mediaVariant ?? 'main',
    sort,
  ] as const;
}

export function useReviews(target: ReviewTargetParams | null, sort: 'top' | 'recent' = 'top') {
  return useQuery<PagedResponse<MediaReview>>({
    queryKey: target ? targetKey(target, sort) : ['reviews', 'none'],
    queryFn: ({ signal }) => listReviews({ ...(target as ReviewTargetParams), sort }, { signal }),
    enabled: Boolean(target),
    staleTime: 15_000,
  });
}

export function useReview(reviewId: string | null | undefined) {
  return useQuery<MediaReview>({
    queryKey: reviewId ? ['review', reviewId] : ['review', 'none'],
    queryFn: ({ signal }) => getReview(reviewId as string, { signal }),
    enabled: Boolean(reviewId),
    staleTime: 15_000,
  });
}

export function useUserReviews(username: string | null | undefined) {
  return useQuery<PagedResponse<MediaReview>>({
    queryKey: username ? ['user-reviews', username.toLowerCase()] : ['user-reviews', 'none'],
    queryFn: ({ signal }) => listUserReviews(username as string, 0, 20, { signal }),
    enabled: Boolean(username),
    staleTime: 15_000,
  });
}

export function useUpsertReview(target: ReviewTargetParams) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (draft: ReviewDraft) => upsertReview(target, draft),
    onSuccess: () => invalidateReviewData(qc),
  });
}

export function useDeleteReview() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ reviewId, reason, warnUser }: { reviewId: string } & DeleteReviewInput) =>
      deleteReview(reviewId, { reason, warnUser }),
    onSuccess: () => invalidateReviewData(qc),
  });
}

export function useVoteReview() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ reviewId, vote }: { reviewId: string; vote: ReviewVote }) => voteReview(reviewId, vote),
    onSuccess: (updatedReview) => updateReviewCaches(qc, updatedReview.id, () => updatedReview),
  });
}

export function useClearReviewVote() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (reviewId: string) => clearReviewVote(reviewId),
    onSuccess: (_data, reviewId) =>
      updateReviewCaches(qc, reviewId, (review) => {
        if (!review.viewerVote) return review;
        return {
          ...review,
          upvoteCount: review.viewerVote === 'upvote' ? Math.max(0, review.upvoteCount - 1) : review.upvoteCount,
          downvoteCount: review.viewerVote === 'downvote' ? Math.max(0, review.downvoteCount - 1) : review.downvoteCount,
          viewerVote: null,
        };
      }),
  });
}

function updateReviewCaches(
  qc: ReturnType<typeof useQueryClient>,
  reviewId: string,
  update: (review: MediaReview) => MediaReview,
) {
  qc.setQueryData<MediaReview>(['review', reviewId], (current) => (current ? update(current) : current));
  const updatePage = (current: PagedResponse<MediaReview> | undefined) =>
    current
      ? {
          ...current,
          content: current.content.map((review) => (review.id === reviewId ? update(review) : review)),
        }
      : current;
  qc.setQueriesData<PagedResponse<MediaReview>>({ queryKey: ['reviews'] }, updatePage);
  qc.setQueriesData<PagedResponse<MediaReview>>({ queryKey: ['user-reviews'] }, updatePage);
}

function invalidateReviewData(qc: ReturnType<typeof useQueryClient>) {
  qc.invalidateQueries({ queryKey: ['review'] });
  qc.invalidateQueries({ queryKey: ['reviews'] });
  qc.invalidateQueries({ queryKey: ['user-reviews'] });
  qc.invalidateQueries({ queryKey: ['feed'] });
}
