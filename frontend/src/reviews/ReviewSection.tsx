import { useDeferredValue, useEffect, useRef, useState, type KeyboardEvent, type MouseEvent } from 'react';
import { Link, useLocation, useNavigate } from 'react-router-dom';
import { isNotFoundError } from '../api/client';
import { CLIENT_BUILD_MARKER } from '../buildInfo';
import { buildReviewTargetHref, buildUserHref } from '../routing/seoUrls';
import type {
  MediaReview,
  MediaType,
  MediaVariant,
  ReviewSentiment,
  ReviewTargetType,
  ReviewVote,
} from '../types';
import { useMe } from '../auth/queryHooks';
import { Avatar } from '../components/Avatar';
import { FlagIcon, ShareIcon, TrashIcon } from '../components/CardActionIcons';
import { LoadError } from '../components/LoadError';
import { MarkdownContent } from '../components/MarkdownContent';
import { MarkdownToolbar } from '../components/MarkdownToolbar';
import { CriticBadge } from '../components/CriticBadge';
import { UserRoleTag } from '../components/UserRoleTag';
import { useAutosizeTextarea } from '../components/useAutosizeTextarea';
import { ConfirmDialog } from '../moderation/ConfirmDialog';
import { ModerationDialog, type ModerationAction } from '../moderation/ModerationDialog';
import { ShareCopyToast, type ShareCopyToastNotice } from '../moderation/ShareCopyToast';
import { shareOrCopyUrl } from '../moderation/share';
import { isPrivilegedUserRole } from '../users/roles';
import { formatShortDate } from '../utils';
import { LoadMoreReviews } from './LoadMoreReviews';
import {
  useClearReviewVote,
  useDeleteReview,
  useOwnReview,
  useReview,
  useReviews,
  useUpsertReview,
  useVoteReview,
} from './queryHooks';
import type { ReviewTargetParams } from './api';

const REVIEW_MAX = 5000;

const SENTIMENTS: Array<{ value: ReviewSentiment; label: string }> = [
  { value: 'bad', label: 'Bad' },
  { value: 'meh', label: 'Meh' },
  { value: 'good', label: 'Good' },
];

interface Props {
  mediaType: MediaType;
  mediaVariant?: MediaVariant;
  tmdbId: number;
  targetType: ReviewTargetType;
  seasonNumber?: number | null;
  episodeNumber?: number | null;
  title: string;
  topSpacing?: number;
  reviewDisabledReason?: string | null;
}

