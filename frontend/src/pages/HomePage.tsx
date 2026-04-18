import { useState } from 'react';
import type { ActivityItem, NavFn } from '../types';
import { QT_DATA } from '../data';
import { posterHatch } from '../utils';
import { Avatar } from '../components/Avatar';

interface Props {
  onNav: NavFn;
}

export function HomePage({ onNav }: Props) {
  const [feedTab, setFeedTab] = useState<'following' | 'global'>('following');
  const [draft, setDraft] = useState('');

  return (
    <div className="container" style={{ paddingTop: 32, paddingBottom: 80 }}>
      <div style={{ display: 'grid', gridTemplateColumns: '1fr 320px', gap: 32, alignItems: 'start' }}>
        <div>
          <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', marginBottom: 16 }}>
            <h1 style={{ fontSize: 22, fontWeight: 600, margin: 0, letterSpacing: '-0.02em' }}>Activity</h1>
            <div
              style={{
                display: 'flex',
                background: 'var(--bg-card)',
                padding: 3,
                borderRadius: 8,
                border: '1px solid var(--border-soft)',
              }}
            >
              {(['following', 'global'] as const).map((t) => (
                <button
                  key={t}
                  onClick={() => setFeedTab(t)}
                  style={{
                    padding: '6px 14px',
                    fontSize: 12,
                    fontWeight: 500,
                    borderRadius: 5,
                    textTransform: 'capitalize',
                    color: feedTab === t ? 'var(--text)' : 'var(--text-dim)',
                    background: feedTab === t ? 'var(--bg-hover)' : 'transparent',
                  }}
                >
                  {t}
                </button>
              ))}
            </div>
          </div>

          <div
            className="card"
            style={{ padding: 14, marginBottom: 20, display: 'flex', gap: 12, alignItems: 'flex-start' }}
          >
            <Avatar name={QT_DATA.user.avatar} hue={28} size={36} />
            <div style={{ flex: 1 }}>
              <textarea
                value={draft}
                onChange={(e) => setDraft(e.target.value)}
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
                  <div style={{ fontSize: 11, color: 'var(--text-mute)' }}>{280 - draft.length} left</div>
                  <button className="btn btn-primary" style={{ padding: '6px 14px' }}>
                    Post
                  </button>
                </div>
              )}
            </div>
          </div>

          <div style={{ display: 'flex', flexDirection: 'column', gap: 10 }}>
            {QT_DATA.activity.map((a) => (
              <ActivityCard key={a.id} activity={a} onNav={onNav} />
            ))}
          </div>
        </div>

        <aside style={{ display: 'flex', flexDirection: 'column', gap: 28, position: 'sticky', top: 76 }}>
          <section>
            <div className="section-head">
              <h2>Airing soon</h2>
              <a
                href="#"
                className="more"
                onClick={(e) => {
                  e.preventDefault();
                  onNav('browse');
                }}
              >
                See all
              </a>
            </div>
            <div className="card" style={{ padding: 10, display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 8 }}>
              {QT_DATA.airing.map((a) => (
                <div key={a.id} style={{ position: 'relative', cursor: 'pointer' }} onClick={() => onNav('show')}>
                  <div
                    style={{
                      aspectRatio: '2/3',
                      borderRadius: 6,
                      overflow: 'hidden',
                      position: 'relative',
                      ...posterHatch(a.hue),
                    }}
                  >
                    <div
                      style={{
                        position: 'absolute',
                        bottom: 0,
                        left: 0,
                        right: 0,
                        padding: '16px 8px 6px',
                        background: 'rgba(0,0,0,0.6)',
                        color: '#fff',
                      }}
                    >
                      <div style={{ fontSize: 11, fontWeight: 600 }}>Ep {a.ep}</div>
                      <div style={{ fontSize: 10, opacity: 0.75, fontFamily: 'var(--font-mono)' }}>{a.time}</div>
                    </div>
                  </div>
                  <div
                    style={{
                      fontSize: 11,
                      color: 'var(--text-dim)',
                      marginTop: 6,
                      whiteSpace: 'nowrap',
                      overflow: 'hidden',
                      textOverflow: 'ellipsis',
                    }}
                  >
                    {a.title}
                  </div>
                </div>
              ))}
            </div>
          </section>

          <section>
            <div className="section-head">
              <h2>In progress</h2>
              <a
                href="#"
                className="more"
                onClick={(e) => {
                  e.preventDefault();
                  onNav('shows');
                }}
              >
                See all
              </a>
            </div>
            <div className="card" style={{ padding: 12, display: 'flex', flexDirection: 'column', gap: 10 }}>
              {QT_DATA.shows
                .filter((s) => s.status === 'watching')
                .slice(0, 4)
                .map((s) => (
                  <div
                    key={s.id}
                    onClick={() => onNav('show')}
                    style={{ display: 'flex', gap: 10, alignItems: 'center', cursor: 'pointer' }}
                  >
                    <div style={{ width: 36, height: 52, borderRadius: 4, flexShrink: 0, ...posterHatch(s.hue) }} />
                    <div style={{ flex: 1, minWidth: 0 }}>
                      <div
                        style={{
                          fontSize: 13,
                          fontWeight: 500,
                          whiteSpace: 'nowrap',
                          overflow: 'hidden',
                          textOverflow: 'ellipsis',
                        }}
                      >
                        {s.title}
                      </div>
                      <div style={{ display: 'flex', alignItems: 'center', gap: 6, marginTop: 6 }}>
                        <div
                          style={{
                            flex: 1,
                            height: 3,
                            background: 'var(--bg-hover)',
                            borderRadius: 2,
                            overflow: 'hidden',
                          }}
                        >
                          <div
                            style={{
                              width: `${(s.progress / s.total) * 100}%`,
                              height: '100%',
                              background: 'var(--accent)',
                            }}
                          />
                        </div>
                        <div style={{ fontSize: 10, fontFamily: 'var(--font-mono)', color: 'var(--text-mute)' }}>
                          {s.progress}/{s.total}
                        </div>
                      </div>
                    </div>
                    <button
                      title="Mark next episode"
                      style={{
                        width: 28,
                        height: 28,
                        borderRadius: 6,
                        border: '1px solid var(--border)',
                        display: 'inline-flex',
                        alignItems: 'center',
                        justifyContent: 'center',
                        color: 'var(--text-dim)',
                      }}
                    >
                      <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="3">
                        <path d="M5 12h14M13 5l7 7-7 7" />
                      </svg>
                    </button>
                  </div>
                ))}
            </div>
          </section>
        </aside>
      </div>
    </div>
  );
}

