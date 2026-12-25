/// <reference types="node" />

import { QueryClientProvider } from '@tanstack/react-query';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { readFileSync } from 'node:fs';
import { MemoryRouter, Route, Routes, useParams } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import type { FeedItem } from '../feed/api';
import { feedFilterItems, feedRequestUrls, filterFeedItemsForRequest } from '../feed/testFixtures';
import { createTestQueryClient, jsonResponse, requestUrl } from '../testUtils';
import { SocialPage } from './SocialPage';

const indexCss = readFileSync('src/index.css', 'utf8');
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

  test('filters global feed items by checked categories and marks the active filter', async () => {
    const user = userEvent.setup();
    const items = feedFilterItems();
    mockSocialApi({ feedItems: items });

    const { container } = renderSocialPage();

    expect(await screen.findByText('Written update')).toBeInTheDocument();
    expect(screen.getByText('Watched Northwind')).toBeInTheDocument();
    expect(screen.getByText('Review Harbor')).toBeInTheDocument();
    expect(container.querySelector('.feed-filter-dot')).not.toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Filter feed' }));

    const statuses = screen.getByRole('checkbox', { name: 'Statuses' });
    const reviews = screen.getByRole('checkbox', { name: 'Reviews' });
    const posts = screen.getByRole('checkbox', { name: 'Posts' });
    expect(statuses).toBeChecked();
    expect(reviews).toBeChecked();
    expect(posts).toBeChecked();

    await user.click(statuses);
    await user.click(posts);

    await waitFor(() => {
      expect(screen.queryByText('Written update')).not.toBeInTheDocument();
      expect(screen.queryByText('Watched Northwind')).not.toBeInTheDocument();
      expect(screen.getByText('Review Harbor')).toBeInTheDocument();
    });
    expect(container.querySelector('.feed-filter-dot')).toBeInTheDocument();

    await waitFor(() => {
      expect(feedRequestUrls(fetchMock)).toContain('/api/feed?scope=global&page=0&size=20&types=review');
    });
  });

  test('offers a retry when the feed fails to load', async () => {
    mockSocialApi();
    const respond = fetchMock.getMockImplementation()!;
    let failing = true;
    fetchMock.mockImplementation(async (input, init) =>
      failing && requestUrl(input).pathname === '/api/feed' ? jsonResponse({}, 500) : respond(input, init),
    );
    renderSocialPage();

    const retry = await screen.findByRole('button', { name: 'Try again' });
    expect(screen.queryByText('No posts yet')).not.toBeInTheDocument();
    failing = false;
    await userEvent.click(retry);

    expect(await screen.findByText('hello social')).toBeInTheDocument();
  });

  test('shows the sign-up card only once the visitor is known to be signed out', async () => {
    mockSocialApi();
    const respond = fetchMock.getMockImplementation()!;
    let answerMe: (response: Response) => void = () => {};
    fetchMock.mockImplementation((input, init) =>
      requestUrl(input).pathname === '/api/auth/me'
        ? new Promise((resolve) => { answerMe = resolve; })
        : respond(input, init),
    );
    renderSocialPage();

    await screen.findByText('hello social');
    expect(screen.queryByRole('button', { name: 'Sign up' })).not.toBeInTheDocument();

    answerMe(jsonResponse({}, 401));
    expect(await screen.findByRole('button', { name: 'Sign up' })).toBeInTheDocument();
  });

  test('keeps the phone feed filter popover right-anchored on the social page', () => {
    expect(indexCss).not.toMatch(
      /@media \(max-width: 640px\)[\s\S]*(?:^|\n)\s*\.feed-filter-popover\s*\{[^}]*right:\s*auto;[^}]*left:\s*0;/,
    );
    expect(indexCss).toMatch(
      /@media \(max-width: 640px\)[\s\S]*(?:^|\n)\s*\.home-feed-controls\s+\.feed-filter-popover\s*\{[^}]*right:\s*auto;[^}]*left:\s*0;/,
    );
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
  const queryClient = createTestQueryClient();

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

function mockSocialApi(options: { socialAnnouncements?: unknown[]; feedItems?: FeedItem[] } = {}) {
  fetchMock.mockImplementation(async (input) => {
    const url = requestUrl(input);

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
      const feedItems = filterFeedItemsForRequest(
        options.feedItems ?? [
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
        url.searchParams.get('types'),
      );
      return jsonResponse({
        content: feedItems,
        page: 0,
        size: feedItems.length,
        totalElements: feedItems.length,
        totalPages: feedItems.length === 0 ? 0 : 1,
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
