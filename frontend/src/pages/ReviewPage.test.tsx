import { render, screen } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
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
    expect(screen.getByRole('link', { name: /Northwind/i })).toHaveAttribute(
      'href',
      '/tv/202-northwind/season/1/episode/3-episode-3#review-review-page-1',
    );
    expect(fetchMock).toHaveBeenCalledWith(
      expect.stringContaining('/api/reviews/review-page-1'),
      expect.objectContaining({ credentials: 'include' }),
    );
  });
});

function renderAt(route: string) {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: { retry: false },
      mutations: { retry: false },
    },
  });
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

function jsonResponse(body: unknown) {
  return new Response(JSON.stringify(body), {
    status: 200,
    headers: {
      'Content-Type': 'application/json',
    },
  });
}
