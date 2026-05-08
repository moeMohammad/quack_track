import { render, screen, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { describe, expect, test } from 'vitest';
import { CollectionFolderCard } from './CollectionFolderCard';
import type { CollectionSummary } from './api';

describe('CollectionFolderCard', () => {
  test('shows three front-facing preview thumbnails without a folder shell', () => {
    render(
      <MemoryRouter>
        <CollectionFolderCard collection={collection()} username="duckfan" />
      </MemoryRouter>,
    );

    const preview = screen.getByLabelText('Collection preview thumbnails');
    const posters = within(preview).getAllByRole('img');

    expect(posters).toHaveLength(3);
    expect(posters[0]).toHaveAccessibleName('The Quiet Hour Movie Poster');
    expect(posters[1]).toHaveAccessibleName('Northwind TV Poster');
    expect(posters[2]).toHaveAccessibleName('Lantern Road Movie Poster');
    expect(within(preview).queryByTestId('folder-shell')).not.toBeInTheDocument();
  });
});

function collection(): CollectionSummary {
  return {
    id: 'collection-1',
    name: 'Halloween',
    slug: 'halloween',
    description: 'October watches.',
    itemCount: 3,
    previewItems: [
      {
        mediaType: 'movie',
        tmdbId: 101,
        title: 'The Quiet Hour',
        releaseYear: 2024,
        posterPath: '/quiet.jpg',
        backdropPath: null,
      },
      {
        mediaType: 'tv',
        tmdbId: 202,
        title: 'Northwind',
        releaseYear: 2025,
        posterPath: '/northwind.jpg',
        backdropPath: null,
      },
      {
        mediaType: 'movie',
        tmdbId: 102,
        title: 'Lantern Road',
        releaseYear: 2024,
        posterPath: '/lantern.jpg',
        backdropPath: null,
      },
    ],
    createdAt: '2026-05-01T00:00:00Z',
    updatedAt: '2026-05-01T00:00:00Z',
    ownedByViewer: true,
    containsRequestedMedia: null,
    visibility: 'public',
  };
}
