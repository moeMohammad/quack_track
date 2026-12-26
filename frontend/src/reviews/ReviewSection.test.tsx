import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { QueryClientProvider } from '@tanstack/react-query';
import userEvent from '@testing-library/user-event';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import type { ComponentProps } from 'react';
import type { MediaReview } from '../types';
import { CLIENT_BUILD_MARKER } from '../buildInfo';
import { ReviewCard, ReviewSection } from './ReviewSection';
import { createTestQueryClient, emptyResponse, jsonResponse, requestUrl } from '../testUtils';

const fetchMock = vi.fn<typeof fetch>();
const viewer = {
  id: 'viewer-1',
  email: 'viewer@example.com',
  username: 'viewer',
  role: 'user',
  avatarUrl: null,
  bio: null,
  bannerUrl: null,
};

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
    fetchMock.mockResolvedValueOnce(emptyResponse());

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
    expect(within(dialog).getByText('Are you sure you want to delete this review?')).toBeInTheDocument();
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

  test('reports another user review with the entered reason', async () => {
    const user = userEvent.setup();
    fetchMock.mockResolvedValueOnce(emptyResponse());

    renderReviewCard(review({ id: 'review-report-1' }));

    await user.click(screen.getByRole('button', { name: 'Report review' }));
    const dialog = screen.getByRole('dialog', { name: 'Report review' });
    expect(within(dialog).queryByRole('checkbox', { name: 'Warn user' })).not.toBeInTheDocument();
    await user.type(within(dialog).getByRole('textbox'), 'Not a review');
    await user.click(within(dialog).getByRole('button', { name: 'Submit report' }));

    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    expect(fetchMock).toHaveBeenCalledWith(
      expect.stringContaining('/api/reports'),
      expect.objectContaining({
        method: 'POST',
        body: JSON.stringify({ targetType: 'review', targetId: 'review-report-1', reason: 'Not a review' }),
      }),
    );
  });

  test('shows the critic badge beside critic authors only', () => {
    const author = { id: 'critic-1', username: 'criticfan', avatarUrl: null };
    const { unmount } = renderReviewCard(review({ id: 'review-critic-1', author: { ...author, isCritic: true } }));
    expect(screen.getByLabelText('Critic badge')).toHaveTextContent('Critic');
    unmount();

    renderReviewCard(review({ id: 'review-critic-2', author }));
    expect(screen.queryByLabelText('Critic badge')).not.toBeInTheDocument();
  });

  test('lets staff delete a review with a reason and a warning', async () => {
    const user = userEvent.setup();
    fetchMock.mockResolvedValueOnce(emptyResponse());

    renderReviewCard(review({ id: 'review-staff-1' }), { role: 'moderator' });

    await user.click(screen.getByRole('button', { name: 'Delete review' }));
    const dialog = screen.getByRole('dialog', { name: 'Delete review' });
    await user.type(within(dialog).getByRole('textbox'), 'Abusive');
    await user.click(within(dialog).getByRole('checkbox', { name: 'Warn user' }));
    await user.click(within(dialog).getByRole('button', { name: 'Delete review' }));

    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    expect(fetchMock).toHaveBeenCalledWith(
      expect.stringContaining('/api/reviews/review-staff-1'),
      expect.objectContaining({ method: 'DELETE', body: JSON.stringify({ reason: 'Abusive', warnUser: true }) }),
    );
  });

  test('keeps clicks and typing in the report dialog from activating a clickable card', async () => {
    const user = userEvent.setup();

    renderReviewCard(review(), { linkCardToTarget: true });

    await user.click(screen.getByRole('button', { name: 'Report review' }));
    const dialog = screen.getByRole('dialog', { name: 'Report review' });
    await user.type(within(dialog).getByRole('textbox'), 'two words');

    expect(within(dialog).getByRole('textbox')).toHaveValue('two words');
    expect(screen.getByTestId('location')).toHaveTextContent(/^\/$/);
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

describe('ReviewSection with more than one page', () => {
  const otherReview = (number: number) =>
    review({ id: `other-${number}`, body: `Other take ${number}`, author: { id: 'other', username: 'other', avatarUrl: null, role: 'user' } });
  const ownReview = review({ id: 'own-1', body: 'My saved take', ownedByViewer: true });
  let currentViewer: typeof viewer | null = viewer;

  beforeEach(() => {
    currentViewer = viewer;
    vi.stubGlobal('fetch', fetchMock);
    fetchMock.mockImplementation(async (input) => {
      const url = requestUrl(input);
      const page = (content: MediaReview[], number = 0, last = true) =>
        jsonResponse({ content, page: number, size: 20, totalElements: 2, totalPages: 2, last });
      if (url.pathname === '/api/auth/me') return currentViewer ? jsonResponse(currentViewer) : jsonResponse({}, 401);
      if (url.pathname === '/api/reviews/other-2') return jsonResponse(otherReview(2));
      if (url.searchParams.get('mine')) return page([ownReview]);
      return url.searchParams.get('page') === '1' ? page([otherReview(2)], 1) : page([otherReview(1)], 0, false);
    });
  });

  afterEach(() => {
    fetchMock.mockReset();
  });

  test('loads the own review into the composer, keeps its draft while sorting, and pages through the rest', async () => {
    const user = userEvent.setup();
    renderReviewSection();

    const textarea = await screen.findByPlaceholderText('Update your review…');
    expect(textarea).toHaveValue('My saved take');
    await user.type(textarea, ' edited');
    await user.click(screen.getByRole('tab', { name: 'recent' }));
    expect(await screen.findByText('Other take 1')).toBeInTheDocument();
    expect(screen.getByPlaceholderText('Update your review…')).toHaveValue('My saved take edited');

    expect(screen.queryByText('Other take 2')).not.toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Load more' }));
    expect(await screen.findByText('Other take 2')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Load more' })).not.toBeInTheDocument();
  });

  test('shows a linked review from a later page and scrolls to it once', async () => {
    const user = userEvent.setup();
    const scrollIntoView = vi.spyOn(Element.prototype, 'scrollIntoView');
    renderReviewSection({}, '/tv/202#review-other-2');

    expect(await screen.findByText('Other take 2')).toBeInTheDocument();
    await waitFor(() => expect(scrollIntoView).toHaveBeenCalledOnce());
    await user.click(screen.getByRole('tab', { name: 'recent' }));
    await user.click(await screen.findByRole('button', { name: 'Load more' }));
    await waitFor(() => expect(screen.queryByRole('button', { name: 'Load more' })).not.toBeInTheDocument());

    expect(screen.getAllByText('Other take 2')).toHaveLength(1);
    expect(scrollIntoView).toHaveBeenCalledOnce();
    scrollIntoView.mockRestore();
  });

  test('sends a signed-out voter to the login page', async () => {
    currentViewer = null;
    const user = userEvent.setup();
    renderReviewSection();
    await screen.findByText('to write a review.', { exact: false });

    await user.click(await screen.findByRole('button', { name: 'Upvote review' }));

    expect(screen.getByTestId('location')).toHaveTextContent('/login');
    expect(fetchMock.mock.calls.some(([, init]) => init?.method === 'PUT')).toBe(false);
  });
});

function LocationProbe() {
  return <span data-testid="location">{useLocation().pathname}</span>;
}

function renderReviewCard(
  review: MediaReview,
  { role = 'user', linkCardToTarget }: { role?: string; linkCardToTarget?: boolean } = {},
) {
  const queryClient = createTestQueryClient();
  queryClient.setQueryData(['auth', 'me'], { ...viewer, role });

  return render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter>
        <ReviewCard review={review} linkCardToTarget={linkCardToTarget} />
        <LocationProbe />
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

function renderReviewSection(props: Partial<ComponentProps<typeof ReviewSection>> = {}, route = '/') {
  const queryClient = createTestQueryClient();

  return render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter initialEntries={[route]}>
        <LocationProbe />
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
    const url = requestUrl(input);

    if (url.pathname === '/api/auth/me') {
      return jsonResponse(viewer);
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
