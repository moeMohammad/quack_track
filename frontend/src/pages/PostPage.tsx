import { useLocation, useParams } from 'react-router-dom';
import { ActivityCard } from '../components/ActivityCard';
import { usePost } from '../posts/queryHooks';

export function PostPage() {
  const { postId } = useParams<{ postId: string }>();
  const location = useLocation();
  const post = usePost(postId ?? null);
  const highlightCommentId = location.hash.startsWith('#comment-')
    ? location.hash.replace('#comment-', '')
    : null;

  return (
    <div className="container" style={{ paddingTop: 32, paddingBottom: 80, maxWidth: 820 }}>
      {post.isLoading ? (
        <div className="card" style={{ padding: 24, color: 'var(--text-dim)', textAlign: 'center', fontSize: 13 }}>
          Loading post…
        </div>
      ) : post.isError ? (
        <div className="card" style={{ padding: 24, color: 'var(--text-dim)', textAlign: 'center', fontSize: 13 }}>
          Post not found
        </div>
      ) : post.data ? (
        <ActivityCard
          item={post.data}
          defaultCommentsOpen
          commentsPageSize={100}
          commentsSort="oldest"
          highlightCommentId={highlightCommentId}
          fullThread
        />
      ) : null}
    </div>
  );
}
