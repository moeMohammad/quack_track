import { QueryClient } from '@tanstack/react-query';
import { describe, expect, it, vi } from 'vitest';
import { invalidateStaleLibraryMedia } from './queryHooks';

describe('invalidateStaleLibraryMedia', () => {
  it('invalidates cached library queries when a detail poster changed', () => {
    const queryClient = new QueryClient();
    queryClient.setQueryData(['user-library', 'alex', 'movie', 'planning', 'default', 'desc', 'page'], {
      pages: [
        {
          content: [
            {
              mediaType: 'movie',
              mediaVariant: 'main',
              tmdbId: 9001,
              title: 'Dune: Part Three',
              posterPath: '/dune-old.jpg',
            },
          ],
        },
      ],
      pageParams: [0],
    });
    const invalidateSpy = vi.spyOn(queryClient, 'invalidateQueries');

    invalidateStaleLibraryMedia(queryClient, 'movie', 9001, 'main', {
      title: 'Dune: Part Three',
      posterPath: '/dune-new.jpg',
    });

    expect(invalidateSpy).toHaveBeenCalledWith({ queryKey: ['user-library'] });
    expect(invalidateSpy).toHaveBeenCalledWith({ queryKey: ['airing-soon'] });
    expect(invalidateSpy).toHaveBeenCalledWith({ queryKey: ['collections'] });
  });

  it('skips invalidation when cached library poster and title already match', () => {
    const queryClient = new QueryClient();
    queryClient.setQueryData(['user-library', 'alex', 'tv', null, true], [
      {
        mediaType: 'tv',
        mediaVariant: 'main',
        tmdbId: 125988,
        title: 'Silo',
        posterPath: '/silo-new.jpg',
      },
    ]);
    const invalidateSpy = vi.spyOn(queryClient, 'invalidateQueries');

    invalidateStaleLibraryMedia(queryClient, 'tv', 125988, 'main', {
      title: 'Silo',
      posterPath: '/silo-new.jpg',
    });

    expect(invalidateSpy).not.toHaveBeenCalled();
  });
});