export function ReviewSection({
  mediaType,
  mediaVariant = 'main',
  tmdbId,
  targetType,
  seasonNumber = null,
  episodeNumber = null,
  title,
  topSpacing,
  reviewDisabledReason = null,
}: Props) {
  const [sort, setSort] = useState<'top' | 'recent'>('top');
  const target: ReviewTargetParams = { mediaType, mediaVariant, tmdbId, targetType, seasonNumber, episodeNumber };
  const reviewsQuery = useReviews(target, sort);
  const loadedReviews = reviewsQuery.data?.content ?? [];
  const me = useMe();
  const ownReviewQuery = useOwnReview(target, me.data?.id);
  const ownReview = ownReviewQuery.data;
  const { hash } = useLocation();
  const linkedReviewId = hash.startsWith('#review-') ? hash.slice('#review-'.length) : null;
  const linkedReviewIsOnLaterPage =
    Boolean(reviewsQuery.hasNextPage) && !loadedReviews.some((review) => review.id === linkedReviewId);
  const linkedReviewQuery = useReview(linkedReviewIsOnLaterPage ? linkedReviewId : null);
  const linkedReview = isNotFoundError(linkedReviewQuery.error) ? undefined : linkedReviewQuery.data;
  const reviews =
    linkedReviewIsOnLaterPage && linkedReview && reviewMatchesTarget(linkedReview, target)
      ? [linkedReview, ...loadedReviews]
      : loadedReviews;
  const linkedReviewShown = reviews.some((review) => review.id === linkedReviewId);
  const scrolledToReviewRef = useRef<string | null>(null);
  const composerKey = [
    mediaType,
    mediaVariant,
    tmdbId,
    targetType,
    seasonNumber ?? 'all',
    episodeNumber ?? 'all',
    ownReview?.id ?? 'new',
  ].join(':');

  useEffect(() => {
    if (!linkedReviewId || !linkedReviewShown || scrolledToReviewRef.current === linkedReviewId) return;
    scrolledToReviewRef.current = linkedReviewId;
    window.requestAnimationFrame(() => {
      document.getElementById(reviewAnchorId(linkedReviewId))?.scrollIntoView({ block: 'center' });
    });
  }, [linkedReviewId, linkedReviewShown]);

  return (
    <section data-qt-client-build={CLIENT_BUILD_MARKER} style={{ marginTop: topSpacing, marginBottom: 32 }}>
      <div className="section-head">
        <h2>{title}</h2>
        <SortToggle sort={sort} onChange={setSort} />
      </div>

      {me.data ? reviewDisabledReason ? (
        <div className="card" style={{ padding: 14, marginBottom: 12, color: 'var(--text-dim)', fontSize: 13 }}>
          {reviewDisabledReason}
        </div>
      ) : ownReviewQuery.isLoadingError ? (
        <div style={{ marginBottom: 12 }}>
          <LoadError message="Could not load your review." onRetry={() => void ownReviewQuery.refetch()} />
        </div>
      ) : ownReview === undefined ? (
        <div className="card" style={{ padding: 14, marginBottom: 12, color: 'var(--text-dim)', fontSize: 13 }}>
          Loading your review…
        </div>
      ) : (
        <ReviewComposer key={composerKey} target={target} existingReview={ownReview} />
      ) : (
        <div className="card" style={{ padding: 14, marginBottom: 12, color: 'var(--text-dim)', fontSize: 13 }}>
          <Link to="/login" style={{ color: 'var(--accent)', fontWeight: 700, textDecoration: 'none' }}>
            Log in
          </Link>{' '}
          to write a review.
        </div>
      )}

      {reviewsQuery.isLoading ? (
        <div className="card" style={{ padding: 18, color: 'var(--text-dim)' }}>Loading reviews…</div>
      ) : reviewsQuery.isLoadingError ? (
        <LoadError message="Could not load reviews." onRetry={() => void reviewsQuery.refetch()} />
      ) : reviews.length === 0 ? (
        <div className="card" style={{ padding: 18, color: 'var(--text-dim)' }}>
          No reviews yet.
        </div>
      ) : (
        <div style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
          {reviews.map((review) => (
            <ReviewCard key={review.id} review={review} />
          ))}
          <LoadMoreReviews query={reviewsQuery} />
        </div>
      )}
    </section>
  );
}

function SortToggle({ sort, onChange }: { sort: 'top' | 'recent'; onChange: (sort: 'top' | 'recent') => void }) {
  return (
    <div
      role="tablist"
      aria-label="Review sort"
      style={{
        display: 'inline-flex',
        gap: 3,
        background: 'var(--bg-card)',
        border: '1px solid var(--border-soft)',
        borderRadius: 7,
        padding: 2,
      }}
    >
      {(['top', 'recent'] as const).map((value) => (
        <button
          key={value}
          type="button"
          role="tab"
          aria-selected={sort === value}
          onClick={() => onChange(value)}
          style={{
            height: 26,
            padding: '0 10px',
            borderRadius: 5,
            background: sort === value ? 'var(--bg-hover)' : 'transparent',
            color: sort === value ? 'var(--text)' : 'var(--text-dim)',
            fontSize: 12,
            fontWeight: 700,
            textTransform: 'capitalize',
          }}
        >
          {value}
        </button>
      ))}
    </div>
  );
}

