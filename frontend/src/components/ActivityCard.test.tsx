import { render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { describe, expect, test } from 'vitest';
import type { FeedItem } from '../feed/api';
import { ActivityCard } from './ActivityCard';

describe('ActivityCard', () => {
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
    };

    render(
      <MemoryRouter>
        <ActivityCard item={item} />
      </MemoryRouter>,
    );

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
    };

    render(
      <MemoryRouter>
        <ActivityCard item={item} />
      </MemoryRouter>,
    );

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
    };

    render(
      <MemoryRouter>
        <ActivityCard item={item} />
      </MemoryRouter>,
    );

    expect(screen.getByRole('link', { name: 'Open rev2 profile' })).toHaveAttribute('href', '/u/rev2');
  });
});
