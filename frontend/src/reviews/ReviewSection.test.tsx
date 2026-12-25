import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import type { ComponentProps } from 'react';
import type { MediaReview } from '../types';
import { CLIENT_BUILD_MARKER } from '../buildInfo';
import { ReviewCard, ReviewSection } from './ReviewSection';

const fetchMock = vi.fn<typeof fetch>();

describe('ReviewCard moderation actions', () => {
  beforeEach(() => {
    vi.stubGlobal('fetch', fetchMock);
  });

  afterEach(() => {
    fetchMock.mockReset();
    delete (navigator as unknown as Record<string, unknown>).share;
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
    // .review-card clips its children, dialogs included.
    expect(dialog.closest('.review-card')).toBeNull();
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

  test('copies review share URL when native share is unavailable', async () => {
    const user = userEvent.setup();
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, 'share', { configurable: true, value: undefined });
    Object.defineProperty(navigator, 'clipboard', { configurable: true, value: { writeText } });

    renderReviewCard(
      review({
        id: 'review-share-1',
        ownedByViewer: true,
      }),
    );

    await user.click(screen.getByRole('button', { name: 'Share review' }));

    await waitFor(() => {
      expect(writeText).toHaveBeenCalledWith('http://localhost:3000/reviews/review-share-1');
    });
    expect(screen.getByRole('status')).toHaveTextContent('Link copied');
    expect(screen.queryByRole('dialog', { name: 'Share review' })).not.toBeInTheDocument();
  });

  test('uses native share directly for reviews when supported', async () => {
    const user = userEvent.setup();
    const share = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, 'share', { configurable: true, value: share });

    renderReviewCard(
      review({
        id: 'review-share-1',
        ownedByViewer: true,
      }),
    );

    await user.click(screen.getByRole('button', { name: 'Share review' }));

    expect(share).toHaveBeenCalledWith({
      title: 'Review by viewer',
      url: 'http://localhost:3000/reviews/review-share-1',
    });
    expect(screen.queryByRole('dialog', { name: 'Share review' })).not.toBeInTheDocument();
  });
});

describe('ReviewSection composer', () => {
  beforeEach(() => {
    vi.stubGlobal('fetch', fetchMock);
  });

  afterEach(() => {
    fetchMock.mockReset();
  });

  test('expands the review textarea as the draft grows', async () => {
    mockReviewSectionApi();

    renderReviewSection();

    const textarea = await screen.findByPlaceholderText('Write a review…') as HTMLTextAreaElement;
    Object.defineProperty(textarea, 'scrollHeight', { configurable: true, value: 224 });

    fireEvent.change(textarea, {
      target: {
        value: 'A long review draft\nwith enough text to require extra vertical room\nwhile it is being typed.',
      },
    });

    expect(textarea.style.height).toBe('224px');
    expect(textarea.style.overflowY).toBe('hidden');
  });

  test('keeps the review controls between the textarea and preview', async () => {
    mockReviewSectionApi();

    renderReviewSection();

    const textarea = await screen.findByPlaceholderText('Write a review…') as HTMLTextAreaElement;
    fireEvent.change(textarea, {
      target: { value: 'Review preview text' },
    });

    const postButton = screen.getByRole('button', { name: 'Post review' });
    const previewText = screen.getByText('Review preview text', { selector: 'p' });

    expect(textarea.compareDocumentPosition(postButton) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(postButton.compareDocumentPosition(previewText) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  });

  test('shows an unavailable composer state for unreleased review targets', async () => {
    mockReviewSectionApi();

    renderReviewSection({ reviewDisabledReason: 'This show has not premiered yet.' });

    expect(await screen.findByText('This show has not premiered yet.')).toBeInTheDocument();
    expect(screen.queryByPlaceholderText('Write a review…')).not.toBeInTheDocument();
  });

  test('marks the section with the current client build id', async () => {
    mockReviewSectionApi();

    const { container } = renderReviewSection();

    await screen.findByPlaceholderText('Write a review…');
    expect(container.querySelector('section')).toHaveAttribute('data-qt-client-build', CLIENT_BUILD_MARKER);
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

function renderReviewSection(props: Partial<ComponentProps<typeof ReviewSection>> = {}) {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: { retry: false },
      mutations: { retry: false },
    },
  });

  return render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter>
        <ReviewSection
          mediaType="tv"
          tmdbId={202}
          targetType="media"
          title="Reviews"
          {...props}
        />
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

function mockReviewSectionApi() {
  fetchMock.mockImplementation(async (input) => {
    const requestUrl =
      typeof input === 'string'
        ? input
        : input instanceof URL
          ? input.toString()
          : input.url;
    const url = new URL(requestUrl, 'http://localhost');

    if (url.pathname === '/api/auth/me') {
      return jsonResponse({
        id: 'viewer-1',
        email: 'viewer@example.com',
        username: 'viewer',
        role: 'user',
        avatarUrl: null,
        bio: null,
        bannerUrl: null,
      });
    }

    if (url.pathname === '/api/media/tv/202/reviews') {
      return jsonResponse({
        content: [],
        page: 0,
        size: 20,
        totalElements: 0,
        totalPages: 0,
        last: true,
      });
    }

    throw new Error(`Unhandled request: ${url.pathname}${url.search}`);
  });
}

function jsonResponse(data: unknown, status = 200) {
  return Promise.resolve(
    new Response(JSON.stringify(data), {
      status,
      headers: {
        'Content-Type': 'application/json',
      },
    }),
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