function ReviewComposer({
  target,
  existingReview,
}: {
  target: ReviewTargetParams;
  existingReview: MediaReview | null;
}) {
  const textareaRef = useRef<HTMLTextAreaElement>(null);
  const upsert = useUpsertReview(target);
  const deleteReview = useDeleteReview();
  const [body, setBody] = useState(existingReview?.body ?? '');
  const deferredBody = useDeferredValue(body);
  const [sentiment, setSentiment] = useState<ReviewSentiment | null>(existingReview?.sentiment ?? null);
  const [error, setError] = useState<string | null>(null);
  const [deleteDialogOpen, setDeleteDialogOpen] = useState(false);
  useAutosizeTextarea(textareaRef, body);

  const submit = async () => {
    if (!body.trim()) return;
    setError(null);
    try {
      await upsert.mutateAsync({ body: body.trim(), sentiment });
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not save review');
    }
  };

  const remove = async () => {
    if (!existingReview) return;
    setError(null);
    try {
      await deleteReview.mutateAsync({ reviewId: existingReview.id, reason: null, warnUser: false });
      setBody('');
      setSentiment(null);
      setDeleteDialogOpen(false);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not delete review');
    }
  };

  return (
    <div className="card" style={{ padding: 14, marginBottom: 12 }}>
      <textarea
        ref={textareaRef}
        value={body}
        onChange={(event) => {
          if (error) setError(null);
          setBody(event.currentTarget.value.slice(0, REVIEW_MAX));
        }}
        placeholder={existingReview ? 'Update your review…' : 'Write a review…'}
        style={{
          width: '100%',
          minHeight: 84,
          resize: 'none',
          overflowY: 'hidden',
          background: 'transparent',
          color: 'var(--text)',
          border: 'none',
          outline: 'none',
          padding: 0,
          fontSize: 14,
          fontFamily: 'inherit',
          lineHeight: 1.55,
        }}
      />

      <div className="review-composer-footer">
        <div className="review-composer-tools">
          <MarkdownToolbar
            textareaRef={textareaRef}
            value={body}
            onChange={(next) => setBody(next.slice(0, REVIEW_MAX))}
            maxLength={REVIEW_MAX}
          />
          <SentimentPicker value={sentiment} onChange={setSentiment} />
          <span style={{ color: error ? 'oklch(70% 0.16 25)' : 'var(--text-mute)', fontSize: 11 }}>
            {error ?? `${body.length}/${REVIEW_MAX}`}
          </span>
        </div>
        <div className="review-composer-actions">
          {existingReview && (
            <button
              type="button"
              className="btn"
              onClick={() => {
                setError(null);
                setDeleteDialogOpen(true);
              }}
              disabled={deleteReview.isPending}
              style={{ padding: '7px 12px', fontSize: 12 }}
            >
              Delete
            </button>
          )}
          <button
            type="button"
            className="btn btn-primary"
            onClick={submit}
            disabled={!body.trim() || upsert.isPending}
            style={{ padding: '7px 12px', fontSize: 12 }}
          >
            {upsert.isPending ? 'Saving…' : existingReview ? 'Update review' : 'Post review'}
          </button>
        </div>
      </div>

      {body.trim() && (
        <div
          style={{
            marginTop: 12,
            padding: 12,
            background: 'var(--bg-card)',
            border: '1px solid var(--border-soft)',
            borderRadius: 6,
          }}
        >
          <MarkdownContent content={deferredBody} />
        </div>
      )}
      {deleteDialogOpen && (
        <ConfirmDialog
          title="Delete review"
          message="Are you sure you want to delete this review?"
          confirmLabel="Delete review"
          pending={deleteReview.isPending}
          error={error}
          onCancel={() => setDeleteDialogOpen(false)}
          onConfirm={() => void remove()}
        />
      )}
    </div>
  );
}

function SentimentPicker({
  value,
  onChange,
}: {
  value: ReviewSentiment | null;
  onChange: (value: ReviewSentiment | null) => void;
}) {
  return (
    <div
      aria-label="Review sentiment"
      style={{
        display: 'inline-flex',
        gap: 3,
        padding: 2,
        border: '1px solid var(--border-soft)',
        borderRadius: 7,
      }}
    >
      {SENTIMENTS.map((item) => (
        <button
          key={item.value}
          type="button"
          title={item.label}
          aria-label={item.label}
          onClick={() => onChange(value === item.value ? null : item.value)}
          style={{
            width: 28,
            height: 28,
            borderRadius: 5,
            color: value === item.value ? 'var(--accent)' : 'var(--text-dim)',
            background: value === item.value ? 'var(--bg-hover)' : 'transparent',
            fontSize: 16,
            fontWeight: 700,
          }}
        >
          <SentimentFaceIcon sentiment={item.value} />
        </button>
      ))}
    </div>
  );
}

