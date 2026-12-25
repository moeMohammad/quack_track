import { useLocation, useParams } from 'react-router-dom';
import { isNotFoundError } from '../api/client';
import { ActivityCard } from '../components/ActivityCard';
import { LoadError } from '../components/LoadError';
import { usePost } from '../posts/queryHooks';
import { Seo } from '../seo/Seo';
import { NOINDEX_ROBOTS } from '../seo/robots';
import { plainTextSummary } from '../seo/utils';

export function PostPage() {
  const { postId } = useParams<{ postId: string }>();
  const location = useLocation();
  const post = usePost(postId ?? null);
  const highlightCommentId = location.hash.startsWith('#comment-')
    ? location.hash.replace('#comment-', '')
    : null;
  const notFound = isNotFoundError(post.error);
  const postData = notFound ? undefined : post.data;

  return (
    <main className="container page-shell" style={{ maxWidth: 820 }}>
      {postData && (
        <Seo
          title={`${postData.actor.username}'s Post | QuackTrack`}
          description={plainTextSummary(
            postData.body,
            `${postData.actor.username} shared an update on QuackTrack.`,
          )}
          canonicalPath={`/posts/${postData.id}`}
          imageUrl={postData.actor.avatarUrl}
          robots={NOINDEX_ROBOTS}
        />
      )}
      {post.isLoading ? (
        <div className="card" style={{ padding: 24, color: 'var(--text-dim)', textAlign: 'center', fontSize: 13 }}>
          Loading post…
        </div>
      ) : notFound ? (
        <>
          <Seo title="Post Not Found | QuackTrack" robots="noindex,noarchive" />
          <div className="card" style={{ padding: 24, color: 'var(--text-dim)', textAlign: 'center', fontSize: 13 }}>
            Post not found
          </div>
        </>
      ) : postData ? (
        <>
          <h1 style={{ margin: '0 0 16px', fontSize: 22, fontWeight: 700, letterSpacing: '-0.02em' }}>
            Post by {postData.actor.username}
          </h1>
          <ActivityCard
            item={postData}
            defaultCommentsOpen
            commentsPageSize={100}
            commentsSort="oldest"
            highlightCommentId={highlightCommentId}
            fullThread
          />
        </>
      ) : post.isError ? (
        <LoadError message="Could not load this post." onRetry={() => void post.refetch()} />
      ) : null}
    </main>
  );
}
