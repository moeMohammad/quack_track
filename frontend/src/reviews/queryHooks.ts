import {
  useInfiniteQuery,
  useMutation,
  useQuery,
  useQueryClient,
  type InfiniteData,
  type QueryClient,
} from '@tanstack/react-query';
import type { MediaReview, PagedResponse, ReviewVote } from '../types';
import {
  clearReviewVote,
  deleteReview,
  getOwnReview,
  getReview,
  listReviews,
  listUserReviews,
  upsertReview,
  voteReview,
  type DeleteReviewInput,
  type ReviewDraft,
  type ReviewTargetParams,
} from './api';

type ReviewPages = InfiniteData<PagedResponse<MediaReview>>;

function targetKey(target: ReviewTargetParams) {
  return [
    target.mediaType,
    target.tmdbId,
    target.targetType,
    target.seasonNumber ?? null,
    target.episodeNumber ?? null,
    target.mediaVariant ?? 'main',
  ] as const;
}

const nextReviewPage = (page: PagedResponse<MediaReview>) => (page.last ? undefined : page.page + 1);

const flattenReviewPages = ({ pages }: ReviewPages) => ({ content: pages.flatMap((page) => page.content) });

export function useReviews(target: ReviewTargetParams | null, sort: 'top' | 'recent' = 'top') {
  return useInfiniteQuery({
    queryKey: target ? ['reviews', ...targetKey(target), sort] : ['reviews', 'none'],
    initialPageParam: 0,
    queryFn: ({ pageParam, signal }) =>
      listReviews({ ...(target as ReviewTargetParams), sort }, pageParam, { signal }),
    getNextPageParam: nextReviewPage,
    select: flattenReviewPages,
    enabled: Boolean(target),
    staleTime: 15_000,
  });
}

export function useOwnReview(target: ReviewTargetParams, viewerId: string | undefined) {
  return useQuery({
    queryKey: ['review', 'mine', viewerId, ...targetKey(target)],
    queryFn: ({ signal }) => getOwnReview(target, { signal }),
    enabled: Boolean(viewerId),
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
  return useInfiniteQuery({
    queryKey: username ? ['user-reviews', username.toLowerCase()] : ['user-reviews', 'none'],
    initialPageParam: 0,
    queryFn: ({ pageParam, signal }) => listUserReviews(username as string, pageParam, { signal }),
    getNextPageParam: nextReviewPage,
    select: flattenReviewPages,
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

function updateReviewCaches(qc: QueryClient, reviewId: string, update: (review: MediaReview) => MediaReview) {
  qc.setQueryData<MediaReview>(['review', reviewId], (current) => (current ? update(current) : current));
  updateReviewPages(qc, (review) => (review.id === reviewId ? update(review) : review));
}

export function updateReviewPages(qc: QueryClient, update: (review: MediaReview) => MediaReview) {
  const updatePages = (data: ReviewPages | undefined) =>
    data && { ...data, pages: data.pages.map((page) => ({ ...page, content: page.content.map(update) })) };
  qc.setQueriesData<ReviewPages>({ queryKey: ['reviews'] }, updatePages);
  qc.setQueriesData<ReviewPages>({ queryKey: ['user-reviews'] }, updatePages);
}

function invalidateReviewData(qc: QueryClient) {
  qc.invalidateQueries({ queryKey: ['review'] });
  qc.invalidateQueries({ queryKey: ['reviews'] });
  qc.invalidateQueries({ queryKey: ['user-reviews'] });
  qc.invalidateQueries({ queryKey: ['feed'] });
}
