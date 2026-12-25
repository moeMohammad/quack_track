import { render, screen } from '@testing-library/react';
import { QueryClientProvider } from '@tanstack/react-query';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import { CLIENT_BUILD_MARKER } from '../buildInfo';
import { createTestQueryClient, jsonResponse } from '../testUtils';
import { ReviewPage } from './ReviewPage';

const fetchMock = vi.fn<typeof fetch>();

describe('ReviewPage', () => {
  beforeEach(() => {
    vi.stubGlobal('fetch', fetchMock);
  });

  afterEach(() => {
    fetchMock.mockReset();
  });

  test('renders a shared review with a link back to its target', async () => {
    fetchMock.mockResolvedValueOnce(
      jsonResponse({
        id: 'review-page-1',
        author: { id: 'author-1', username: 'reviewer', avatarUrl: null, role: 'user' },
        media: { mediaType: 'tv', tmdbId: 202, title: 'Northwind', posterPath: '/northwind.jpg' },
        targetType: 'episode',
        seasonNumber: 1,
        episodeNumber: 3,
        sentiment: 'good',
        body: 'Shared review body',
        createdAt: '2026-05-01T12:00:00Z',
        updatedAt: '2026-05-01T12:00:00Z',
        upvoteCount: 2,
        downvoteCount: 0,
        rankingScore: 0.2,
        viewerVote: null,
        ownedByViewer: false,
      }),
    );

    renderAt('/reviews/review-page-1');

    expect(await screen.findByText('Shared review body')).toBeInTheDocument();
    expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent("reviewer's Review of Northwind S1 E3");
    expect(screen.getByRole('link', { name: /Northwind/i })).toHaveAttribute(
      'href',
      '/tv/202-northwind/season/1/episode/3-episode-3#review-review-page-1',
    );
    expect(fetchMock).toHaveBeenCalledWith(
      expect.stringContaining('/api/reviews/review-page-1'),
      expect.objectContaining({ credentials: 'include' }),
    );
  });

  test.each([
    [404, 'Review not found.'],
    [500, 'Could not load this review.'],
  ])('answers a %s with "%s"', async (status, message) => {
    fetchMock.mockResolvedValueOnce(jsonResponse({ message: 'Nope' }, status));

    renderAt('/reviews/review-page-1');

    expect(await screen.findByText(message)).toBeInTheDocument();
  });

  test('marks the page with the current client build id', async () => {
    fetchMock.mockResolvedValueOnce(jsonResponse(null));

    const { container } = renderAt('/reviews/review-page-1');

    expect(await screen.findByRole('main')).toBe(container.querySelector('main'));
    expect(container.querySelector('main')).toHaveAttribute('data-qt-client-build', CLIENT_BUILD_MARKER);
  });
});

function renderAt(route: string) {
  const queryClient = createTestQueryClient();
  queryClient.setQueryData(['auth', 'me'], null);

  return render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter initialEntries={[route]}>
        <Routes>
          <Route path="/reviews/:reviewId" element={<ReviewPage />} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  );
}
