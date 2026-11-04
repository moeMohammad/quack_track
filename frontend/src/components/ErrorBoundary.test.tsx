import { render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import { ErrorBoundary } from './ErrorBoundary';

function Broken(): never {
  throw new Error('render failed');
}

describe('ErrorBoundary', () => {
  beforeEach(() => {
    vi.spyOn(console, 'error').mockImplementation(() => {});
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  test('renders children when nothing throws', () => {
    render(<ErrorBoundary><p>Library</p></ErrorBoundary>);

    expect(screen.getByText('Library')).toBeInTheDocument();
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });

  test('shows a recovery message instead of blanking the page', () => {
    render(<ErrorBoundary><Broken /></ErrorBoundary>);

    expect(screen.getByRole('alert')).toHaveTextContent('Something went wrong');
    expect(screen.getByRole('button', { name: 'Reload page' })).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Go home' })).toHaveAttribute('href', '/');
  });

  test('leaves content outside the boundary in place', () => {
    render(
      <>
        <nav>Navbar</nav>
        <ErrorBoundary><Broken /></ErrorBoundary>
      </>,
    );

    expect(screen.getByText('Navbar')).toBeInTheDocument();
    expect(screen.getByRole('alert')).toBeInTheDocument();
  });

  test('recovers when the reset key changes', () => {
    const { rerender } = render(<ErrorBoundary resetKey="/broken"><Broken /></ErrorBoundary>);
    expect(screen.getByRole('alert')).toBeInTheDocument();

    rerender(<ErrorBoundary resetKey="/browse"><p>Browse</p></ErrorBoundary>);

    expect(screen.getByText('Browse')).toBeInTheDocument();
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });

  test('stays on the fallback while the reset key is unchanged', () => {
    const { rerender } = render(<ErrorBoundary resetKey="/broken"><Broken /></ErrorBoundary>);

    rerender(<ErrorBoundary resetKey="/broken"><p>Browse</p></ErrorBoundary>);

    expect(screen.getByRole('alert')).toBeInTheDocument();
  });
});
