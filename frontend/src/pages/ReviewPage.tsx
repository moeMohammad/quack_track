import { useParams } from 'react-router-dom';
import { isNotFoundError } from '../api/client';
import { CLIENT_BUILD_MARKER } from '../buildInfo';
import { tmdbImageUrl } from '../catalog/utils';
import { LoadError } from '../components/LoadError';
import { buildEntryHref } from '../routing/seoUrls';
import { ReviewCard } from '../reviews/ReviewSection';
import { useReview } from '../reviews/queryHooks';
import { JsonLd } from '../seo/JsonLdScript';
import { buildBreadcrumbJsonLd, buildReviewedMediaJsonLd } from '../seo/jsonLd';
import { reviewRobots } from '../seo/robots';
import { Seo } from '../seo/Seo';
import { plainTextSummary, reviewSeoTitle, reviewSubject } from '../seo/utils';

export function ReviewPage() {
  const { reviewId } = useParams<{ reviewId: string }>();
  const review = useReview(reviewId);
  const reviewData = isNotFoundError(review.error) ? undefined : review.data;
  const reviewMediaPath = reviewData ? buildEntryHref(reviewData.media) : null;

  return (
    <main className="container page-shell" data-qt-client-build={CLIENT_BUILD_MARKER} style={{ maxWidth: 820 }}>
      {reviewData && reviewMediaPath && (
        <>
          <Seo
            title={reviewSeoTitle(reviewData.author.username, reviewSubject(reviewData))}
            description={plainTextSummary(
              reviewData.body,
              `${reviewData.author.username} reviewed ${reviewSubject(reviewData)} on QuackTrack.`,
            )}
            canonicalPath={`/reviews/${reviewData.id}`}
            imageUrl={tmdbImageUrl(reviewData.media.posterPath, 'w500')}
            robots={reviewRobots(reviewData.visibility, reviewData.body)}
          />
          <JsonLd
            items={[
              buildReviewedMediaJsonLd(reviewData),
              buildBreadcrumbJsonLd([
                { name: 'Home', path: '/' },
                { name: reviewData.media.title, path: reviewMediaPath },
                { name: `${reviewData.author.username}'s Review`, path: `/reviews/${reviewData.id}` },
              ]),
            ]}
          />
        </>
      )}
      {review.isLoading ? (
        <div className="card" style={{ padding: 18, color: 'var(--text-dim)' }}>
          Loading review...
        </div>
      ) : isNotFoundError(review.error) ? (
        <>
          <Seo title="Review Not Found | QuackTrack" robots="noindex,noarchive" />
          <div className="card" style={{ padding: 18, color: 'var(--text-dim)' }}>
            Review not found.
          </div>
        </>
      ) : review.isLoadingError ? (
        <LoadError message="Could not load this review." onRetry={() => void review.refetch()} />
      ) : review.data ? (
        <>
          <h1 style={{ margin: '0 0 16px', fontSize: 22, fontWeight: 700, letterSpacing: '-0.02em' }}>
            {review.data.author.username}&apos;s Review of {reviewSubject(review.data)}
          </h1>
          <ReviewCard review={review.data} showMedia linkCardToTarget={false} />
        </>
      ) : null}
    </main>
  );
}
