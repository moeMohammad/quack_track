/// <reference types="node" />

import { render, screen, waitFor, within } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import userEvent from '@testing-library/user-event';
import { readFileSync } from 'node:fs';
import { MemoryRouter, Route, Routes, useLocation } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import type { FeedItem } from '../feed/api';
import { ActivityCard } from './ActivityCard';

const indexCss = readFileSync('src/index.css', 'utf8');
const fetchMock = vi.fn<typeof fetch>();

describe('ActivityCard', () => {
  beforeEach(() => {
    vi.stubGlobal('fetch', fetchMock);
  });

  afterEach(() => {
    fetchMock.mockReset();
  });

  test('renders post bodies as markdown content', () => {
    const item: FeedItem = {
      id: 'post-1',
      feedItemType: 'post',
      actor: {
        id: 'user-1',
        username: 'reviewer',
        avatarUrl: null,
      },
      media: null,
      body: 'Hi this is a **test**\\n\\nSPOILER: ||I am testing||',
      activityType: null,
      seasonNumber: null,
      episodeNumber: null,
      createdAt: '2026-04-22T18:00:00Z',
      likeCount: 0,
      commentCount: 0,
      likedByViewer: false,
    };

    renderCard(item);

    expect(screen.getByText('test', { selector: 'strong' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'I am testing' })).toBeInTheDocument();
    expect(screen.queryByText('**test**')).not.toBeInTheDocument();
    expect(screen.queryByText('||I am testing||')).not.toBeInTheDocument();
  });

  test('renders the actor avatar image when avatarUrl is available', () => {
    const item: FeedItem = {
      id: 'post-2',
      feedItemType: 'post',
      actor: {
        id: 'user-2',
        username: 'reviewer',
        avatarUrl: 'https://cdn.quacktrack.test/users/user-2/profile/avatar.webp',
      },
      media: null,
      body: 'Avatar check',
      activityType: null,
      seasonNumber: null,
      episodeNumber: null,
      createdAt: '2026-04-22T18:00:00Z',
      likeCount: 0,
      commentCount: 0,
      likedByViewer: false,
    };

    renderCard(item);

    expect(screen.getByAltText('reviewer')).toHaveAttribute(
      'src',
      'https://cdn.quacktrack.test/users/user-2/profile/avatar.webp',
    );
  });

  test('links the actor avatar to their profile', () => {
    const item: FeedItem = {
      id: 'post-3',
      feedItemType: 'post',
      actor: {
        id: 'user-3',
        username: 'rev2',
        avatarUrl: null,
      },
      media: null,
      body: 'Avatar profile link check',
      activityType: null,
      seasonNumber: null,
      episodeNumber: null,
      createdAt: '2026-04-22T18:00:00Z',
      likeCount: 0,
      commentCount: 0,
      likedByViewer: false,
    };

    renderCard(item);

    expect(screen.getByRole('link', { name: 'Open rev2 profile' })).toHaveAttribute('href', '/u/rev2');
  });

  test('renders moderator role tag beside privileged post actors', () => {
    const item: FeedItem = {
      id: 'post-role-1',
      feedItemType: 'post',
      actor: {
        id: 'user-4',
        username: 'modfan',
        avatarUrl: null,
        role: 'moderator',
      },
      media: null,
      body: 'Role tag check',
      activityType: null,
      seasonNumber: null,
      episodeNumber: null,
      createdAt: '2026-04-22T18:00:00Z',
      likeCount: 0,
      commentCount: 0,
      likedByViewer: false,
    };

    renderCard(item);

    const tag = screen.getByLabelText('Moderator role');

    expect(within(tag).getByText('Moderator')).toBeInTheDocument();
    expect(tag).toHaveClass('user-role-tag-moderator');
    expect(tag.querySelector('.user-role-tag-icon')).toHaveAttribute('aria-hidden', 'true');
    expect(tag.querySelector('.user-role-tag-face')).toBeInTheDocument();
    expect(tag.querySelector('.user-role-tag-bill')).toBeInTheDocument();
  });

  test('hides the role tag for regular post actors', () => {
    const item: FeedItem = {
      id: 'post-role-2',
      feedItemType: 'post',
      actor: {
        id: 'user-5',
        username: 'regularfan',
        avatarUrl: null,
        role: 'user',
      },
      media: null,
      body: 'Regular user check',
      activityType: null,
      seasonNumber: null,
      episodeNumber: null,
      createdAt: '2026-04-22T18:00:00Z',
      likeCount: 0,
      commentCount: 0,
      likedByViewer: false,
    };

    renderCard(item);

    expect(screen.queryByText('User')).not.toBeInTheDocument();
  });

  test('expands a flat comment thread with reply mentions', async () => {
    const user = userEvent.setup();
    fetchMock.mockImplementation(async (input) => {
      const requestUrl =
        typeof input === 'string'
          ? input
          : input instanceof URL
            ? input.toString()
            : input.url;
      const url = new URL(requestUrl, 'http://localhost');
      if (url.pathname === '/api/posts/post-4/comments') {
        return jsonResponse({
          content: [
            {
              id: 'parent-1',
              author: { id: 'user-1', username: 'reviewer', avatarUrl: null },
              replyToUser: null,
              parentCommentId: null,
              body: 'Original thought',
              createdAt: '2026-04-22T18:00:30Z',
            },
            {
              id: 'comment-1',
              author: { id: 'user-2', username: 'replyfan', avatarUrl: null },
              replyToUser: { id: 'user-1', username: 'reviewer', avatarUrl: null },
              parentCommentId: 'parent-1',
              body: 'I agree',
              createdAt: '2026-04-22T18:01:00Z',
            },
          ],
          page: 0,
          size: 3,
          totalElements: 2,
          totalPages: 1,
          last: true,
        });
      }
      throw new Error(`Unhandled request: ${url.pathname}${url.search}`);
    });

    const { container } = renderCard({
      id: 'post-4',
      feedItemType: 'post',
      actor: { id: 'user-1', username: 'reviewer', avatarUrl: null },
      media: null,
      body: 'Comment check',
      activityType: null,
      seasonNumber: null,
      episodeNumber: null,
      createdAt: '2026-04-22T18:00:00Z',
      likeCount: 0,
      commentCount: 1,
      likedByViewer: false,
    });

    await user.click(screen.getByRole('button', { name: 'Show comments' }));

    const mentionLink = await screen.findByRole('link', { name: '@reviewer' });
    expect(mentionLink).toHaveAttribute('href', '/u/reviewer');
    expect(mentionLink).toHaveStyle({ color: 'var(--accent)' });

    await waitFor(() => {
      const parentRow = container.querySelector('#comment-parent-1');
      const replyRow = container.querySelector('#comment-comment-1');

      expect(parentRow).toHaveTextContent('Original thought');
      expect(parentRow).not.toHaveStyle({ marginLeft: '38px' });
      expect(replyRow).toHaveTextContent(/@reviewer\s+I agree/);
      expect(replyRow).toHaveStyle({ marginLeft: '38px' });
      expect(parentRow?.compareDocumentPosition(replyRow!)).toBe(Node.DOCUMENT_POSITION_FOLLOWING);
    });
  });

  test('opens the post when the card body is clicked without rendering an open action', async () => {
    const user = userEvent.setup();

    renderCardWithRoutes({
      id: 'post-5',
      feedItemType: 'post',
      actor: { id: 'user-1', username: 'reviewer', avatarUrl: null },
      media: null,
      body: 'Clickable post',
      activityType: null,
      seasonNumber: null,
      episodeNumber: null,
      createdAt: '2026-04-22T18:00:00Z',
      likeCount: 4,
      commentCount: 2,
      likedByViewer: false,
    });

    expect(screen.queryByText('Open')).not.toBeInTheDocument();

    await user.click(screen.getByText('Clickable post'));

    expect(await screen.findByText('Post detail route')).toBeInTheDocument();
  });

  test('opens the media page when the media artwork is clicked', async () => {
    const user = userEvent.setup();

    renderCardWithRoutes({
      id: 'post-8',
      feedItemType: 'post',
      actor: { id: 'user-1', username: 'reviewer', avatarUrl: null },
      media: {
        mediaType: 'tv',
        tmdbId: 202,
        title: 'Northwind',
        posterPath: '/northwind.jpg',
      },
      body: 'Clickable media artwork',
      activityType: null,
      seasonNumber: null,
      episodeNumber: null,
      createdAt: '2026-04-22T18:00:00Z',
      likeCount: 4,
      commentCount: 2,
      likedByViewer: false,
    });

    await user.click(screen.getByAltText('Northwind'));

    expect(await screen.findByText('Media detail route')).toBeInTheDocument();
    expect(screen.queryByText('Post detail route')).not.toBeInTheDocument();
  });

  test('marks media activity cards for the compact phone layout', () => {
    const { container } = renderCard({
      id: 'post-9',
      feedItemType: 'post',
      actor: { id: 'user-1', username: 'reviewer', avatarUrl: null },
      media: {
        mediaType: 'tv',
        tmdbId: 202,
        title: 'Northwind',
        posterPath: '/northwind.jpg',
      },
      body: 'Compact media card check',
      activityType: null,
      seasonNumber: null,
      episodeNumber: null,
      createdAt: '2026-04-22T18:00:00Z',
      likeCount: 4,
      commentCount: 2,
      likedByViewer: false,
    });

    expect(container.querySelector('.activity-card-main-with-media')).toBeInTheDocument();
  });

  test('uses a compact phone media activity layout instead of wrapping the side rail below the poster', () => {
    expect(indexCss).toMatch(
      /@media \(max-width: 640px\)[\s\S]*\.activity-card-main-with-media\s*\{[\s\S]*display:\s*grid;[\s\S]*grid-template-columns:\s*64px minmax\(0,\s*1fr\);/,
    );
    expect(indexCss).toMatch(
      /@media \(max-width: 640px\)[\s\S]*\.activity-card-main-with-media \.activity-card-side\s*\{[\s\S]*grid-column:\s*2;[\s\S]*width:\s*auto;/,
    );
    expect(indexCss).not.toMatch(
      /@media \(max-width: 640px\)[\s\S]*\.activity-card-main\s*\{[^}]*flex-wrap:\s*wrap;/,
    );
  });

  test('styles role tags as colorful branded badges', () => {
    expect(indexCss).toMatch(/\.user-role-tag\s*\{[\s\S]*background:\s*var\(--role-surface\);/);
    expect(indexCss).toMatch(/\.user-role-tag\s*\{[\s\S]*border-radius:\s*999px;/);
    expect(indexCss).toMatch(/\.user-role-tag\s*\{[\s\S]*border:\s*2px solid var\(--role-border\);/);
    expect(indexCss).toMatch(/\.user-role-tag\s*\{[\s\S]*min-height:\s*24px;/);
    expect(indexCss).toMatch(/\.user-role-tag\s*\{[\s\S]*font-size:\s*12px;/);
    expect(indexCss).toMatch(/\.user-role-tag-icon\s*\{[\s\S]*border-radius:\s*50%;/);
    expect(indexCss).toMatch(/\.user-role-tag-label\s*\{[\s\S]*color:\s*var\(--role-text\);/);
    expect(indexCss).toMatch(/\.user-role-tag-moderator\s*\{[\s\S]*--role-surface:\s*linear-gradient/);
    expect(indexCss).toMatch(/\.user-role-tag-admin\s*\{[\s\S]*--role-surface:\s*linear-gradient/);
    expect(indexCss).toMatch(/\.user-role-tag-owner\s*\{[\s\S]*--role-surface:\s*linear-gradient/);
  });

  test('uses a smaller role tag in post bylines than profile headers', () => {
    expect(indexCss).toMatch(
      /\.activity-card-title-row \.user-role-tag\s*\{[\s\S]*min-height:\s*17px;[\s\S]*font-size:\s*9px;/,
    );
    expect(indexCss).toMatch(
      /\.activity-card-title-row \.user-role-tag-icon\s*\{[\s\S]*width:\s*15px;[\s\S]*height:\s*15px;/,
    );
  });

  test('mentions episode and season scope for review activity', () => {
    renderCard({
      id: 'review-activity-1',
      reviewId: 'review-1',
      feedItemType: 'activity_event',
      actor: { id: 'user-1', username: 'reviewer', avatarUrl: null },
      media: {
        mediaType: 'tv',
        tmdbId: 202,
        title: 'Northwind',
        posterPath: '/northwind.jpg',
      },
      body: null,
      activityType: 'review_published',
      seasonNumber: 1,
      episodeNumber: 3,
      createdAt: '2026-04-22T18:00:00Z',
      likeCount: 0,
      commentCount: 0,
      likedByViewer: false,
    });

    expect(screen.getByText(/reviewed Season 1 Episode 3 of/i)).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Northwind' })).toHaveAttribute(
      'href',
      '/media/tv/202/seasons/1/episodes/3#review-review-1',
    );
  });

  test('mentions season scope for review activity', () => {
    renderCard({
      id: 'review-activity-2',
      reviewId: 'review-2',
      feedItemType: 'activity_event',
      actor: { id: 'user-1', username: 'reviewer', avatarUrl: null },
      media: {
        mediaType: 'tv',
        tmdbId: 202,
        title: 'Northwind',
        posterPath: '/northwind.jpg',
      },
      body: null,
      activityType: 'review_published',
      seasonNumber: 2,
      episodeNumber: null,
      createdAt: '2026-04-22T18:00:00Z',
      likeCount: 0,
      commentCount: 0,
      likedByViewer: false,
    });

    expect(screen.getByText(/reviewed Season 2 of/i)).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Northwind' })).toHaveAttribute(
      'href',
      '/media/tv/202?season=2#review-review-2',
    );
  });

  test('opens the reviewed episode when a review activity card is clicked', async () => {
    const user = userEvent.setup();

    renderCardWithRoutes({
      id: 'review-activity-3',
      reviewId: 'review-3',
      feedItemType: 'activity_event',
      actor: { id: 'user-1', username: 'reviewer', avatarUrl: null },
      media: {
        mediaType: 'tv',
        tmdbId: 202,
        title: 'Northwind',
        posterPath: '/northwind.jpg',
      },
      body: null,
      activityType: 'review_published',
      seasonNumber: 1,
      episodeNumber: 3,
      createdAt: '2026-04-22T18:00:00Z',
      likeCount: 0,
      commentCount: 0,
      likedByViewer: false,
    });

    await user.click(screen.getByText(/reviewed Season 1 Episode 3 of/i));

    expect(await screen.findByText('Episode review route #review-review-3')).toBeInTheDocument();
  });

  test('renders comment draft markdown inline without a separate preview block', async () => {
    const user = userEvent.setup();
    mockComments('post-6', []);

    renderCardAsUser({
      id: 'post-6',
      feedItemType: 'post',
      actor: { id: 'user-1', username: 'reviewer', avatarUrl: null },
      media: null,
      body: 'Markdown composer check',
      activityType: null,
      seasonNumber: null,
      episodeNumber: null,
      createdAt: '2026-04-22T18:00:00Z',
      likeCount: 0,
      commentCount: 0,
      likedByViewer: false,
    });

    await user.click(screen.getByRole('button', { name: 'Show comments' }));
    await user.type(screen.getByPlaceholderText('Write a comment…'), '**bold** ||secret||');

    const renderedDraft = await screen.findByLabelText('Rendered comment draft');
    expect(within(renderedDraft).getByText('bold', { selector: 'strong' })).toBeInTheDocument();
    expect(within(renderedDraft).getByRole('button', { name: 'secret' })).toBeInTheDocument();
    expect(screen.queryByText('Preview:')).not.toBeInTheDocument();
  });

  test('renders reply draft markdown inline after the replied user mention', async () => {
    const user = userEvent.setup();
    mockComments('post-7', [
      {
        id: 'parent-7',
        author: { id: 'user-1', username: 'reviewer', avatarUrl: null },
        replyToUser: null,
        parentCommentId: null,
        body: 'Original thought',
        createdAt: '2026-04-22T18:00:30Z',
      },
    ]);

    renderCardAsUser({
      id: 'post-7',
      feedItemType: 'post',
      actor: { id: 'user-1', username: 'reviewer', avatarUrl: null },
      media: null,
      body: 'Reply composer check',
      activityType: null,
      seasonNumber: null,
      episodeNumber: null,
      createdAt: '2026-04-22T18:00:00Z',
      likeCount: 0,
      commentCount: 1,
      likedByViewer: false,
    });

    await user.click(screen.getByRole('button', { name: 'Show comments' }));
    await user.click(await screen.findByRole('button', { name: 'Reply' }));
    await user.type(screen.getByPlaceholderText('Reply to @reviewer…'), '**Hello**');

    const renderedDraft = await screen.findByLabelText('Rendered reply draft');
    expect(renderedDraft).toHaveTextContent(/@reviewer\s+Hello/);
    expect(within(renderedDraft).getByRole('link', { name: '@reviewer' })).toHaveAttribute('href', '/u/reviewer');
    expect(within(renderedDraft).getByText('Hello', { selector: 'strong' })).toBeInTheDocument();
  });
});

function renderCard(item: FeedItem) {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: { retry: false },
      mutations: { retry: false },
    },
  });
  queryClient.setQueryData(['auth', 'me'], null);
  return render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter>
        <ActivityCard item={item} />
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

function renderCardWithRoutes(item: FeedItem) {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: { retry: false },
      mutations: { retry: false },
    },
  });
  queryClient.setQueryData(['auth', 'me'], null);
  return render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter initialEntries={['/']}>
        <Routes>
          <Route path="/" element={<ActivityCard item={item} />} />
          <Route path="/posts/:postId" element={<div>Post detail route</div>} />
          <Route path="/media/:mediaType/:tmdbId" element={<div>Media detail route</div>} />
          <Route path="/media/:mediaType/:tmdbId/seasons/:seasonNumber/episodes/:episodeNumber" element={<EpisodeReviewRoute />} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

function EpisodeReviewRoute() {
  const location = useLocation();
  return <div>Episode review route {location.hash}</div>;
}

function renderCardAsUser(item: FeedItem) {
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
    avatarUrl: null,
    bio: null,
    bannerUrl: null,
  });
  return render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter>
        <ActivityCard item={item} />
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

function mockComments(postId: string, comments: unknown[]) {
  fetchMock.mockImplementation(async (input) => {
    const requestUrl =
      typeof input === 'string'
        ? input
        : input instanceof URL
          ? input.toString()
          : input.url;
    const url = new URL(requestUrl, 'http://localhost');
    if (url.pathname === `/api/posts/${postId}/comments`) {
      return jsonResponse({
        content: comments,
        page: 0,
        size: 3,
        totalElements: comments.length,
        totalPages: comments.length ? 1 : 0,
        last: true,
      });
    }
    throw new Error(`Unhandled request: ${url.pathname}${url.search}`);
  });
}

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: {
      'Content-Type': 'application/json',
    },
  });
}
