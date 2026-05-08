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

    const image = screen.getByRole('img', { name: 'Northwind TV Backdrop' });

    expect(image).toHaveAttribute(
      'src',
      'https://image.tmdb.org/t/p/w780/northwind-bg.jpg',
    );
    expect(image).toHaveAttribute('width', '780');
    expect(image).toHaveAttribute('height', '439');
  });

  test('renders movie posters with dimensions and descriptive alternative text', () => {
    const media: MediaSummary = {
      id: 157336,
      mediaType: 'movie',
      title: 'Interstellar',
      releaseYear: 2014,
      posterPath: '/interstellar.jpg',
      backdropPath: '/interstellar-bg.jpg',
      genreNames: ['Science Fiction'],
      rating10: 8.7,
      communityScore100: 91,
    };

    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });

    render(
      <QueryClientProvider client={qc}>
        <MemoryRouter>
          <CatalogPosterCard media={media} />
        </MemoryRouter>
      </QueryClientProvider>,
    );

    const image = screen.getByRole('img', { name: 'Interstellar Movie Poster' });

    expect(image).toHaveAttribute('src', 'https://image.tmdb.org/t/p/w342/interstellar.jpg');
    expect(image).toHaveAttribute('width', '342');
    expect(image).toHaveAttribute('height', '513');
  });
});
