import { fireEvent, render, screen } from '@testing-library/react';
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

  test.each([
    ['||Bruce *really* dies||', 'Bruce really dies'],
    ['||**Bruce dies**||', 'Bruce dies'],
    ['**||Bruce dies||**', 'Bruce dies'],
    ['||see [this](https://example.com) now||', 'see this now'],
    ['||https://example.com/end||', 'https://example.com/end'],
    ['||www.example.com|| after', 'www.example.com'],
  ])('hides the whole spoiler in %s', (content, hidden) => {
    const { container } = render(<MarkdownContent content={content} />);

    expect(screen.getByRole('button')).toHaveTextContent(hidden);
    expect(container).not.toHaveTextContent('||');
  });

  test.each(['a || b', 'nothing ||||'])('keeps markers that hide nothing in %s', (content) => {
    const { container } = render(<MarkdownContent content={content} />);

    expect(container).toHaveTextContent(content);
    expect(screen.queryByRole('button')).not.toBeInTheDocument();
  });

  test('reveals a spoiler before a link inside it can be opened', () => {
    render(<MarkdownContent content="||[site](https://example.com)||" />);
    const link = screen.getByRole('link', { name: 'site' });

    expect(fireEvent.click(link)).toBe(false);
    expect(screen.getByRole('button')).toHaveClass('spoiler--revealed');
    expect(fireEvent.click(link)).toBe(true);
  });
});
