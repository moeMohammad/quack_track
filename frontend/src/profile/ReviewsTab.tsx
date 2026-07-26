import { Skeleton } from '../components/Skeleton';
import { ReviewCard } from '../reviews/ReviewSection';
import { useUserReviews } from '../reviews/queryHooks';

export function ReviewsSkeleton() {
  return (
    <div className="profile-tab-skeleton" aria-label="Loading reviews" aria-busy="true">
      <div style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
        {Array.from({ length: 3 }, (_, index) => (
          <div key={index} className="card" style={{ padding: 18 }}>
            <Skeleton style={{ width: '42%', height: 18, marginBottom: 14 }} />
            <Skeleton style={{ width: '94%', height: 12, marginBottom: 8 }} />
            <Skeleton style={{ width: '78%', height: 12 }} />
          </div>
        ))}
      </div>
    </div>
  );
}

export function ReviewsTab({ username }: { username: string | null }) {
  const reviewsQuery = useUserReviews(username);
  const reviews = reviewsQuery.data?.content ?? [];

  if (reviewsQuery.isLoading) {
    return <ReviewsSkeleton />;
  }

  if (reviewsQuery.isError) {
    return (
      <div style={{ paddingBottom: 80, color: 'var(--text-dim)', fontSize: 14 }}>
        Reviews could not be loaded right now.
      </div>
    );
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
    </div>
  );
}
