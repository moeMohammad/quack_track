import { useRef, useState } from 'react';
import type { NavFn } from '../types';
import { Avatar } from '../components/Avatar';
import { MarkdownContent } from '../components/MarkdownContent';
import { MarkdownToolbar } from '../components/MarkdownToolbar';
import { useMe } from '../auth/queryHooks';

interface Props {
  onNav: NavFn;
}

type FeedTab = 'following' | 'global';

const MAX_LEN = 280;

export function HomePage({ onNav }: Props) {
  const me = useMe();
  const username = me.data?.username ?? '';
  const [feedTab, setFeedTab] = useState<FeedTab>('following');

  return (
    <div className="container" style={{ paddingTop: 32, paddingBottom: 80 }}>
      <div
        style={{
          display: 'grid',
          gridTemplateColumns: '1fr 320px',
          gap: 32,
          alignItems: 'start',
        }}
      >
        <div>
          <div
            style={{
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'space-between',
              marginBottom: 16,
            }}
          >
            <h1 style={{ fontSize: 22, fontWeight: 600, margin: 0, letterSpacing: '-0.02em' }}>
              Activity
            </h1>
            <div
              style={{
                display: 'flex',
                background: 'var(--bg-card)',
                padding: 3,
                borderRadius: 8,
                border: '1px solid var(--border-soft)',
              }}
            >
              {(['following', 'global'] as FeedTab[]).map((t) => (
                <button
                  key={t}
                  type="button"
                  onClick={() => setFeedTab(t)}
                  style={{
                    padding: '6px 14px',
                    fontSize: 12,
                    fontWeight: 500,
                    borderRadius: 5,
                    textTransform: 'capitalize',
                    color: feedTab === t ? 'var(--text)' : 'var(--text-dim)',
                    background: feedTab === t ? 'var(--bg-hover)' : 'transparent',
                    border: 'none',
                    cursor: 'pointer',
                    fontFamily: 'inherit',
                  }}
                >
                  {t}
                </button>
              ))}
            </div>
          </div>

          <div style={{ marginBottom: 20 }}>
            <StatusComposer username={username} />
          </div>

          <FeedEmptyState tab={feedTab} onNav={onNav} />
        </div>

        <aside
          style={{
            display: 'flex',
            flexDirection: 'column',
            gap: 28,
            position: 'sticky',
            top: 76,
          }}
        >
          <section>
            <div className="section-head">
              <h2>Airing soon</h2>
            </div>
            <div
              className="card"
              style={{
                padding: 20,
                textAlign: 'center',
                color: 'var(--text-dim)',
                fontSize: 12.5,
                lineHeight: 1.5,
              }}
            >
              Track shows to see upcoming episodes here.
            </div>
          </section>

          <section>
            <div className="section-head">
              <h2>In progress</h2>
            </div>
            <div
              className="card"
              style={{
                padding: 20,
                color: 'var(--text-dim)',
                fontSize: 12.5,
                lineHeight: 1.6,
                textAlign: 'center',
              }}
            >
              Nothing in progress yet.{' '}
              <button
                type="button"
                onClick={() => onNav('browse')}
                style={{
                  padding: 0,
                  background: 'transparent',
                  border: 'none',
                  color: 'var(--accent)',
                  fontSize: 'inherit',
                  fontFamily: 'inherit',
                  cursor: 'pointer',
                  fontWeight: 500,
                }}
              >
                Browse
              </button>{' '}
              the catalog to start watching.
            </div>
          </section>
        </aside>
      </div>
    </div>
  );
}

function FeedEmptyState({ tab, onNav }: { tab: FeedTab; onNav: NavFn }) {
  const title =
    tab === 'following' ? 'No activity from people you follow' : 'No activity yet';
  const body =
    tab === 'following'
      ? 'Follow people to see their progress and reviews here, or add shows to start your own activity.'
      : 'Add shows and movies to your list to start tracking progress. Activity from you and others will show up here.';

  return (
    <div className="card" style={{ padding: 40, textAlign: 'center' }}>
      <h2 style={{ margin: 0, fontSize: 18, fontWeight: 600, letterSpacing: '-0.02em' }}>
        {title}
      </h2>
      <p
        style={{
          margin: '10px auto 20px',
          color: 'var(--text-dim)',
          lineHeight: 1.6,
          fontSize: 13.5,
          maxWidth: 420,
        }}
      >
        {body}
      </p>
      <button className="btn btn-primary" onClick={() => onNav('browse')}>
        Browse catalog
      </button>
    </div>
  );
}

function StatusComposer({ username }: { username: string }) {
  const [draft, setDraft] = useState('');
  const textareaRef = useRef<HTMLTextAreaElement>(null);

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
          ref={textareaRef}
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
        <div
          style={{
            display: 'flex',
            justifyContent: 'space-between',
            alignItems: 'center',
            marginTop: 8,
            gap: 8,
          }}
        >
          <MarkdownToolbar
            textareaRef={textareaRef}
            value={draft}
            onChange={setDraft}
            maxLength={MAX_LEN}
          />
          {draft && (
            <div style={{ display: 'flex', alignItems: 'center', gap: 10 }}>
              <div style={{ fontSize: 11, color: 'var(--text-mute)' }}>
                {MAX_LEN - draft.length} left
              </div>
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
        {draft.trim() && (
          <div style={{ marginTop: 16 }}>
            <div
              style={{
                fontSize: 12,
                color: 'var(--text-dim)',
                marginBottom: 8,
                fontWeight: 500,
              }}
            >
              Preview:
            </div>
            <div
              style={{
                padding: 14,
                background: 'var(--bg-card)',
                border: '1px solid var(--border-soft)',
                borderRadius: 10,
              }}
            >
              <div
                style={{
                  display: 'flex',
                  alignItems: 'center',
                  gap: 10,
                  marginBottom: 10,
                }}
              >
                <Avatar name={username || '??'} hue={28} size={32} />
                <div
                  style={{
                    color: 'var(--accent)',
                    fontWeight: 600,
                    fontSize: 14,
                  }}
                >
                  {username || 'You'}
                </div>
              </div>
              <MarkdownContent content={draft} />
            </div>
          </div>
        )}
      </div>
    </div>
  );
}
