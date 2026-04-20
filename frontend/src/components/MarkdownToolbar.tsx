import type { RefObject } from 'react';

interface Props {
  textareaRef: RefObject<HTMLTextAreaElement | null>;
  value: string;
  onChange: (next: string) => void;
  maxLength?: number;
}

type Mutation = { value: string; selStart: number; selEnd: number };

export function MarkdownToolbar({ textareaRef, value, onChange, maxLength }: Props) {
  const run = (mutate: (ta: HTMLTextAreaElement, v: string) => Mutation) => {
    const ta = textareaRef.current;
    if (!ta) return;
    const result = mutate(ta, value);
    let nextValue = result.value;
    let { selStart, selEnd } = result;
    if (maxLength && nextValue.length > maxLength) {
      nextValue = nextValue.slice(0, maxLength);
      selStart = Math.min(selStart, nextValue.length);
      selEnd = Math.min(selEnd, nextValue.length);
    }
    onChange(nextValue);
    queueMicrotask(() => {
      ta.focus();
      ta.setSelectionRange(selStart, selEnd);
    });
  };

  const wrap = (before: string, after: string, placeholder: string) => (ta: HTMLTextAreaElement, v: string): Mutation => {
    const start = ta.selectionStart;
    const end = ta.selectionEnd;
    const hasSelection = start !== end;
    const inner = hasSelection ? v.slice(start, end) : placeholder;
    const next = v.slice(0, start) + before + inner + after + v.slice(end);
    return {
      value: next,
      selStart: start + before.length,
      selEnd: start + before.length + inner.length,
    };
  };

  const prefixLines = (prefix: string | ((index: number) => string)) => (ta: HTMLTextAreaElement, v: string): Mutation => {
    const start = ta.selectionStart;
    const end = ta.selectionEnd;
    const lineStart = v.lastIndexOf('\n', start - 1) + 1;
    const lineEnd = (() => {
      const next = v.indexOf('\n', end);
      return next === -1 ? v.length : next;
    })();
    const block = v.slice(lineStart, lineEnd);
    const lines = block.split('\n');
    const transformed = lines
      .map((line, i) => {
        const p = typeof prefix === 'function' ? prefix(i) : prefix;
        return p + line;
      })
      .join('\n');
    const next = v.slice(0, lineStart) + transformed + v.slice(lineEnd);
    const delta = transformed.length - block.length;
    return { value: next, selStart: lineStart, selEnd: lineEnd + delta };
  };

  const insertLink = (ta: HTMLTextAreaElement, v: string): Mutation => {
    const start = ta.selectionStart;
    const end = ta.selectionEnd;
    const hasSelection = start !== end;
    const text = hasSelection ? v.slice(start, end) : 'link text';
    const urlPlaceholder = 'https://example.com';
    const snippet = `[${text}](${urlPlaceholder})`;
    const next = v.slice(0, start) + snippet + v.slice(end);
    const urlStart = start + text.length + 3;
    const urlEnd = urlStart + urlPlaceholder.length;
    return { value: next, selStart: urlStart, selEnd: urlEnd };
  };

  const insertCode = (ta: HTMLTextAreaElement, v: string): Mutation => {
    const start = ta.selectionStart;
    const end = ta.selectionEnd;
    const selected = v.slice(start, end);
    const isBlock = selected.includes('\n');
    if (isBlock) {
      const snippet = '```\n' + (selected || 'code') + '\n```';
      const next = v.slice(0, start) + snippet + v.slice(end);
      return {
        value: next,
        selStart: start + 4,
        selEnd: start + 4 + (selected || 'code').length,
      };
    }
    return wrap('`', '`', 'code')(ta, v);
  };

  const buttons: { title: string; onClick: () => void; render: React.ReactNode }[] = [
    {
      title: 'Bold',
      onClick: () => run(wrap('**', '**', 'bold text')),
      render: <span style={{ fontWeight: 700 }}>B</span>,
    },
    {
      title: 'Italic',
      onClick: () => run(wrap('*', '*', 'italic text')),
      render: <span style={{ fontStyle: 'italic', fontFamily: 'serif' }}>I</span>,
    },
    {
      title: 'Strikethrough',
      onClick: () => run(wrap('~~', '~~', 'strikethrough')),
      render: <span style={{ textDecoration: 'line-through' }}>S</span>,
    },
    {
      title: 'Spoiler',
      onClick: () => run(wrap('||', '||', 'spoiler')),
      render: <EyeOffIcon />,
    },
    {
      title: 'Link',
      onClick: () => run(insertLink),
      render: <LinkIcon />,
    },
    {
      title: 'Heading',
      onClick: () => run(prefixLines('## ')),
      render: <span style={{ fontWeight: 700, fontSize: 13 }}>H</span>,
    },
    {
      title: 'Quote',
      onClick: () => run(prefixLines('> ')),
      render: <QuoteIcon />,
    },
    {
      title: 'Bullet list',
      onClick: () => run(prefixLines('- ')),
      render: <ListIcon />,
    },
    {
      title: 'Numbered list',
      onClick: () => run(prefixLines((i) => `${i + 1}. `)),
      render: <OrderedListIcon />,
    },
    {
      title: 'Code',
      onClick: () => run(insertCode),
      render: <CodeIcon />,
    },
  ];

  return (
    <div
      style={{
        display: 'flex',
        alignItems: 'center',
        gap: 2,
        flexWrap: 'wrap',
      }}
    >
      {buttons.map((b) => (
        <button
          key={b.title}
          type="button"
          title={b.title}
          aria-label={b.title}
          onClick={(e) => {
            e.preventDefault();
            b.onClick();
          }}
          style={{
            width: 28,
            height: 28,
            display: 'inline-flex',
            alignItems: 'center',
            justifyContent: 'center',
            background: 'transparent',
            border: 'none',
            borderRadius: 6,
            cursor: 'pointer',
            color: 'var(--text-dim)',
            fontSize: 13,
            fontFamily: 'inherit',
            padding: 0,
          }}
          onMouseEnter={(e) => {
            e.currentTarget.style.background = 'var(--bg-hover)';
            e.currentTarget.style.color = 'var(--text)';
          }}
          onMouseLeave={(e) => {
            e.currentTarget.style.background = 'transparent';
            e.currentTarget.style.color = 'var(--text-dim)';
          }}
        >
          {b.render}
        </button>
      ))}
    </div>
  );
}

