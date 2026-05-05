import { useParams } from 'react-router-dom';
import { ReviewCard } from '../reviews/ReviewSection';
import { useReview } from '../reviews/queryHooks';

export function ReviewPage() {
  const { reviewId } = useParams<{ reviewId: string }>();
  const review = useReview(reviewId);

  return (
    <main className="container page-shell" style={{ maxWidth: 820 }}>
      {review.isLoading ? (
        <div className="card" style={{ padding: 18, color: 'var(--text-dim)' }}>
          Loading review...
        </div>
      ) : review.isError ? (
        <div className="card" style={{ padding: 18, color: 'var(--text-dim)' }}>
          Review not found.
        </div>
      ) : review.data ? (
        <ReviewCard review={review.data} showMedia linkCardToTarget={false} />
      ) : null}
    </main>
  );
}
