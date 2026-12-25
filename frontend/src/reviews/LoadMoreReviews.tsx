import { LoadError } from '../components/LoadError';
import type { useReviews } from './queryHooks';

type ReviewsQuery = Pick<
  ReturnType<typeof useReviews>,
  'hasNextPage' | 'isFetchingNextPage' | 'isFetchNextPageError' | 'fetchNextPage'
>;

export function LoadMoreReviews({ query }: { query: ReviewsQuery }) {
  if (!query.hasNextPage) {
    return null;
  }
  if (query.isFetchNextPageError) {
    return <LoadError message="Could not load more reviews." onRetry={() => void query.fetchNextPage()} />;
  }
  return (
    <button
      type="button"
      className="btn"
      onClick={() => void query.fetchNextPage()}
      disabled={query.isFetchingNextPage}
      style={{ alignSelf: 'center', marginTop: 8 }}
    >
      {query.isFetchingNextPage ? 'Loading…' : 'Load more'}
    </button>
  );
}
