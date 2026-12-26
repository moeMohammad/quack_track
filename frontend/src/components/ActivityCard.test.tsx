/// <reference types="node" />

import { render, screen, waitFor, within } from '@testing-library/react';
import { QueryClientProvider } from '@tanstack/react-query';
import userEvent from '@testing-library/user-event';
import { readFileSync } from 'node:fs';
import type { ReactNode } from 'react';
import { MemoryRouter, Route, Routes, useLocation } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import type { FeedItem } from '../feed/api';
import { ActivityCard } from './ActivityCard';
import { createTestQueryClient, emptyResponse, requestUrl } from '../testUtils';

const indexCss = readFileSync('src/index.css', 'utf8');
const fetchMock = vi.fn<typeof fetch>();
const northwind: FeedItem['media'] = {
  mediaType: 'tv',
  tmdbId: 202,
  title: 'Northwind',
  posterPath: '/northwind.jpg',
};

describe('ActivityCard', () => {
  beforeEach(() => {
    vi.stubGlobal('fetch', fetchMock);
  });

  afterEach(() => {
    fetchMock.mockReset();
    delete (navigator as unknown as Record<string, unknown>).share;
  });

  test('renders post bodies as markdown content', () => {
    renderCard(feedItem({
      id: 'post-1',
      body: 'Hi this is a **test**\\n\\nSPOILER: ||I am testing||',
    }));

    expect(screen.getByText('test', { selector: 'strong' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'I am testing' })).toBeInTheDocument();
    expect(screen.queryByText('**test**')).not.toBeInTheDocument();
    expect(screen.queryByText('||I am testing||')).not.toBeInTheDocument();
  });

  test('renders the actor avatar image when avatarUrl is available', () => {
    renderCard(feedItem({
      id: 'post-2',
      actor: {
        id: 'user-2',
        username: 'reviewer',
        avatarUrl: 'https://cdn.quacktrack.test/users/user-2/profile/avatar.webp',
      },
      body: 'Avatar check',
    }));

    expect(screen.getByAltText('reviewer')).toHaveAttribute(
      'src',
      'https://cdn.quacktrack.test/users/user-2/profile/avatar.webp',
    );
  });

  test('links the actor avatar to their profile', () => {
    renderCard(feedItem({
      id: 'post-3',
      actor: { id: 'user-3', username: 'rev2', avatarUrl: null },
      body: 'Avatar profile link check',
    }));

    expect(screen.getByRole('link', { name: 'Open rev2 profile' })).toHaveAttribute('href', '/user/rev2');
  });

  test('renders moderator role tag beside privileged post actors', () => {
    renderCard(feedItem({
      id: 'post-role-1',
      actor: { id: 'user-4', username: 'modfan', avatarUrl: null, role: 'moderator' },
      body: 'Role tag check',
    }));

    const tag = screen.getByLabelText('Moderator role');

    expect(within(tag).getByText('Moderator')).toBeInTheDocument();
    expect(tag).toHaveClass('user-role-tag-moderator');
    expect(tag.querySelector('.user-role-tag-icon')).toHaveAttribute('aria-hidden', 'true');
    expect(tag.querySelector('.user-role-tag-face')).toBeInTheDocument();
    expect(tag.querySelector('.user-role-tag-bill')).toBeInTheDocument();
  });

  test('renders the critic badge beside critic post actors', () => {
    renderCard(feedItem({
      id: 'post-critic-1',
      actor: { id: 'user-6', username: 'criticfan', avatarUrl: null, role: 'user', isCritic: true },
      body: 'Critic badge check',
    }));

    expect(within(screen.getByLabelText('Critic badge')).getByText('Critic')).toBeInTheDocument();
  });

  test('hides the role tag for regular post actors', () => {
    renderCard(feedItem({
      id: 'post-role-2',
      actor: { id: 'user-5', username: 'regularfan', avatarUrl: null, role: 'user' },
      body: 'Regular user check',
    }));

    expect(screen.queryByText('User')).not.toBeInTheDocument();
    expect(screen.queryByLabelText('Critic badge')).not.toBeInTheDocument();
  });

  test('shows share and report actions for another user written post', () => {
    renderCardAsUser(feedItem({
      id: 'post-actions-1',
      actor: { id: 'author-1', username: 'regularfan', avatarUrl: null, role: 'user' },
      body: 'Written post action check',
    }));

    expect(screen.getByRole('button', { name: 'Share post' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Report post' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Delete post' })).not.toBeInTheDocument();
  });

  test('copies the share URL for written posts when native share is unavailable', async () => {
    const user = userEvent.setup();
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, 'share', { configurable: true, value: undefined });
    Object.defineProperty(navigator, 'clipboard', { configurable: true, value: { writeText } });

    renderCardAsUser(feedItem({
      id: 'post-share-1',
      actor: { id: 'author-share', username: 'regularfan', avatarUrl: null, role: 'user' },
      body: 'Written post share check',
    }));

    await user.click(screen.getByRole('button', { name: 'Share post' }));

    await waitFor(() => {
      expect(writeText).toHaveBeenCalledWith('http://localhost:3000/posts/post-share-1');
    });
    const toast = screen.getByRole('status');
    const actionStrip = screen.getByRole('button', { name: 'Share post' }).closest('.activity-card-action-strip');

    expect(toast).toHaveClass('share-copy-toast');
    expect(toast).toHaveTextContent('Link copied');
    expect(actionStrip).not.toHaveTextContent('Link copied');

    await waitFor(() => {
      expect(screen.queryByRole('status')).not.toBeInTheDocument();
    }, { timeout: 1200 });
  });

  test('uses native share directly for written posts when supported', async () => {
    const user = userEvent.setup();
    const share = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, 'share', { configurable: true, value: share });

    renderCardAsUser(feedItem({
      id: 'post-share-1',
      actor: { id: 'author-share', username: 'regularfan', avatarUrl: null, role: 'user' },
      body: 'Written post share check',
    }));

    await user.click(screen.getByRole('button', { name: 'Share post' }));

    expect(share).toHaveBeenCalledWith({
      title: 'Post by regularfan',
      url: 'http://localhost:3000/posts/post-share-1',
    });
  });

  test('shows delete instead of report to privileged users on another user written post', () => {
    renderCardAsUser(
      feedItem({
        id: 'post-actions-2',
        actor: { id: 'author-2', username: 'regularfan', avatarUrl: null, role: 'user' },
        body: 'Moderator action check',
      }),
      { id: 'moderator-1', role: 'moderator' },
    );

    expect(screen.getByRole('button', { name: 'Share post' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Delete post' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Report post' })).not.toBeInTheDocument();
  });

  test('does not show post actions for generated activity events', () => {
    renderCardAsUser(feedItem({
      id: 'activity-actions-1',
      feedItemType: 'activity_event',
      media: northwind,
      body: 'Watched Season 1 Episode 1 of Northwind',
      activityType: 'episode_watched',
      seasonNumber: 1,
      episodeNumber: 1,
    }));

    expect(screen.queryByRole('button', { name: 'Share post' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Report post' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Delete post' })).not.toBeInTheDocument();
  });

  test('does not show report or delete actions for generated post feed items', () => {
    renderCardAsUser(feedItem({
      id: 'activity-actions-2',
      media: northwind,
      body: 'Watched Season 1 Episode 1 of Northwind',
      activityType: 'episode_watched',
      seasonNumber: 1,
      episodeNumber: 1,
    }));

    expect(screen.queryByRole('button', { name: 'Report post' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Delete post' })).not.toBeInTheDocument();
  });

  test('marks the report reason as required', async () => {
    const user = userEvent.setup();

    renderCardAsUser(feedItem({
      id: 'post-actions-report-required',
      actor: { id: 'author-report-required', username: 'regularfan', avatarUrl: null, role: 'user' },
      body: 'Report required reason check',
    }));

    await user.click(screen.getByRole('button', { name: 'Report post' }));

    const dialog = screen.getByRole('dialog', { name: 'Report post' });
    expect(within(dialog).getByText('Reason (required)')).toBeInTheDocument();
    expect(within(dialog).getByRole('textbox')).toBeRequired();
  });

  test('marks the staff delete reason as required', async () => {
    const user = userEvent.setup();

    renderCardAsUser(
      feedItem({
        id: 'post-actions-delete-required',
        actor: { id: 'author-delete-required', username: 'regularfan', avatarUrl: null, role: 'user' },
        body: 'Delete required reason check',
      }),
      { id: 'moderator-1', role: 'moderator' },
    );

    await user.click(screen.getByRole('button', { name: 'Delete post' }));

    const dialog = screen.getByRole('dialog', { name: 'Delete post' });
    expect(within(dialog).getByText('Reason (required)')).toBeInTheDocument();
    expect(within(dialog).getByRole('textbox')).toBeRequired();
  });

  test('confirms own written post deletion without asking for a reason', async () => {
    const user = userEvent.setup();
    fetchMock.mockResolvedValueOnce(emptyResponse());

    renderCardAsUser(feedItem({
      id: 'post-actions-3',
      actor: { id: 'viewer-1', username: 'viewer', avatarUrl: null, role: 'user' },
      body: 'Own post delete check',
    }));

    await user.click(screen.getByRole('button', { name: 'Delete post' }));

    const dialog = screen.getByRole('dialog', { name: 'Delete post' });
    expect(within(dialog).getByText('Are you sure you want to delete this post?')).toBeInTheDocument();
    expect(within(dialog).queryByRole('textbox')).not.toBeInTheDocument();
    expect(fetchMock).not.toHaveBeenCalled();

    await user.click(within(dialog).getByRole('button', { name: 'Delete post' }));

    await waitFor(() => {
      expect(fetchMock).toHaveBeenCalledWith(
        expect.stringContaining('/api/posts/post-actions-3'),
        expect.objectContaining({
          method: 'DELETE',
          body: JSON.stringify({ reason: null, warnUser: false }),
        }),
      );
    });
  });

  test('expands a flat comment thread with reply mentions', async () => {
    const user = userEvent.setup();
    mockComments('post-4', [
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
    ]);

    const { container } = renderCard(feedItem({
      id: 'post-4',
      body: 'Comment check',
      commentCount: 1,
    }));

    await user.click(screen.getByRole('button', { name: 'Show comments' }));

    const mentionLink = await screen.findByRole('link', { name: '@reviewer' });
    expect(mentionLink).toHaveAttribute('href', '/user/reviewer');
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

    renderCardWithRoutes(feedItem({
      id: 'post-5',
      body: 'Clickable post',
      likeCount: 4,
      commentCount: 2,
    }));

    expect(screen.queryByText('Open')).not.toBeInTheDocument();

    await user.click(screen.getByText('Clickable post'));

    expect(await screen.findByText('Post detail route')).toBeInTheDocument();
  });

  test('reveals spoiler text without opening the post when clicked', async () => {
    const user = userEvent.setup();

    renderCardWithRoutes(feedItem({
      id: 'post-spoiler-click',
      body: 'Spoiler: ||the butler did it||',
      likeCount: 4,
      commentCount: 2,
    }));

    await user.click(screen.getByRole('button', { name: 'the butler did it' }));

    expect(screen.getByRole('button', { name: 'the butler did it' })).toHaveClass('spoiler--revealed');
    expect(screen.queryByText('Post detail route')).not.toBeInTheDocument();
  });

  test('reveals spoiler text without opening the post from the keyboard', async () => {
    const user = userEvent.setup();

    renderCardWithRoutes(feedItem({
      id: 'post-spoiler-keyboard',
      body: 'Spoiler: ||keyboard secret||',
      likeCount: 4,
      commentCount: 2,
    }));

    screen.getByRole('button', { name: 'keyboard secret' }).focus();
    await user.keyboard('{Enter}');

    expect(screen.getByRole('button', { name: 'keyboard secret' })).toHaveClass('spoiler--revealed');
    expect(screen.queryByText('Post detail route')).not.toBeInTheDocument();
  });

  test('uses card controls from the keyboard without opening the post', async () => {
    const user = userEvent.setup();
    mockComments('post-keyboard', []);
    renderCardWithRoutes(feedItem({ id: 'post-keyboard', body: 'Keyboard check' }));

    screen.getByRole('button', { name: 'Show comments' }).focus();
    await user.keyboard('{Enter}');

    expect(await screen.findByText('No comments yet')).toBeInTheDocument();
    expect(screen.queryByText('Post detail route')).not.toBeInTheDocument();

    screen.getByText('Keyboard check').closest<HTMLElement>('[role="link"]')!.focus();
    await user.keyboard('{Enter}');
    expect(await screen.findByText('Post detail route')).toBeInTheDocument();
  });

  test('opens a link in the body without opening the post', async () => {
    const user = userEvent.setup();
    renderCardWithRoutes(feedItem({ id: 'post-link', body: '[site](https://example.com)' }));

    await user.click(screen.getByRole('link', { name: 'site' }));

    expect(screen.queryByText('Post detail route')).not.toBeInTheDocument();
  });

  test('shows automatic posts as plain text', () => {
    renderCard(feedItem({
      media: northwind,
      activityType: 'episode_watched',
      body: 'Watched Season 1 Episode 1 of M*A*S*H',
    }));

    expect(screen.getByText('Watched Season 1 Episode 1 of M*A*S*H')).toBeInTheDocument();
  });

  test('opens the media page when the media artwork is clicked', async () => {
    const user = userEvent.setup();

    renderCardWithRoutes(feedItem({
      id: 'post-8',
      media: northwind,
      body: 'Clickable media artwork',
      likeCount: 4,
      commentCount: 2,
    }));

    await user.click(screen.getByAltText('Northwind TV Poster'));

    expect(await screen.findByText('Media detail route')).toBeInTheDocument();
    expect(screen.queryByText('Post detail route')).not.toBeInTheDocument();
  });

  test('marks media activity cards for the compact phone layout', () => {
    const { container } = renderCard(feedItem({
      id: 'post-9',
      media: northwind,
      body: 'Compact media card check',
      likeCount: 4,
      commentCount: 2,
    }));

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

  test('styles role tags as flat tinted pills that fit the site', () => {
    expect(indexCss).toMatch(/\.user-role-tag\s*\{[\s\S]*border:\s*1px solid color-mix\(in srgb, var\(--role-color\) 36%, transparent\);/);
    expect(indexCss).toMatch(/\.user-role-tag\s*\{[\s\S]*background:\s*color-mix\(in srgb, var\(--role-color\) 12%, transparent\);/);
    expect(indexCss).toMatch(/\.user-role-tag\s*\{[\s\S]*color:\s*var\(--role-color\);/);
    expect(indexCss).toMatch(/\.user-role-tag\s*\{[^}]*--role-color:\s*var\(--accent\);/);
    expect(indexCss).toMatch(/\.user-role-tag\s*\{[\s\S]*min-height:\s*22px;/);
    expect(indexCss).not.toMatch(/\.user-role-tag\s*\{[^}]*box-shadow:/);
    expect(indexCss).not.toMatch(/\.user-role-tag\s*\{[^}]*text-shadow:/);
    expect(indexCss).toMatch(/\.user-role-tag-moderator\s*\{[\s\S]*--role-color:\s*#3fbb5e;/);
    expect(indexCss).toMatch(/\.user-role-tag-admin\s*\{[\s\S]*--role-color:\s*#4aa6ff;/);
  });

  test('uses a smaller role tag in post bylines than profile headers', () => {
    expect(indexCss).toMatch(
      /\.activity-card-title-row \.user-role-tag[^{]*\{[^}]*min-height:\s*18px;[^}]*font-size:\s*9px;/,
    );
    expect(indexCss).toMatch(
      /\.activity-card-title-row \.user-role-tag-icon[^{]*\{[^}]*width:\s*14px;[^}]*height:\s*14px;/,
    );
  });

  test('mentions episode and season scope for review activity', () => {
    renderCard(feedItem({
      id: 'review-activity-1',
      reviewId: 'review-1',
      feedItemType: 'activity_event',
      media: northwind,
      activityType: 'review_published',
      seasonNumber: 1,
      episodeNumber: 3,
    }));

    expect(screen.getByText(/reviewed Season 1 Episode 3 of/i)).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Northwind' })).toHaveAttribute(
      'href',
      '/tv/202-northwind/season/1/episode/3-episode-3#review-review-1',
    );
  });

  test('mentions season scope for review activity', () => {
    renderCard(feedItem({
      id: 'review-activity-2',
      reviewId: 'review-2',
      feedItemType: 'activity_event',
      media: northwind,
      activityType: 'review_published',
      seasonNumber: 2,
    }));

    expect(screen.getByText(/reviewed Season 2 of/i)).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Northwind' })).toHaveAttribute(
      'href',
      '/tv/202-northwind?season=2#review-review-2',
    );
  });

  test('opens the reviewed episode when a review activity card is clicked', async () => {
    const user = userEvent.setup();

    renderCardWithRoutes(feedItem({
      id: 'review-activity-3',
      reviewId: 'review-3',
      feedItemType: 'activity_event',
      media: northwind,
      activityType: 'review_published',
      seasonNumber: 1,
      episodeNumber: 3,
    }));

    await user.click(screen.getByText(/reviewed Season 1 Episode 3 of/i));

    expect(await screen.findByText('Episode review route #review-review-3')).toBeInTheDocument();
  });

  test('renders comment draft markdown inline without a separate preview block', async () => {
    const user = userEvent.setup();
    mockComments('post-6', []);

    renderCardAsUser(feedItem({ id: 'post-6', body: 'Markdown composer check' }));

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

    renderCardAsUser(feedItem({ id: 'post-7', body: 'Reply composer check', commentCount: 1 }));

    await user.click(screen.getByRole('button', { name: 'Show comments' }));
    await user.click(await screen.findByRole('button', { name: 'Reply' }));
    await user.type(screen.getByPlaceholderText('Reply to @reviewer…'), '**Hello**');

    const renderedDraft = await screen.findByLabelText('Rendered reply draft');
    expect(renderedDraft).toHaveTextContent(/@reviewer\s+Hello/);
    expect(within(renderedDraft).getByRole('link', { name: '@reviewer' })).toHaveAttribute('href', '/user/reviewer');
    expect(within(renderedDraft).getByText('Hello', { selector: 'strong' })).toBeInTheDocument();
  });
});

function feedItem(overrides: Partial<FeedItem>): FeedItem {
  return {
    id: 'post-1',
    feedItemType: 'post',
    actor: { id: 'user-1', username: 'reviewer', avatarUrl: null },
    media: null,
    body: null,
    activityType: null,
    seasonNumber: null,
    episodeNumber: null,
    createdAt: '2026-04-22T18:00:00Z',
    likeCount: 0,
    commentCount: 0,
    likedByViewer: false,
    ...overrides,
  };
}

function renderWithViewer(ui: ReactNode, viewer: unknown) {
  const queryClient = createTestQueryClient();
  queryClient.setQueryData(['auth', 'me'], viewer);
  return render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter>{ui}</MemoryRouter>
    </QueryClientProvider>,
  );
}

function renderCard(item: FeedItem) {
  return renderWithViewer(<ActivityCard item={item} />, null);
}

function renderCardWithRoutes(item: FeedItem) {
  return renderWithViewer(
    <Routes>
      <Route path="/" element={<ActivityCard item={item} />} />
      <Route path="/posts/:postId" element={<div>Post detail route</div>} />
      <Route path="/movie/:mediaSlug" element={<div>Media detail route</div>} />
      <Route path="/tv/:mediaSlug" element={<div>Media detail route</div>} />
      <Route path="/tv/:mediaSlug/season/:seasonNumber/episode/:episodeSlug" element={<EpisodeReviewRoute />} />
    </Routes>,
    null,
  );
}

function EpisodeReviewRoute() {
  const location = useLocation();
  return <div>Episode review route {location.hash}</div>;
}

function renderCardAsUser(item: FeedItem, user: Partial<{ id: string; role: string }> = {}) {
  return renderWithViewer(<ActivityCard item={item} />, {
    id: 'viewer-1',
    email: 'viewer@example.com',
    username: 'viewer',
    role: 'user',
    avatarUrl: null,
    bio: null,
    bannerUrl: null,
    ...user,
  });
}

function mockComments(postId: string, comments: unknown[]) {
  fetchMock.mockImplementation(async (input) => {
    const url = requestUrl(input);
    if (url.pathname === `/api/posts/${postId}/comments`) {
      return Response.json({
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
