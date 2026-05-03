import { useEffect, useMemo, useRef, useState } from 'react';
import { Link } from 'react-router-dom';
import { useMe } from '../auth/queryHooks';
import { useCreatePostComment, usePostComments } from '../posts/queryHooks';
import type { PostComment } from '../posts/api';
import { Avatar } from './Avatar';
import { MarkdownContent } from './MarkdownContent';
import { MarkdownToolbar } from './MarkdownToolbar';

const COMMENT_MAX_LEN = 1000;
const EMPTY_COMMENTS: PostComment[] = [];

interface Props {
  postId: string;
  pageSize?: number;
  sort?: 'oldest' | 'recent';
  highlightCommentId?: string | null;
  fullThread?: boolean;
}

export function PostCommentsPanel({
  postId,
  pageSize = 3,
  sort = 'recent',
  highlightCommentId,
  fullThread = false,
}: Props) {
  const me = useMe();
  const commentsQuery = usePostComments(postId, { enabled: true, size: pageSize, sort });
  const createComment = useCreatePostComment();
  const [draft, setDraft] = useState('');
  const [replyTarget, setReplyTarget] = useState<PostComment | null>(null);
  const [error, setError] = useState<string | null>(null);
  const textareaRef = useRef<HTMLTextAreaElement>(null);
  const comments = commentsQuery.data?.content ?? EMPTY_COMMENTS;
  const total = commentsQuery.data?.totalElements ?? comments.length;
  const showRenderedDraft = draft.trim().length > 0 && hasMarkdownSyntax(draft);

  useEffect(() => {
    if (!highlightCommentId || commentsQuery.isLoading) return;
    const node = document.getElementById(`comment-${highlightCommentId}`);
    if (node) {
      node.scrollIntoView({ block: 'center' });
    }
  }, [commentsQuery.isLoading, highlightCommentId, comments.length]);

  const orderedComments = useMemo(() => {
    if (sort !== 'recent') return comments;
    return [...comments].reverse();
  }, [comments, sort]);
  const displayedComments = useMemo(() => groupRepliesUnderRoots(orderedComments), [orderedComments]);

  const submit = async () => {
    const body = draft.trim();
    if (!body) return;
    setError(null);
    try {
      await createComment.mutateAsync({
        postId,
        body,
        parentCommentId: replyTarget?.id ?? null,
      });
      setDraft('');
      setReplyTarget(null);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not comment right now.');
    }
  };

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
      {commentsQuery.isLoading ? (
        <div style={{ color: 'var(--text-dim)', fontSize: 12 }}>Loading comments…</div>
      ) : orderedComments.length === 0 ? (
        <div style={{ color: 'var(--text-dim)', fontSize: 12 }}>No comments yet</div>
      ) : (
        <div style={{ display: 'flex', flexDirection: 'column', gap: 10 }}>
          {displayedComments.map((comment) => (
            <CommentRow
              key={comment.id}
              comment={comment}
              highlighted={comment.id === highlightCommentId}
              onReply={() => setReplyTarget(comment)}
            />
          ))}
        </div>
      )}

      {!fullThread && total > comments.length && (
        <Link
          to={`/posts/${postId}`}
          style={{ color: 'var(--accent)', fontSize: 12, fontWeight: 600, textDecoration: 'none', alignSelf: 'flex-start' }}
        >
          Show all comments
        </Link>
      )}

      {me.data ? (
        <div style={{ display: 'flex', gap: 10, alignItems: 'flex-start' }}>
          <Avatar name={me.data.username} imageUrl={me.data.avatarUrl} hue={28} size={28} />
          <div style={{ flex: 1, minWidth: 0 }}>
            {replyTarget && (
              <div style={{ color: 'var(--text-dim)', fontSize: 12, marginBottom: 6 }}>
                Replying to{' '}
                <span style={{ color: 'var(--accent)', fontWeight: 600 }}>@{replyTarget.author.username}</span>{' '}
                <button
                  type="button"
                  onClick={() => setReplyTarget(null)}
                  style={{ color: 'var(--text-mute)', fontSize: 12, padding: 0 }}
                >
                  Cancel
                </button>
              </div>
            )}
            <textarea
              ref={textareaRef}
              value={draft}
              onChange={(event) => {
                if (error) setError(null);
                setDraft(event.currentTarget.value.slice(0, COMMENT_MAX_LEN));
              }}
              placeholder={replyTarget ? `Reply to @${replyTarget.author.username}…` : 'Write a comment…'}
              style={{
                width: '100%',
                minHeight: 42,
                resize: 'vertical',
                background: 'var(--bg-card)',
                color: 'var(--text)',
                border: '1px solid var(--border)',
                borderRadius: 6,
                outline: 'none',
                padding: '8px 10px',
                fontSize: 13,
                fontFamily: 'inherit',
                lineHeight: 1.45,
              }}
            />
            {showRenderedDraft && (
              <div
                aria-label={replyTarget ? 'Rendered reply draft' : 'Rendered comment draft'}
                style={{
                  marginTop: 8,
                  padding: '8px 10px',
                  border: '1px solid var(--border-soft)',
                  borderRadius: 6,
                  background: 'color-mix(in srgb, var(--bg-card) 72%, transparent)',
                  color: 'var(--text-dim)',
                  fontSize: 13,
                  lineHeight: 1.45,
                }}
              >
                {replyTarget && (
                  <>
                    <Link
                      to={`/u/${encodeURIComponent(replyTarget.author.username)}`}
                      className="comment-reply-mention"
                      style={{ color: 'var(--accent)', fontWeight: 700, textDecoration: 'none' }}
                    >
                      @{replyTarget.author.username}
                    </Link>{' '}
                  </>
                )}
                <MarkdownContent
                  className={replyTarget ? 'comment-body-markdown-inline' : undefined}
                  content={draft}
                />
              </div>
            )}
            <div style={{ display: 'flex', justifyContent: 'space-between', gap: 8, marginTop: 8, alignItems: 'center' }}>
              <div style={{ display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}>
                <MarkdownToolbar
                  textareaRef={textareaRef}
                  value={draft}
                  onChange={(next) => {
                    if (error) setError(null);
                    setDraft(next.slice(0, COMMENT_MAX_LEN));
                  }}
                  maxLength={COMMENT_MAX_LEN}
                />
                <div style={{ color: error ? 'oklch(70% 0.16 25)' : 'var(--text-mute)', fontSize: 11 }}>
                  {error ?? `${draft.length}/${COMMENT_MAX_LEN}`}
                </div>
              </div>
              <button
                className="btn btn-primary"
                type="button"
                disabled={!draft.trim() || createComment.isPending}
                onClick={submit}
                style={{ padding: '6px 12px', fontSize: 12 }}
              >
                {createComment.isPending ? 'Posting…' : 'Comment'}
              </button>
            </div>
          </div>
        </div>
      ) : (
        <Link to="/login" style={{ color: 'var(--accent)', fontSize: 12, fontWeight: 600, textDecoration: 'none' }}>
          Log in to comment
        </Link>
      )}
    </div>
  );
}

