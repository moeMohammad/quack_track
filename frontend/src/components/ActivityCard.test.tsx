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
    vi.useRealTimers();
    delete (navigator as unknown as Record<string, unknown>).share;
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

    expect(screen.getByRole('link', { name: 'Open rev2 profile' })).toHaveAttribute('href', '/user/rev2');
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

  test('shows share and report actions for another user written post', () => {
    renderCardAsUser({
      id: 'post-actions-1',
      feedItemType: 'post',
      actor: {
        id: 'author-1',
        username: 'regularfan',
        avatarUrl: null,
        role: 'user',
      },
      media: null,
      body: 'Written post action check',
      activityType: null,
      seasonNumber: null,
      episodeNumber: null,
      createdAt: '2026-04-22T18:00:00Z',
      likeCount: 0,
      commentCount: 0,
      likedByViewer: false,
    });

    expect(screen.getByRole('button', { name: 'Share post' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Report post' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Delete post' })).not.toBeInTheDocument();
  });

  test('copies the share URL for written posts when native share is unavailable', async () => {
    const user = userEvent.setup();
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, 'share', { configurable: true, value: undefined });
    Object.defineProperty(navigator, 'clipboard', { configurable: true, value: { writeText } });

    renderCardAsUser({
      id: 'post-share-1',
      feedItemType: 'post',
      actor: {
        id: 'author-share',
        username: 'regularfan',
        avatarUrl: null,
        role: 'user',
      },
      media: null,
      body: 'Written post share check',
      activityType: null,
      seasonNumber: null,
      episodeNumber: null,
      createdAt: '2026-04-22T18:00:00Z',
      likeCount: 0,
      commentCount: 0,
      likedByViewer: false,
    });

    await user.click(screen.getByRole('button', { name: 'Share post' }));

    await waitFor(() => {
      expect(writeText).toHaveBeenCalledWith('http://localhost:3000/posts/post-share-1');
    });
    const toast = screen.getByRole('status');
    const actionStrip = screen.getByRole('button', { name: 'Share post' }).closest('.activity-card-action-strip');

    expect(toast).toHaveClass('share-copy-toast');
    expect(toast).toHaveTextContent('Link copied');
    expect(actionStrip).not.toHaveTextContent('Link copied');
    expect(screen.queryByRole('dialog', { name: 'Share post' })).not.toBeInTheDocument();

    await waitFor(() => {
      expect(screen.queryByRole('status')).not.toBeInTheDocument();
    }, { timeout: 1200 });
  });

  test('uses native share directly for written posts when supported', async () => {
    const user = userEvent.setup();
    const share = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, 'share', { configurable: true, value: share });

    renderCardAsUser({
      id: 'post-share-1',
      feedItemType: 'post',
      actor: {
        id: 'author-share',
        username: 'regularfan',
        avatarUrl: null,
        role: 'user',
      },
      media: null,
      body: 'Written post share check',
      activityType: null,
      seasonNumber: null,
      episodeNumber: null,
      createdAt: '2026-04-22T18:00:00Z',
      likeCount: 0,
      commentCount: 0,
      likedByViewer: false,
    });

    await user.click(screen.getByRole('button', { name: 'Share post' }));

    expect(share).toHaveBeenCalledWith({
      title: 'Post by regularfan',
      url: 'http://localhost:3000/posts/post-share-1',
    });
    expect(screen.queryByRole('dialog', { name: 'Share post' })).not.toBeInTheDocument();
  });

  test('shows delete instead of report to privileged users on another user written post', () => {
    renderCardAsUser(
      {
        id: 'post-actions-2',
        feedItemType: 'post',
        actor: {
          id: 'author-2',
          username: 'regularfan',
          avatarUrl: null,
          role: 'user',
        },
        media: null,
        body: 'Moderator action check',
        activityType: null,
        seasonNumber: null,
        episodeNumber: null,
        createdAt: '2026-04-22T18:00:00Z',
        likeCount: 0,
        commentCount: 0,
        likedByViewer: false,
      },
      { id: 'moderator-1', role: 'moderator' },
    );

    expect(screen.getByRole('button', { name: 'Share post' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Delete post' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Report post' })).not.toBeInTheDocument();
  });

  test('does not show post actions for generated activity events', () => {
    renderCardAsUser({
      id: 'activity-actions-1',
      feedItemType: 'activity_event',
      actor: { id: 'user-1', username: 'reviewer', avatarUrl: null },
      media: {
        mediaType: 'tv',
        tmdbId: 202,
        title: 'Northwind',
        posterPath: '/northwind.jpg',
      },
      body: 'Watched Season 1 Episode 1 of Northwind',
      activityType: 'episode_watched',
      reviewId: null,
      seasonNumber: 1,
      episodeNumber: 1,
      createdAt: '2026-04-22T18:00:00Z',
      likeCount: 0,
      commentCount: 0,
      likedByViewer: false,
    });

    expect(screen.queryByRole('button', { name: 'Share post' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Report post' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Delete post' })).not.toBeInTheDocument();
  });

  test('does not show report or delete actions for generated post feed items', () => {
    renderCardAsUser({
      id: 'activity-actions-2',
      feedItemType: 'post',
      actor: { id: 'user-1', username: 'reviewer', avatarUrl: null },
      media: {
        mediaType: 'tv',
        tmdbId: 202,
        title: 'Northwind',
        posterPath: '/northwind.jpg',
      },
      body: 'Watched Season 1 Episode 1 of Northwind',
      activityType: 'episode_watched',
      reviewId: null,
      seasonNumber: 1,
      episodeNumber: 1,
      createdAt: '2026-04-22T18:00:00Z',
      likeCount: 0,
      commentCount: 0,
      likedByViewer: false,
    });

    expect(screen.queryByRole('button', { name: 'Report post' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Delete post' })).not.toBeInTheDocument();
  });

  test('marks the report reason as required', async () => {
    const user = userEvent.setup();

    renderCardAsUser({
      id: 'post-actions-report-required',
      feedItemType: 'post',
      actor: {
        id: 'author-report-required',
        username: 'regularfan',
        avatarUrl: null,
        role: 'user',
      },
      media: null,
      body: 'Report required reason check',
      activityType: null,
      seasonNumber: null,
      episodeNumber: null,
      createdAt: '2026-04-22T18:00:00Z',
      likeCount: 0,
      commentCount: 0,
      likedByViewer: false,
    });

    await user.click(screen.getByRole('button', { name: 'Report post' }));

    const dialog = screen.getByRole('dialog', { name: 'Report post' });
    expect(within(dialog).getByText('Reason (required)')).toBeInTheDocument();
    expect(within(dialog).getByRole('textbox')).toBeRequired();
  });

  test('marks the staff delete reason as required', async () => {
    const user = userEvent.setup();

    renderCardAsUser(
      {
        id: 'post-actions-delete-required',
        feedItemType: 'post',
        actor: {
          id: 'author-delete-required',
          username: 'regularfan',
          avatarUrl: null,
          role: 'user',
        },
        media: null,
        body: 'Delete required reason check',
        activityType: null,
        seasonNumber: null,
        episodeNumber: null,
        createdAt: '2026-04-22T18:00:00Z',
        likeCount: 0,
        commentCount: 0,
        likedByViewer: false,
      },
      { id: 'moderator-1', role: 'moderator' },
    );

    await user.click(screen.getByRole('button', { name: 'Delete post' }));

    const dialog = screen.getByRole('dialog', { name: 'Delete post' });
    expect(within(dialog).getByText('Reason (required)')).toBeInTheDocument();
    expect(within(dialog).getByRole('textbox')).toBeRequired();
  });

  test('confirms own written post deletion without asking for a reason', async () => {
    const user = userEvent.setup();
    fetchMock.mockResolvedValueOnce(new Response(null, { status: 204 }));

    renderCardAsUser({
      id: 'post-actions-3',
      feedItemType: 'post',
      actor: {
        id: 'viewer-1',
        username: 'viewer',
        avatarUrl: null,
        role: 'user',
      },
      media: null,
      body: 'Own post delete check',
      activityType: null,
      seasonNumber: null,
      episodeNumber: null,
      createdAt: '2026-04-22T18:00:00Z',
      likeCount: 0,
      commentCount: 0,
      likedByViewer: false,
    });

    await user.click(screen.getByRole('button', { name: 'Delete post' }));

    const dialog = screen.getByRole('dialog', { name: 'Delete post' });
    expect(within(dialog).getByText('Are you sure want to delete this post')).toBeInTheDocument();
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

  test('reveals spoiler text without opening the post when clicked', async () => {
    const user = userEvent.setup();

    renderCardWithRoutes({
      id: 'post-spoiler-click',
      feedItemType: 'post',
      actor: { id: 'user-1', username: 'reviewer', avatarUrl: null },
      media: null,
      body: 'Spoiler: ||the butler did it||',
      activityType: null,
      seasonNumber: null,
      episodeNumber: null,
      createdAt: '2026-04-22T18:00:00Z',
      likeCount: 4,
      commentCount: 2,
      likedByViewer: false,
    });

    await user.click(screen.getByRole('button', { name: 'the butler did it' }));

    expect(screen.getByRole('button', { name: 'the butler did it' })).toHaveClass('spoiler--revealed');
    expect(screen.queryByText('Post detail route')).not.toBeInTheDocument();
  });

  test('reveals spoiler text without opening the post from the keyboard', async () => {
    const user = userEvent.setup();

    renderCardWithRoutes({
      id: 'post-spoiler-keyboard',
      feedItemType: 'post',
      actor: { id: 'user-1', username: 'reviewer', avatarUrl: null },
      media: null,
      body: 'Spoiler: ||keyboard secret||',
      activityType: null,
      seasonNumber: null,
      episodeNumber: null,
      createdAt: '2026-04-22T18:00:00Z',
      likeCount: 4,
      commentCount: 2,
      likedByViewer: false,
    });

    screen.getByRole('button', { name: 'keyboard secret' }).focus();
    await user.keyboard('{Enter}');

    expect(screen.getByRole('button', { name: 'keyboard secret' })).toHaveClass('spoiler--revealed');
    expect(screen.queryByText('Post detail route')).not.toBeInTheDocument();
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

    await user.click(screen.getByAltText('Northwind TV Poster'));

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

  test('styles role tags as flat tinted pills that fit the site', () => {
    expect(indexCss).toMatch(/\.user-role-tag\s*\{[\s\S]*border-radius:\s*999px;/);
    expect(indexCss).toMatch(/\.user-role-tag\s*\{[\s\S]*border:\s*1px solid color-mix\(in srgb, var\(--role-color\) 36%, transparent\);/);
    expect(indexCss).toMatch(/\.user-role-tag\s*\{[\s\S]*background:\s*color-mix\(in srgb, var\(--role-color\) 12%, transparent\);/);
    expect(indexCss).toMatch(/\.user-role-tag\s*\{[\s\S]*color:\s*var\(--role-color\);/);
    expect(indexCss).toMatch(/\.user-role-tag\s*\{[\s\S]*min-height:\s*22px;/);
    expect(indexCss).toMatch(/\.user-role-tag\s*\{[\s\S]*font-size:\s*11px;/);
    expect(indexCss).not.toMatch(/\.user-role-tag\s*\{[^}]*box-shadow:/);
    expect(indexCss).not.toMatch(/\.user-role-tag\s*\{[^}]*text-shadow:/);
    expect(indexCss).toMatch(/\.user-role-tag-moderator\s*\{[\s\S]*--role-color:\s*#3fbb5e;/);
    expect(indexCss).toMatch(/\.user-role-tag-admin\s*\{[\s\S]*--role-color:\s*#4aa6ff;/);
    expect(indexCss).toMatch(/\.user-role-tag-owner\s*\{[\s\S]*--role-color:\s*var\(--accent\);/);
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
      '/tv/202-northwind/season/1/episode/3-episode-3#review-review-1',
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
      '/tv/202-northwind?season=2#review-review-2',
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
    expect(within(renderedDraft).getByRole('link', { name: '@reviewer' })).toHaveAttribute('href', '/user/reviewer');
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
          <Route path="/movie/:mediaSlug" element={<div>Media detail route</div>} />
          <Route path="/tv/:mediaSlug" element={<div>Media detail route</div>} />
          <Route path="/tv/:mediaSlug/season/:seasonNumber/episode/:episodeSlug" element={<EpisodeReviewRoute />} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

function EpisodeReviewRoute() {
  const location = useLocation();
  return <div>Episode review route {location.hash}</div>;
}

function renderCardAsUser(item: FeedItem, user: Partial<{ id: string; role: string }> = {}) {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: { retry: false },
      mutations: { retry: false },
    },
  });
  queryClient.setQueryData(['auth', 'me'], {
    id: user.id ?? 'viewer-1',
    email: 'viewer@example.com',
    username: 'viewer',
    role: user.role ?? 'user',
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
