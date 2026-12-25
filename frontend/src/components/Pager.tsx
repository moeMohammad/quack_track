interface Props {
  label: string;
  page: number;
  totalPages: number;
  disabled?: boolean;
  onPageChange: (page: number) => void;
}

/** Previous/Next controls for one-based pages; renders nothing for a single page. */
export function Pager({ label, page, totalPages, disabled = false, onPageChange }: Props) {
  if (totalPages <= 1) return null;

  return (
    <nav
      aria-label={label}
      style={{ display: 'flex', alignItems: 'center', justifyContent: 'center', gap: 16 }}
    >
      <button type="button" className="btn" disabled={disabled || page <= 1} onClick={() => onPageChange(page - 1)}>
        Previous
      </button>
      <span style={{ fontSize: 13, color: 'var(--text-dim)' }}>
        Page {page} of {totalPages}
      </span>
      <button
        type="button"
        className="btn"
        disabled={disabled || page >= totalPages}
        onClick={() => onPageChange(page + 1)}
      >
        Next
      </button>
    </nav>
  );
}
