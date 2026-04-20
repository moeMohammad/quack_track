import { useState } from 'react';
import type { NavFn } from '../types';
import { Avatar } from '../components/Avatar';
import { useMe } from '../auth/queryHooks';

interface Props {
  onNav: NavFn;
}

const MAX_LEN = 280;

export function HomePage({ onNav }: Props) {
  const me = useMe();
  const username = me.data?.username ?? '';

  return (
    <div className="container" style={{ paddingTop: 32, paddingBottom: 80, maxWidth: 720 }}>
      <StatusComposer username={username} />

      <div
        className="card"
        style={{
          padding: 40,
          marginTop: 18,
          textAlign: 'center',
        }}
      >
        <h1 style={{ margin: 0, fontSize: 22, fontWeight: 600, letterSpacing: '-0.02em' }}>
          Your feed is empty
        </h1>
        <p style={{ margin: '10px 0 20px', color: 'var(--text-dim)', lineHeight: 1.6, fontSize: 13.5 }}>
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

function StatusComposer({ username }: { username: string }) {
  const [draft, setDraft] = useState('');

  const handlePost = () => {
    if (!draft.trim()) return;
    setDraft('');
  };

  return (
    <div
      className="card"
      style={{ padding: 14, display: 'flex', gap: 12, alignItems: 'flex-start' }}
    >
      <Avatar name={username || '??'} hue={28} size={36} />
      <div style={{ flex: 1, minWidth: 0 }}>
        <textarea
          value={draft}
          onChange={(e) => setDraft(e.target.value.slice(0, MAX_LEN))}
          placeholder="Write a status…"
          style={{
            width: '100%',
            minHeight: 40,
            resize: 'none',
            background: 'transparent',
            border: 'none',
            outline: 'none',
            color: 'var(--text)',
            fontFamily: 'inherit',
            fontSize: 14,
            lineHeight: 1.5,
          }}
        />
        {draft && (
          <div
            style={{
              display: 'flex',
              justifyContent: 'space-between',
              alignItems: 'center',
              marginTop: 8,
            }}
          >
            <div style={{ fontSize: 11, color: 'var(--text-mute)' }}>{MAX_LEN - draft.length} left</div>
            <button
              type="button"
              className="btn btn-primary"
              style={{ padding: '6px 14px' }}
              onClick={handlePost}
            >
              Post
            </button>
          </div>
        )}
      </div>
    </div>
  );
}