export function ReviewCard({
  review,
  showMedia = false,
  linkCardToTarget: navigatesToReview = showMedia,
}: {
  review: MediaReview;
  showMedia?: boolean;
  linkCardToTarget?: boolean;
}) {
  const me = useMe();
  const navigate = useNavigate();
  const voteReview = useVoteReview();
  const clearVote = useClearReviewVote();
  const deleteReview = useDeleteReview();
  const [moderationAction, setModerationAction] = useState<ModerationAction | null>(null);
  const [shareNotice, setShareNotice] = useState<ShareCopyToastNotice | null>(null);
  const detailHref = `${buildReviewTargetHref(review.media, review.seasonNumber, review.episodeNumber)}#${reviewAnchorId(review.id)}`;
  const shareHref = `/reviews/${review.id}`;
  const viewer = me.data;
  const viewerIsStaff = isPrivilegedUserRole(viewer?.role);
  const canDeleteReview = Boolean(viewer && (review.ownedByViewer || viewerIsStaff));
  const canReportReview = Boolean(viewer && !review.ownedByViewer && !viewerIsStaff);

  const handleShare = async () => {
    const result = await shareOrCopyUrl(`Review by ${review.author.username}`, shareHref);
    setShareNotice((current) => (result === 'shared' ? null : { id: (current?.id ?? 0) + 1, result }));
  };

  const stopCardNavigation = (event: KeyboardEvent<HTMLElement> | MouseEvent<HTMLElement>) => {
    event.stopPropagation();
  };

  const openReview = () => {
    navigate(detailHref);
  };

  const handleCardKeyDown = (event: KeyboardEvent<HTMLElement>) => {
    if (event.key !== 'Enter' && event.key !== ' ') return;
    event.preventDefault();
    openReview();
  };

  const toggleVote = (vote: ReviewVote) => {
    if (viewer === null) {
      navigate('/login');
      return;
    }
    if (review.viewerVote === vote) {
      clearVote.mutate(review.id);
      return;
    }
    voteReview.mutate({ reviewId: review.id, vote });
  };

  const openDeleteDialog = () => {
    deleteReview.reset();
    setModerationAction('delete');
  };

  const closeModerationDialog = () => setModerationAction(null);


  return (
    <>
      <article
        id={reviewAnchorId(review.id)}
        className="card review-card"
        role={navigatesToReview ? 'link' : undefined}
        aria-label={`${review.author.username}'s review of ${review.media.title}`}
        tabIndex={navigatesToReview ? 0 : undefined}
        onClick={navigatesToReview ? openReview : undefined}
        onKeyDown={navigatesToReview ? handleCardKeyDown : undefined}
        style={{ padding: 18, scrollMarginTop: 80, cursor: navigatesToReview ? 'pointer' : 'default' }}
      >
        <div style={{ display: 'flex', alignItems: 'center', gap: 10, marginBottom: 10 }}>
          <Link
            to={buildUserHref(review.author.username)}
            onClick={stopCardNavigation}
            onKeyDown={stopCardNavigation}
            style={{ display: 'inline-flex' }}
          >
            <Avatar
              name={review.author.username}
              imageUrl={review.author.avatarUrl}
              hue={(review.author.username.length * 31) % 360}
              size={32}
            />
          </Link>
          <div style={{ flex: 1, minWidth: 0 }}>
            <div className="review-card-author-line">
              <Link
                to={buildUserHref(review.author.username)}
                onClick={stopCardNavigation}
                onKeyDown={stopCardNavigation}
                style={{ color: 'var(--text)', textDecoration: 'none', fontSize: 13, fontWeight: 700 }}
              >
                {review.author.username}
              </Link>
              <UserRoleTag role={review.author.role} />
              <CriticBadge isCritic={review.author.isCritic} />
            </div>
            <div style={{ fontSize: 11, color: 'var(--text-mute)', marginTop: 2 }}>
              {formatShortDate(review.updatedAt)}
            </div>
          </div>
          <div
            className="review-card-header-actions"
            aria-label="Review actions"
            onClick={stopCardNavigation}
            onKeyDown={stopCardNavigation}
          >
            <div className="review-card-action-strip">
              <button
                type="button"
                className="activity-card-icon-action"
                onClick={() => void handleShare()}
                aria-label="Share review"
                title="Share"
              >
                <ShareIcon />
              </button>
              {canDeleteReview ? (
                <button
                  type="button"
                  className="activity-card-icon-action"
                  onClick={openDeleteDialog}
                  aria-label="Delete review"
                  title="Delete"
                >
                  <TrashIcon />
                </button>
              ) : canReportReview ? (
                <button
                  type="button"
                  className="activity-card-icon-action"
                  onClick={() => setModerationAction('report')}
                  aria-label="Report review"
                  title="Report"
                >
                  <FlagIcon />
                </button>
              ) : null}
            </div>
            {review.sentiment && <SentimentBadge sentiment={review.sentiment} />}
          </div>
        </div>

        {showMedia && (
          <Link
            to={detailHref}
            onClick={stopCardNavigation}
            onKeyDown={stopCardNavigation}
            style={{
              display: 'inline-flex',
              gap: 8,
              color: 'var(--accent)',
              textDecoration: 'none',
              fontSize: 12,
              fontWeight: 700,
              marginBottom: 8,
            }}
          >
            <span>{review.media.title}</span>
            <span style={{ color: 'var(--text-mute)' }}>{reviewTargetLabel(review)}</span>
          </Link>
        )}

        <MarkdownContent content={review.body} />

        <div style={{ display: 'flex', gap: 14, marginTop: 12, alignItems: 'center', color: 'var(--text-mute)' }}>
          <VoteButton
            label="Upvote review"
            active={review.viewerVote === 'upvote'}
            count={review.upvoteCount}
            onClick={() => toggleVote('upvote')}
            disabled={review.ownedByViewer || voteReview.isPending || clearVote.isPending}
            symbol="↑"
          />
          <VoteButton
            label="Downvote review"
            active={review.viewerVote === 'downvote'}
            count={review.downvoteCount}
            onClick={() => toggleVote('downvote')}
            disabled={review.ownedByViewer || voteReview.isPending || clearVote.isPending}
            symbol="↓"
          />
        </div>
      </article>
      {/* Outside the card: its content-visibility clips fixed-position children. */}
      {moderationAction && (
        <ModerationDialog
          action={moderationAction}
          targetType="review"
          targetId={review.id}
          isOwn={review.ownedByViewer}
          deletion={deleteReview}
          onDelete={(input) => deleteReview.mutate({ reviewId: review.id, ...input }, { onSuccess: closeModerationDialog })}
          onClose={closeModerationDialog}
        />
      )}
      <ShareCopyToast notice={shareNotice} onDismiss={() => setShareNotice(null)} />
    </>
  );
}