interface ActivityCardProps {
  activity: ActivityItem;
  onNav: NavFn;
}

function ActivityCard({ activity, onNav }: ActivityCardProps) {
  const [liked, setLiked] = useState(false);
  const show = QT_DATA.shows.find((s) => s.id === activity.showId);

  return (
    <div className="card" style={{ padding: 0, display: 'flex', gap: 0, overflow: 'hidden', minHeight: 100 }}>
      {show && (
        <div
          onClick={() => onNav('show')}
          style={{ width: 76, flexShrink: 0, cursor: 'pointer', ...posterHatch(show.hue) }}
        />
      )}

      <div
        style={{
          flex: 1,
          minWidth: 0,
          padding: '16px 20px',
          display: 'flex',
          flexDirection: 'column',
          justifyContent: 'center',
          gap: 8,
        }}
      >
        <button
          onClick={() => onNav('profile')}
          style={{
            padding: 0,
            fontSize: 14,
            fontWeight: 600,
            color: 'var(--accent)',
            textAlign: 'left',
            lineHeight: 1.2,
            alignSelf: 'flex-start',
          }}
        >
          {activity.user}
        </button>
        <div style={{ fontSize: 13, color: 'var(--text-dim)', lineHeight: 1.4 }}>
          <span>{activity.action} </span>
          <span
            onClick={() => onNav('show')}
            role="button"
            tabIndex={0}
            style={{ fontSize: 13, fontWeight: 500, color: 'var(--accent)', cursor: 'pointer' }}
          >
            {activity.target}
          </span>
          {activity.detail && <span> · {activity.detail}</span>}
        </div>

        {activity.review && (
          <p
            style={{
              margin: 0,
              fontSize: 12.5,
              lineHeight: 1.5,
              color: 'var(--text-dim)',
              textWrap: 'pretty',
              display: '-webkit-box',
              WebkitLineClamp: 2,
              WebkitBoxOrient: 'vertical',
              overflow: 'hidden',
            }}
          >
            {activity.review}
          </p>
        )}

        <div>
          <Avatar name={activity.avatar} hue={activity.avatarHue} size={24} onClick={() => onNav('profile')} />
        </div>
      </div>

      <div
        style={{
          padding: '16px 20px',
          display: 'flex',
          flexDirection: 'column',
          justifyContent: 'space-between',
          alignItems: 'flex-end',
          flexShrink: 0,
        }}
      >
        <span style={{ fontSize: 12, color: 'var(--text-mute)' }}>{activity.time} ago</span>
        <div style={{ display: 'flex', gap: 14 }}>
          <button style={{ color: 'var(--text-mute)', display: 'inline-flex' }} title="Reply">
            <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2">
              <path d="M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z" />
            </svg>
          </button>
          <button
            onClick={() => setLiked(!liked)}
            style={{ color: liked ? 'var(--accent)' : 'var(--text-mute)', display: 'inline-flex' }}
            title="Like"
          >
            <svg
              width="15"
              height="15"
              viewBox="0 0 24 24"
              fill={liked ? 'currentColor' : 'none'}
              stroke="currentColor"
              strokeWidth="2"
            >
              <path d="M20.84 4.61a5.5 5.5 0 0 0-7.78 0L12 5.67l-1.06-1.06a5.5 5.5 0 0 0-7.78 7.78l1.06 1.06L12 21.23l7.78-7.78 1.06-1.06a5.5 5.5 0 0 0 0-7.78z" />
            </svg>
          </button>
        </div>
      </div>
    </div>
  );
}
