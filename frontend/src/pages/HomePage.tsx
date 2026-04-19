import type { NavFn } from '../types';

interface Props {
  onNav: NavFn;
}

export function HomePage({ onNav }: Props) {
  return (
    <div className="container" style={{ paddingTop: 48, paddingBottom: 80 }}>
      <div
        className="card"
        style={{
          padding: 40,
          maxWidth: 620,
          margin: '40px auto 0',
          textAlign: 'center',
        }}
      >
        <h1 style={{ margin: 0, fontSize: 26, fontWeight: 600, letterSpacing: '-0.02em' }}>
          Your feed is empty
        </h1>
        <p style={{ margin: '12px 0 24px', color: 'var(--text-dim)', lineHeight: 1.6, fontSize: 14 }}>
          Add shows and movies to your list to see activity and progress here. Start by browsing the
          catalog and tracking what you're watching.
        </p>
        <button className="btn btn-primary" onClick={() => onNav('browse')}>
          Browse catalog
        </button>
      </div>
    </div>
  );
}
