import { useEffect, useRef, useState } from 'react';
import type { FeedType } from '../feed/api';

const FEED_FILTER_OPTIONS: Array<{ type: FeedType; label: string }> = [
  { type: 'status', label: 'Statuses' },
  { type: 'review', label: 'Reviews' },
  { type: 'post', label: 'Posts' },
];

export function FeedFilterMenu({
  selectedTypes,
  active,
  onToggle,
}: {
  selectedTypes: readonly FeedType[];
  active: boolean;
  onToggle: (type: FeedType) => void;
}) {
  const [open, setOpen] = useState(false);
  const wrapperRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!open) return undefined;

    const handlePointerDown = (event: PointerEvent) => {
      if (wrapperRef.current?.contains(event.target as Node)) return;
      setOpen(false);
    };
    const handleKeyDown = (event: globalThis.KeyboardEvent) => {
      if (event.key === 'Escape') {
        setOpen(false);
      }
    };

    document.addEventListener('pointerdown', handlePointerDown);
    document.addEventListener('keydown', handleKeyDown);
    return () => {
      document.removeEventListener('pointerdown', handlePointerDown);
      document.removeEventListener('keydown', handleKeyDown);
    };
  }, [open]);

  return (
    <div className="feed-filter-wrap" ref={wrapperRef}>
      <button
        type="button"
        className="feed-filter-button"
        aria-label="Filter feed"
        aria-expanded={open}
        aria-haspopup="true"
        title="Filter feed"
        onClick={() => setOpen((current) => !current)}
      >
        <FilterIcon />
        {active && <span className="feed-filter-dot" aria-hidden="true" />}
      </button>
      {open && (
        <div className="feed-filter-popover" role="group" aria-label="Feed filters">
          {FEED_FILTER_OPTIONS.map((option) => (
            <label key={option.type} className="feed-filter-option">
              <input
                type="checkbox"
                checked={selectedTypes.includes(option.type)}
                onChange={() => onToggle(option.type)}
              />
              <span>{option.label}</span>
            </label>
          ))}
        </div>
      )}
    </div>
  );
}

function FilterIcon() {
  return (
    <svg
      width="16"
      height="16"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="2"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      <path d="M3 5h18" />
      <path d="M6 12h12" />
      <path d="M10 19h4" />
    </svg>
  );
}
