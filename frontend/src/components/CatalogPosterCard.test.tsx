import { render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { describe, expect, test } from 'vitest';
import { CatalogPosterCard } from './CatalogPosterCard';
import type { MediaSummary } from '../types';

describe('CatalogPosterCard', () => {
  test('falls back to backdrop art when a poster is unavailable', () => {
    const media: MediaSummary = {
      id: 202,
      mediaType: 'tv',
      title: 'Northwind',
      releaseYear: 2025,
      posterPath: null,
      backdropPath: '/northwind-bg.jpg',
      genreNames: ['Mystery'],
      rating10: 8.4,
      communityScore100: 84,
    };

    render(
      <MemoryRouter>
        <CatalogPosterCard media={media} />
      </MemoryRouter>,
    );

    expect(screen.getByRole('img', { name: 'Northwind' })).toHaveAttribute(
      'src',
      'https://image.tmdb.org/t/p/w780/northwind-bg.jpg',
    );
  });
});