function CommentRow({
  comment,
  highlighted,
  onReply,
}: {
  comment: PostComment;
  highlighted: boolean;
  onReply: () => void;
}) {
  const isReply = Boolean(comment.parentCommentId);

  return (
    <div
      id={`comment-${comment.id}`}
      style={{
        display: 'flex',
        gap: 10,
        padding: highlighted ? 8 : 0,
        margin: highlighted ? -8 : 0,
        marginLeft: isReply ? 38 : highlighted ? -8 : 0,
        borderRadius: 6,
        background: highlighted ? 'color-mix(in srgb, var(--accent) 16%, transparent)' : 'transparent',
        scrollMarginTop: 86,
      }}
    >
      <Link to={`/u/${encodeURIComponent(comment.author.username)}`} style={{ flexShrink: 0 }}>
        <Avatar name={comment.author.username} imageUrl={comment.author.avatarUrl} hue={28} size={28} />
      </Link>
      <div style={{ minWidth: 0, flex: 1 }}>
        <div style={{ display: 'flex', gap: 8, alignItems: 'baseline', flexWrap: 'wrap' }}>
          <Link
            to={`/u/${encodeURIComponent(comment.author.username)}`}
            style={{ color: 'var(--accent)', fontSize: 12.5, fontWeight: 700, textDecoration: 'none' }}
          >
            {comment.author.username}
          </Link>
          <span style={{ color: 'var(--text-mute)', fontSize: 11 }}>{timeAgo(comment.createdAt)} ago</span>
        </div>
        <div
          className="comment-body-line"
          style={{ color: 'var(--text-dim)', fontSize: 13, lineHeight: 1.45, marginTop: 3 }}
        >
          {comment.replyToUser && (
            <>
              <Link
                to={`/u/${encodeURIComponent(comment.replyToUser.username)}`}
                className="comment-reply-mention"
                style={{ color: 'var(--accent)', fontWeight: 700, textDecoration: 'none' }}
              >
                @{comment.replyToUser.username}
              </Link>{' '}
            </>
          )}
          <MarkdownContent
            className={comment.replyToUser ? 'comment-body-markdown-inline' : undefined}
            content={comment.body}
          />
        </div>
        <button
          type="button"
          onClick={onReply}
          style={{ color: 'var(--text-mute)', fontSize: 11.5, padding: '4px 0 0', fontWeight: 600 }}
        >
          Reply
        </button>
      </div>
    </div>
  );
}

