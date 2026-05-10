import { render, screen } from '@testing-library/react';
import { describe, expect, test } from 'vitest';
import { MarkdownContent } from './MarkdownContent';

describe('MarkdownContent', () => {
  test('removes unsafe markdown links', () => {
    const { container } = render(<MarkdownContent content="[bad](javascript:alert(1)) [data](data:text/html;base64,abc)" />);

    expect(screen.queryByRole('link', { name: 'bad' })).toBeNull();
    expect(screen.queryByRole('link', { name: 'data' })).toBeNull();
    expect(container).toHaveTextContent('bad data');
  });

  test('keeps safe markdown links external-safe', () => {
    render(<MarkdownContent content="[site](https://quacktrack.tv)" />);

    const link = screen.getByRole('link', { name: 'site' });
    expect(link).toHaveAttribute('href', 'https://quacktrack.tv');
    expect(link).toHaveAttribute('target', '_blank');
    expect(link).toHaveAttribute('rel', 'noopener noreferrer');
  });
});
