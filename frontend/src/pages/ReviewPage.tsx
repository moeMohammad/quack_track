import { useParams } from 'react-router-dom';
import { CLIENT_BUILD_MARKER } from '../buildInfo';
import { tmdbImageUrl } from '../catalog/utils';
import { buildMediaHrefFromTmdb } from '../routing/seoUrls';
import { ReviewCard } from '../reviews/ReviewSection';
import { useReview } from '../reviews/queryHooks';
import { JsonLd } from '../seo/JsonLdScript';
import { buildBreadcrumbJsonLd, buildReviewedMediaJsonLd, buildReviewJsonLd } from '../seo/jsonLd';
import { visibilityRobots } from '../seo/robots';
import { Seo } from '../seo/Seo';
import { plainTextSummary, reviewSeoTitle } from '../seo/utils';

export function ReviewPage() {
  const { reviewId } = useParams<{ reviewId: string }>();
  const review = useReview(reviewId);
  const reviewData = review.data;
  const reviewMediaPath = reviewData
    ? buildMediaHrefFromTmdb(
        reviewData.media.mediaType,
        reviewData.media.tmdbId,
        reviewData.media.parentTitle ?? reviewData.media.title,
        reviewData.media.mediaVariant,
      )
    : null;
  const reviewSchema = reviewData ? buildReviewJsonLd(reviewData) : null;

  return (
    <main className="container page-shell" data-qt-client-build={CLIENT_BUILD_MARKER} style={{ maxWidth: 820 }}>
      {reviewData && reviewMediaPath && reviewSchema && (
        <>
          <Seo
            title={reviewSeoTitle(reviewData.author.username, reviewData.media.title)}
            description={plainTextSummary(
              reviewData.body,
              `${reviewData.author.username} reviewed ${reviewData.media.title} on QuackTrack.`,
            )}
            canonicalPath={`/reviews/${reviewData.id}`}
            imageUrl={tmdbImageUrl(reviewData.media.posterPath, 'w500')}
            robots={visibilityRobots(reviewData.visibility)}
          />
          <JsonLd
            items={[
              buildReviewedMediaJsonLd(reviewData, reviewSchema),
              buildBreadcrumbJsonLd([
                { name: 'Home', path: '/browse' },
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
      ) : review.isError ? (
        <>
          <Seo title="Review Not Found | QuackTrack" robots="noindex,noarchive" />
          <div className="card" style={{ padding: 18, color: 'var(--text-dim)' }}>
            Review not found.
          </div>
        </>
      ) : review.data ? (
        <ReviewCard review={review.data} showMedia linkCardToTarget={false} />
      ) : null}
    </main>
  );
}
