import { memo, useState, type ReactNode } from 'react';
import ReactMarkdown, { type Components } from 'react-markdown';
import remarkGfm from 'remark-gfm';

interface Props {
  content: string;
  className?: string;
}

interface MarkdownNode {
  type: string;
  value?: string;
  url?: string;
  children?: MarkdownNode[];
  data?: { hName: string };
}

const SPOILER_MARKER = '||';
const REMARK_PLUGINS = [remarkGfm, remarkSpoilers];

const MARKDOWN_COMPONENTS: Components = {
  img: () => null,
  // Raw HTML is skipped, so the only spans are the ones remarkSpoilers creates.
  span: ({ children }) => <Spoiler>{children}</Spoiler>,
  a: ({ href, children }) => {
    const safeHref = safeLinkHref(href);
    if (!safeHref) {
      return <>{children}</>;
    }
    return (
      <a href={safeHref} target="_blank" rel="noopener noreferrer" onClick={(event) => event.stopPropagation()}>
        {children}
      </a>
    );
  },
};

export const MarkdownContent = memo(function MarkdownContent({ content, className }: Props) {
  return (
    <div className={`md-content ${className ?? ''}`.trim()}>
      <ReactMarkdown
        skipHtml
        remarkPlugins={REMARK_PLUGINS}
        components={MARKDOWN_COMPONENTS}
      >
        {content}
      </ReactMarkdown>
    </div>
  );
});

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

/** Turns `||text||` into spoilers, including text that contains other formatting. */
function remarkSpoilers() {
  return wrapSpoilers;
}

function wrapSpoilers(node: MarkdownNode) {
  if (!node.children) return;

  const wrapped: MarkdownNode[] = [];
  let opening = -1;
  for (const child of node.children.flatMap(splitAtSpoilerMarkers)) {
    if (child.type !== 'text' || child.value !== SPOILER_MARKER) {
      wrapped.push(child);
    } else if (opening >= 0 && opening < wrapped.length - 1) {
      const children = wrapped.splice(opening + 1);
      wrapped[opening] = { type: 'spoiler', data: { hName: 'span' }, children };
      opening = -1;
    } else {
      opening = wrapped.push(child) - 1;
    }
  }
  node.children = wrapped;
  wrapped.forEach(wrapSpoilers);
}

function splitAtSpoilerMarkers(node: MarkdownNode): MarkdownNode[] {
  if (node.type === 'text') {
    return (node.value ?? '')
      .split(/(\|\|)/)
      .filter(Boolean)
      .map((value) => ({ type: 'text', value }));
  }
  // A bare URL swallows the marker that follows it: `||https://example.com||`.
  const text = node.type === 'link' ? node.children?.[0]?.value : undefined;
  const markerAt = text?.indexOf(SPOILER_MARKER) ?? -1;
  if (text && markerAt > 0 && node.url?.endsWith(text)) {
    const rest = text.slice(markerAt);
    return [
      { ...node, url: node.url.slice(0, -rest.length), children: [{ type: 'text', value: text.slice(0, markerAt) }] },
      ...splitAtSpoilerMarkers({ type: 'text', value: rest }),
    ];
  }
  return [node];
}

function Spoiler({ children }: { children: ReactNode }) {
  const [revealed, setRevealed] = useState(false);
  return (
    <span
      className={`spoiler${revealed ? ' spoiler--revealed' : ''}`}
      // Capturing keeps a link inside the spoiler from opening before it is revealed.
      onClickCapture={(e) => {
        if (revealed) return;
        e.preventDefault();
        e.stopPropagation();
        setRevealed(true);
      }}
      onClick={(e) => e.stopPropagation()}
      role="button"
      tabIndex={0}
      onKeyDown={(e) => {
        if (!revealed && (e.key === 'Enter' || e.key === ' ')) {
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
