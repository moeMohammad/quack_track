import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter, Route, Routes, useParams } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import { SocialPage } from './SocialPage';

const fetchMock = vi.fn<typeof fetch>();

describe('SocialPage', () => {
  beforeEach(() => {
    vi.stubGlobal('fetch', fetchMock);
  });

  afterEach(() => {
    fetchMock.mockReset();
  });

  test('renders real global feed posts', async () => {
    mockSocialApi();

    renderSocialPage();

    expect(await screen.findByText('Duck Fan')).toBeInTheDocument();
    expect(await screen.findByText('hello social')).toBeInTheDocument();
  });

  test('does not show idle people search helper text', async () => {
    mockSocialApi();

    renderSocialPage();

    expect(await screen.findByPlaceholderText('Search people by username…')).toBeInTheDocument();
    expect(screen.queryByText('Type a username to find people.')).not.toBeInTheDocument();
  });

  test('renders active social announcements before posts', async () => {
    mockSocialApi({
      socialAnnouncements: [
        {
          id: 'announcement-1',
          title: 'Community update',
          body: 'New spoiler rules are live.',
          placements: ['social'],
          status: 'published',
          startsAt: '2026-05-06T10:00:00Z',
          expiresAt: null,
          publishedAt: '2026-05-06T10:00:00Z',
        },
      ],
    });

    renderSocialPage();

    const announcement = await screen.findByText('Announcment: Community update');
    const postsHeading = await screen.findByRole('heading', { name: 'Posts' });

    expect(announcement.compareDocumentPosition(postsHeading)).toBe(Node.DOCUMENT_POSITION_FOLLOWING);
    expect(screen.getByText('New spoiler rules are live.')).toBeInTheDocument();
  });

  test('searches people and opens the selected profile', async () => {
    const user = userEvent.setup();
    mockSocialApi();

    renderSocialPage();

    await user.type(await screen.findByPlaceholderText('Search people by username…'), 'duck');
    const results = await screen.findAllByRole('link', { name: 'Duck Fan' });
    await user.click(results[0]);

    expect(await screen.findByText('Profile Duck Fan')).toBeInTheDocument();
  });
});

function renderSocialPage() {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: { retry: false },
      mutations: { retry: false },
    },
  });

  return render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter initialEntries={['/social']}>
        <Routes>
          <Route path="/social" element={<SocialPage onNav={() => {}} />} />
          <Route path="/user/:username" element={<ProfileStub />} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

function ProfileStub() {
  const { username } = useParams<{ username: string }>();
  return <div>Profile {username}</div>;
}

function mockSocialApi(options: { socialAnnouncements?: unknown[] } = {}) {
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
        id: 'user-1',
        email: 'duck@example.com',
        username: 'Duck Fan',
        bio: '',
        avatarUrl: null,
        bannerUrl: null,
      });
    }

    if (url.pathname === '/api/announcements/active' && url.searchParams.get('placement') === 'social') {
      return jsonResponse(options.socialAnnouncements ?? []);
    }

    if (url.pathname === '/api/feed' && url.searchParams.get('scope') === 'global') {
      return jsonResponse({
        content: [
          {
            id: 'post-1',
            feedItemType: 'post',
            actor: { id: 'user-1', username: 'Duck Fan', avatarUrl: null },
            media: null,
            body: 'hello social',
            activityType: null,
            seasonNumber: null,
            episodeNumber: null,
            createdAt: '2026-04-24T12:00:00Z',
            likeCount: 0,
            commentCount: 0,
            likedByViewer: false,
          },
        ],
        page: 0,
        size: 1,
        totalElements: 1,
        totalPages: 1,
        last: true,
      });
    }

    if (url.pathname === '/api/users' && url.searchParams.get('q') === 'duck') {
      return jsonResponse([
        {
          id: 'user-1',
          username: 'Duck Fan',
          avatarUrl: 'https://cdn.example.com/duck.webp',
        },
      ]);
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
