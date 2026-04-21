import { render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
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

    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });

    render(
      <QueryClientProvider client={qc}>
        <MemoryRouter>
          <CatalogPosterCard media={media} />
        </MemoryRouter>
      </QueryClientProvider>,
    );

    expect(screen.getByRole('img', { name: 'Northwind' })).toHaveAttribute(
      'src',
      'https://image.tmdb.org/t/p/w780/northwind-bg.jpg',
    );
  });
});
