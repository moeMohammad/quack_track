import { act, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import { PosterImage } from './PosterImage';

const ALT = 'Silo TV Poster';

function poster() {
  return screen.getByRole('img', { name: ALT });
}

function renderPoster(path = '/silo.jpg', showTitle = true) {
  return <PosterImage path={path} size="w185" title="Silo" mediaType="tv" showTitle={showTitle} />;
}

function waitForRetry() {
  act(() => {
    vi.advanceTimersByTime(2_000);
  });
}

describe('PosterImage', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  test('shows the title placeholder after a failed load, then retries the same image', () => {
    render(renderPoster());
    const firstAttempt = poster();
    fireEvent.error(firstAttempt);

    expect(poster().tagName).toBe('DIV');
    expect(screen.getByText('Silo')).toBeInTheDocument();

    waitForRetry();

    expect(poster().tagName).toBe('IMG');
    expect(poster()).not.toBe(firstAttempt);
    expect(poster()).toHaveAttribute('src', 'https://image.tmdb.org/t/p/w185/silo.jpg');
    expect(screen.queryByText('Silo')).not.toBeInTheDocument();
  });

  test('keeps the placeholder when the retry fails too', () => {
    render(renderPoster());
    fireEvent.error(poster());
    waitForRetry();
    fireEvent.error(poster());

    act(() => {
      vi.advanceTimersByTime(60_000);
    });

    expect(poster().tagName).toBe('DIV');
    expect(screen.getByText('Silo')).toBeInTheDocument();
  });

  test('starts over when the poster changes', () => {
    const { rerender } = render(renderPoster());
    fireEvent.error(poster());

    rerender(renderPoster('/silo-new.jpg'));

    expect(poster()).toHaveAttribute('src', 'https://image.tmdb.org/t/p/w185/silo-new.jpg');
  });

  test('leaves the title out of small thumbnails but keeps the accessible name', () => {
    render(renderPoster('/silo.jpg', false));
    fireEvent.error(poster());

    expect(poster().tagName).toBe('DIV');
    expect(screen.queryByText('Silo')).not.toBeInTheDocument();
  });
});
