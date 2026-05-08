import { render, screen, waitFor, within } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import type { MediaReview } from '../types';
import { ReviewCard } from './ReviewSection';

const fetchMock = vi.fn<typeof fetch>();

describe('ReviewCard moderation actions', () => {
  beforeEach(() => {
    vi.stubGlobal('fetch', fetchMock);
  });

  afterEach(() => {
    fetchMock.mockReset();
  });

  test('keeps the visible review reaction as the rightmost header action', () => {
    renderReviewCard(
      review({
        sentiment: 'meh',
        ownedByViewer: true,
      }),
    );

    const actions = screen.getByLabelText('Review actions');
    const hoverActions = actions.querySelector('.review-card-action-strip');
    const reaction = within(actions).getByLabelText('Meh review sentiment');

    expect(hoverActions).toBeInTheDocument();
    expect(
      hoverActions!.compareDocumentPosition(reaction) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
  });

  test('renders a review as a semantic article', () => {
    renderReviewCard(review());

    expect(screen.getByRole('article', { name: "viewer's review of Northwind" })).toBeInTheDocument();
  });

  test('confirms own review deletion without asking for a reason', async () => {
    const user = userEvent.setup();
    fetchMock.mockResolvedValueOnce(new Response(null, { status: 204 }));

    renderReviewCard(
      review({
        id: 'review-delete-1',
        ownedByViewer: true,
      }),
    );

    await user.click(screen.getByRole('button', { name: 'Delete review' }));

    const dialog = screen.getByRole('dialog', { name: 'Delete review' });
    expect(within(dialog).getByText('Are you sure want to delete this review')).toBeInTheDocument();
    expect(within(dialog).queryByRole('textbox')).not.toBeInTheDocument();
    expect(fetchMock).not.toHaveBeenCalled();

    await user.click(within(dialog).getByRole('button', { name: 'Delete review' }));

    await waitFor(() => {
      expect(fetchMock).toHaveBeenCalledWith(
        expect.stringContaining('/api/reviews/review-delete-1'),
        expect.objectContaining({
          method: 'DELETE',
          body: JSON.stringify({ reason: null, warnUser: false }),
        }),
      );
    });
  });

  test('shares reviews with the dedicated review page URL', async () => {
    const user = userEvent.setup();

    renderReviewCard(
      review({
        id: 'review-share-1',
        ownedByViewer: true,
      }),
    );

    await user.click(screen.getByRole('button', { name: 'Share review' }));

    const dialog = screen.getByRole('dialog', { name: 'Share review' });
    expect(within(dialog).getByDisplayValue('http://localhost:3000/reviews/review-share-1')).toBeInTheDocument();
  });
});

function renderReviewCard(review: MediaReview) {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: { retry: false },
      mutations: { retry: false },
    },
  });
  queryClient.setQueryData(['auth', 'me'], {
    id: 'viewer-1',
    email: 'viewer@example.com',
    username: 'viewer',
    role: 'user',
    avatarUrl: null,
    bio: null,
    bannerUrl: null,
  });

  return render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter>
        <ReviewCard review={review} />
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

function review(overrides: Partial<MediaReview> = {}): MediaReview {
  return {
    id: 'review-1',
    author: {
      id: 'viewer-1',
      username: 'viewer',
      avatarUrl: null,
      role: 'user',
    },
    media: {
      mediaType: 'tv',
      tmdbId: 202,
      title: 'Northwind',
      posterPath: '/northwind.jpg',
    },
    targetType: 'media',
    seasonNumber: null,
    episodeNumber: null,
    sentiment: 'good',
    body: 'A review body',
    createdAt: '2026-05-01T12:00:00Z',
    updatedAt: '2026-05-01T12:00:00Z',
    upvoteCount: 0,
    downvoteCount: 0,
    rankingScore: 0,
    viewerVote: null,
    ownedByViewer: false,
    ...overrides,
  };
}
