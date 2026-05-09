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
    queryFn: () => listReviews({ ...(target as ReviewTargetParams), sort }),
    enabled: Boolean(target),
    staleTime: 15_000,
  });
}

export function useReview(reviewId: string | null | undefined) {
  return useQuery<MediaReview>({
    queryKey: reviewId ? ['review', reviewId] : ['review', 'none'],
    queryFn: () => getReview(reviewId as string),
    enabled: Boolean(reviewId),
    staleTime: 15_000,
  });
}

export function useUserReviews(username: string | null | undefined) {
  return useQuery<PagedResponse<MediaReview>>({
    queryKey: username ? ['user-reviews', username.toLowerCase()] : ['user-reviews', 'none'],
    queryFn: () => listUserReviews(username as string),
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
    mutationFn: ({ reviewId, reason, warnUser }: { reviewId: string; reason?: string | null; warnUser?: boolean }) =>
      deleteReview(reviewId, { reason, warnUser }),
    onSuccess: () => invalidateReviewData(qc),
  });
}

export function useVoteReview() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ reviewId, vote }: { reviewId: string; vote: ReviewVote }) => voteReview(reviewId, vote),
    onSuccess: () => invalidateReviewData(qc),
  });
}

export function useClearReviewVote() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (reviewId: string) => clearReviewVote(reviewId),
    onSuccess: () => invalidateReviewData(qc),
  });
}

function invalidateReviewData(qc: ReturnType<typeof useQueryClient>) {
  qc.invalidateQueries({ queryKey: ['review'] });
  qc.invalidateQueries({ queryKey: ['reviews'] });
  qc.invalidateQueries({ queryKey: ['user-reviews'] });
  qc.invalidateQueries({ queryKey: ['feed'] });
}
