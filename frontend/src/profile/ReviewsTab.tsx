import { LoadError } from '../components/LoadError';
import { LoadMoreReviews } from '../reviews/LoadMoreReviews';
import { ReviewCard } from '../reviews/ReviewSection';
import { useUserReviews } from '../reviews/queryHooks';
import { ReviewsTabLoadingSkeleton } from './tabSkeletons';

export function ReviewsTab({ username }: { username: string | null }) {
  const reviewsQuery = useUserReviews(username);
  const reviews = reviewsQuery.data?.content ?? [];

  if (reviewsQuery.isLoading) {
    return <ReviewsTabLoadingSkeleton />;
  }

  if (reviewsQuery.isLoadingError) {
    return <LoadError message="Could not load reviews." onRetry={() => void reviewsQuery.refetch()} />;
  }

  if (reviews.length === 0) {
    return (
      <div style={{ paddingBottom: 80, color: 'var(--text-dim)', fontSize: 14 }}>
        {username ? `${username} has not written any reviews yet.` : "You haven't written any reviews yet."}
      </div>
    );
  }

  return (
    <div style={{ paddingBottom: 80, display: 'flex', flexDirection: 'column', gap: 12 }}>
      {reviews.map((review) => (
        <ReviewCard key={review.id} review={review} showMedia />
      ))}
      <LoadMoreReviews query={reviewsQuery} />
    </div>
  );
}
