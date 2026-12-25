import type { NavFn } from '../types';

export function EmptyState({ label, onNav }: { label: string; onNav?: NavFn }) {
  return (
    <div style={{ paddingBottom: 80 }}>
      <div
        className="card"
        style={{
          padding: 36,
          maxWidth: 540,
          margin: '0 auto',
          textAlign: 'center',
        }}
      >
        <div style={{ fontSize: 18, fontWeight: 600, letterSpacing: 0 }}>
          {label}
        </div>
        {onNav && (
          <>
            <p style={{ margin: '8px 0 20px', color: 'var(--text-dim)', fontSize: 13.5, lineHeight: 1.6 }}>
              Browse the catalog to pick something to add to your list.
            </p>
            <button className="btn btn-primary" onClick={() => onNav('browse')}>
              Browse catalog
            </button>
          </>
        )}
      </div>
    </div>
  );
}