function EyeOffIcon() {
  return (
    <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
      <path d="M9.88 9.88a3 3 0 1 0 4.24 4.24" />
      <path d="M10.73 5.08A10.43 10.43 0 0 1 12 5c7 0 11 7 11 7a13.16 13.16 0 0 1-1.67 2.68" />
      <path d="M6.61 6.61A13.526 13.526 0 0 0 1 12s4 7 11 7a9.74 9.74 0 0 0 5.39-1.61" />
      <line x1="2" y1="2" x2="22" y2="22" />
    </svg>
  );
}

function LinkIcon() {
  return (
    <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
      <path d="M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71" />
      <path d="M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71" />
    </svg>
  );
}

function QuoteIcon() {
  return (
    <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
      <path d="M3 21c3 0 7-1 7-8V5c0-1.25-.76-2.016-2-2H4c-1.25 0-2 .75-2 1.97V11c0 1.25.75 2 2 2h3" />
      <path d="M15 21c3 0 7-1 7-8V5c0-1.25-.76-2.016-2-2h-4c-1.25 0-2 .75-2 1.97V11c0 1.25.75 2 2 2h3" />
    </svg>
  );
}

function ListIcon() {
  return (
    <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
      <line x1="8" y1="6" x2="21" y2="6" />
      <line x1="8" y1="12" x2="21" y2="12" />
      <line x1="8" y1="18" x2="21" y2="18" />
      <circle cx="4" cy="6" r="1" fill="currentColor" />
      <circle cx="4" cy="12" r="1" fill="currentColor" />
      <circle cx="4" cy="18" r="1" fill="currentColor" />
    </svg>
  );
}

function OrderedListIcon() {
  return (
    <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
      <line x1="10" y1="6" x2="21" y2="6" />
      <line x1="10" y1="12" x2="21" y2="12" />
      <line x1="10" y1="18" x2="21" y2="18" />
      <path d="M4 6h1v4" />
      <path d="M4 10h2" />
      <path d="M6 18H4c0-1 2-2 2-3s-1-1.5-2-1" />
    </svg>
  );
}

function CodeIcon() {
  return (
    <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
      <polyline points="16 18 22 12 16 6" />
      <polyline points="8 6 2 12 8 18" />
    </svg>
  );
}