function VoteButton({
  label,
  active,
  count,
  onClick,
  disabled,
  symbol,
}: {
  label: string;
  active: boolean;
  count: number;
  onClick: () => void;
  disabled: boolean;
  symbol: string;
}) {
  return (
    <button
      type="button"
      aria-label={label}
      title={label}
      onClick={(event) => {
        event.stopPropagation();
        onClick();
      }}
      onKeyDown={(event) => event.stopPropagation()}
      disabled={disabled}
      style={{
        display: 'inline-flex',
        alignItems: 'center',
        gap: 5,
        color: active ? 'var(--accent)' : 'inherit',
        fontSize: 12,
        fontWeight: 700,
        opacity: disabled && !active ? 0.55 : 1,
      }}
    >
      <span style={{ fontSize: 14 }}>{symbol}</span>
      <span>{count}</span>
    </button>
  );
}

function SentimentBadge({ sentiment }: { sentiment: ReviewSentiment }) {
  const item = SENTIMENTS.find((entry) => entry.value === sentiment);
  if (!item) return null;
  return (
    <span
      title={item.label}
      aria-label={`${item.label} review sentiment`}
      style={{
        width: 28,
        height: 28,
        display: 'inline-flex',
        alignItems: 'center',
        justifyContent: 'center',
        borderRadius: 6,
        background: 'var(--bg-hover)',
        color: 'var(--accent)',
        fontSize: 16,
        fontWeight: 700,
      }}
    >
      <SentimentFaceIcon sentiment={sentiment} />
    </span>
  );
}

function SentimentFaceIcon({ sentiment }: { sentiment: ReviewSentiment }) {
  return (
    <svg
      aria-hidden="true"
      width="18"
      height="18"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="2.4"
      strokeLinecap="round"
      strokeLinejoin="round"
      style={{ display: 'block' }}
    >
      <circle cx="12" cy="12" r="9" />
      <circle cx="9" cy="10" r="0.8" fill="currentColor" stroke="none" />
      <circle cx="15" cy="10" r="0.8" fill="currentColor" stroke="none" />
      {sentiment === 'good' && <path d="M8.5 14.2c1 1.4 2.1 2.1 3.5 2.1s2.5-.7 3.5-2.1" />}
      {sentiment === 'meh' && <path d="M8.5 15h7" />}
      {sentiment === 'bad' && <path d="M8.5 16c1-1.3 2.1-2 3.5-2s2.5.7 3.5 2" />}
    </svg>
  );
}

function reviewTargetLabel(review: Pick<MediaReview, 'targetType' | 'seasonNumber' | 'episodeNumber'>) {
  if (review.targetType === 'episode') {
    return `Season ${review.seasonNumber}, Episode ${review.episodeNumber}`;
  }
  if (review.targetType === 'season') {
    return `Season ${review.seasonNumber}`;
  }
  return 'Review';
}

function reviewMatchesTarget(review: MediaReview, target: ReviewTargetParams) {
  return (
    review.media.mediaType === target.mediaType &&
    review.media.tmdbId === target.tmdbId &&
    (review.media.mediaVariant ?? 'main') === (target.mediaVariant ?? 'main') &&
    review.targetType === target.targetType &&
    (review.seasonNumber ?? null) === (target.seasonNumber ?? null) &&
    (review.episodeNumber ?? null) === (target.episodeNumber ?? null)
  );
}

function reviewAnchorId(reviewId: string) {
  return `review-${reviewId}`;
}
