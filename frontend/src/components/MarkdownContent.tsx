import { Fragment, isValidElement, useState, type ReactNode } from 'react';
import ReactMarkdown from 'react-markdown';
import remarkGfm from 'remark-gfm';

interface Props {
  content: string;
  className?: string;
}

export function MarkdownContent({ content, className }: Props) {
  return (
    <div className={`md-content ${className ?? ''}`.trim()}>
      <ReactMarkdown
        skipHtml
        remarkPlugins={[remarkGfm]}
        components={{
          img: () => null,
          p: ({ children }) => <p>{processSpoilers(children)}</p>,
          li: ({ children }) => <li>{processSpoilers(children)}</li>,
          em: ({ children }) => <em>{processSpoilers(children)}</em>,
          strong: ({ children }) => <strong>{processSpoilers(children)}</strong>,
          del: ({ children }) => <del>{processSpoilers(children)}</del>,
          blockquote: ({ children }) => <blockquote>{processSpoilers(children)}</blockquote>,
          h1: ({ children }) => <h1>{processSpoilers(children)}</h1>,
          h2: ({ children }) => <h2>{processSpoilers(children)}</h2>,
          h3: ({ children }) => <h3>{processSpoilers(children)}</h3>,
          h4: ({ children }) => <h4>{processSpoilers(children)}</h4>,
          h5: ({ children }) => <h5>{processSpoilers(children)}</h5>,
          h6: ({ children }) => <h6>{processSpoilers(children)}</h6>,
          a: ({ href, children }) => {
            const safeHref = safeLinkHref(href);
            if (!safeHref) {
              return <>{processSpoilers(children)}</>;
            }
            return (
              <a href={safeHref} target="_blank" rel="noopener noreferrer">
                {processSpoilers(children)}
              </a>
            );
          },
        }}
      >
        {content}
      </ReactMarkdown>
    </div>
  );
}

function safeLinkHref(href?: string): string | null {
  if (!href) {
    return null;
  }
  if (href.startsWith('/') || href.startsWith('#')) {
    return href;
  }
  try {
    const url = new URL(href);
    return ['http:', 'https:', 'mailto:'].includes(url.protocol) ? href : null;
  } catch {
    return null;
  }
}

function processSpoilers(children: ReactNode): ReactNode {
  if (typeof children === 'string') {
    return splitSpoilers(children);
  }
  if (Array.isArray(children)) {
    return children.map((child, i) => (
      <Fragment key={i}>{processSpoilers(child)}</Fragment>
    ));
  }
  if (isValidElement(children)) {
    return children;
  }
  return children;
}

function splitSpoilers(text: string): ReactNode[] {
  const parts = text.split(/(\|\|[^|]+?\|\|)/g);
  return parts.map((part, i) => {
    if (part.startsWith('||') && part.endsWith('||') && part.length > 4) {
      return <Spoiler key={i}>{part.slice(2, -2)}</Spoiler>;
    }
    return part;
  });
}

function Spoiler({ children }: { children: ReactNode }) {
  const [revealed, setRevealed] = useState(false);
  return (
    <span
      className={`spoiler${revealed ? ' spoiler--revealed' : ''}`}
      onClick={(e) => {
        e.preventDefault();
        e.stopPropagation();
        setRevealed(true);
      }}
      role="button"
      tabIndex={0}
      onKeyDown={(e) => {
        if (e.key === 'Enter' || e.key === ' ') {
          e.preventDefault();
          e.stopPropagation();
          setRevealed(true);
        }
      }}
      title={revealed ? undefined : 'Click to reveal spoiler'}
    >
      {children}
    </span>
  );
}