function groupRepliesUnderRoots(comments: PostComment[]) {
  const byId = new Map(comments.map((comment) => [comment.id, comment]));
  const rootById = new Map<string, string | null>();

  for (const comment of comments) {
    rootById.set(comment.id, findRootCommentId(comment, byId));
  }

  const repliesByRoot = new Map<string, PostComment[]>();
  for (const comment of comments) {
    const rootId = rootById.get(comment.id);
    if (!rootId || rootId === comment.id) continue;
    const replies = repliesByRoot.get(rootId) ?? [];
    replies.push(comment);
    repliesByRoot.set(rootId, replies);
  }

  const displayed: PostComment[] = [];
  const displayedIds = new Set<string>();
  const pushComment = (comment: PostComment) => {
    if (displayedIds.has(comment.id)) return;
    displayed.push(comment);
    displayedIds.add(comment.id);
  };

  for (const comment of comments) {
    const rootId = rootById.get(comment.id);
    if (rootId && rootId !== comment.id) continue;

    pushComment(comment);
    for (const reply of repliesByRoot.get(comment.id) ?? []) {
      pushComment(reply);
    }
  }

  for (const comment of comments) {
    pushComment(comment);
  }

  return displayed;
}

function findRootCommentId(comment: PostComment, commentsById: Map<string, PostComment>) {
  let current = comment;
  const seen = new Set<string>();

  while (current.parentCommentId) {
    if (seen.has(current.id)) return current.id;
    seen.add(current.id);

    const parent = commentsById.get(current.parentCommentId);
    if (!parent) return null;
    current = parent;
  }

  return current.id;
}

function hasMarkdownSyntax(value: string) {
  return /(\*\*|\*[^*\s]|~~|\|\||`|^#{1,6}\s|^>\s|^\s*[-*+]\s|^\s*\d+\.\s|\[[^\]]+\]\([^)]+\))/m.test(value);
}

function timeAgo(iso: string): string {
  const then = new Date(iso).getTime();
  if (Number.isNaN(then)) return '';
  const seconds = Math.max(0, Math.floor((Date.now() - then) / 1000));
  if (seconds < 60) return `${seconds}s`;
  const minutes = Math.floor(seconds / 60);
  if (minutes < 60) return `${minutes}m`;
  const hours = Math.floor(minutes / 60);
  if (hours < 24) return `${hours}h`;
  const days = Math.floor(hours / 24);
  if (days < 30) return `${days}d`;
  const months = Math.floor(days / 30);
  if (months < 12) return `${months}mo`;
  return `${Math.floor(months / 12)}y`;
}
