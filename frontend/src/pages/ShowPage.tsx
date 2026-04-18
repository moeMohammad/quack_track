import { useState } from 'react';
import type { NavFn } from '../types';
import { QT_SHOW_DETAIL } from '../data';
import { posterHatch } from '../utils';
import { Avatar } from '../components/Avatar';

interface Props {
  onNav?: NavFn;
}

export function ShowPage(_: Props) {
  const d = QT_SHOW_DETAIL;
  const [status, setStatus] = useState('watching');
  const [userScore, setUserScore] = useState(9);
  const [currentSeason, setCurrentSeason] = useState(1);
  const [episodes, setEpisodes] = useState<Record<string, boolean>>(() => {
    const out: Record<string, boolean> = {};
    d.seasonsData.forEach((s) => {
      s.episodes.forEach((e) => {
        out[`${s.n}-${e.n}`] = e.watched;
      });
    });
    return out;
  });

  const season = d.seasonsData.find((s) => s.n === currentSeason)!;
  const totalWatched = Object.values(episodes).filter(Boolean).length;
  const totalEps = d.episodes;

  const toggleEp = (sn: number, en: number) => {
    const key = `${sn}-${en}`;
    setEpisodes((prev) => ({ ...prev, [key]: !prev[key] }));
  };

  const quickFacts: [string, string | number][] = [
    ['Format', d.format],
    ['Episodes', d.episodes],
    ['Seasons', d.seasons],
    ['Duration', d.duration],
    ['Status', d.status],
    ['Network', d.network],
    ['Studio', d.studio],
    ['Rated', d.rated],
    ['Country', d.country],
  ];

  return (
    <div>
      <div
        style={{
          position: 'relative',
          height: 260,
          overflow: 'hidden',
          background: 'var(--bg-elev)',
          borderBottom: '1px solid var(--border-soft)',
        }}
      >
        <div
          style={{
            position: 'absolute',
            top: 12,
            right: 20,
            fontFamily: 'var(--font-mono)',
            fontSize: 10,
            color: 'var(--text-mute)',
            letterSpacing: '0.08em',
          }}
        >
          BACKDROP
        </div>
      </div>

      <div className="container" style={{ marginTop: -80, position: 'relative', zIndex: 10, paddingBottom: 80 }}>
        <div style={{ display: 'grid', gridTemplateColumns: '220px 1fr', gap: 32, alignItems: 'flex-start' }}>
          <div style={{ position: 'sticky', top: 76 }}>
            <div
              style={{
                aspectRatio: '2/3',
                borderRadius: 8,
                overflow: 'hidden',
                border: '1px solid var(--border-soft)',
                background: 'var(--bg-card)',
                position: 'relative',
              }}
            >
              <div
                style={{
                  position: 'absolute',
                  inset: 0,
                  display: 'flex',
                  alignItems: 'center',
                  justifyContent: 'center',
                  fontFamily: 'var(--font-mono)',
                  fontSize: 11,
                  color: 'var(--text-mute)',
                }}
              >
                poster
              </div>
            </div>

            <div style={{ marginTop: 16 }}>
              <div
                style={{
                  display: 'flex',
                  background: 'var(--bg-card)',
                  border: '1px solid var(--border)',
                  borderRadius: 8,
                  padding: 4,
                }}
              >
                <select
                  value={status}
                  onChange={(e) => setStatus(e.target.value)}
                  style={{
                    flex: 1,
                    background: 'transparent',
                    border: 'none',
                    outline: 'none',
                    color: 'var(--text)',
                    fontFamily: 'inherit',
                    fontSize: 13,
                    fontWeight: 500,
                    padding: '6px 10px',
                    cursor: 'pointer',
                  }}
                >
                  <option value="watching">Watching</option>
                  <option value="completed">Completed</option>
                  <option value="planning">Planning</option>
                  <option value="paused">Paused</option>
                  <option value="dropped">Dropped</option>
                </select>
              </div>

              <div style={{ display: 'flex', gap: 6, marginTop: 8 }}>
                <button className="btn" style={{ flex: 1, justifyContent: 'center' }}>
                  <svg width="12" height="12" viewBox="0 0 24 24" fill="currentColor">
                    <path d="M12 17.3l-6.2 3.7 1.7-7-5.5-4.8 7.2-.6L12 2l2.8 6.6 7.2.6-5.5 4.8 1.7 7z" />
                  </svg>
                  Favorite
                </button>
                <button className="btn" style={{ padding: '9px 10px' }}>
                  <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2">
                    <path d="M4 12v8a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-8M16 6l-4-4-4 4M12 2v13" />
                  </svg>
                </button>
              </div>
            </div>

            <div
              style={{
                marginTop: 20,
                paddingTop: 20,
                borderTop: '1px solid var(--border-soft)',
                display: 'flex',
                flexDirection: 'column',
                gap: 10,
                fontSize: 12,
              }}
            >
              {quickFacts.map(([k, v]) => (
                <div key={k} style={{ display: 'flex', justifyContent: 'space-between' }}>
                  <span style={{ color: 'var(--text-mute)' }}>{k}</span>
                  <span style={{ color: 'var(--text)', fontWeight: 500 }}>{v}</span>
                </div>
              ))}
              <div
                style={{
                  display: 'flex',
                  justifyContent: 'space-between',
                  paddingTop: 10,
                  borderTop: '1px solid var(--border-soft)',
                }}
              >
                <span style={{ color: 'var(--text-mute)' }}>Mean Score</span>
                <span style={{ color: 'var(--accent)', fontWeight: 600, fontFamily: 'var(--font-mono)' }}>
                  {d.score}%
                </span>
              </div>
              <div style={{ display: 'flex', justifyContent: 'space-between' }}>
                <span style={{ color: 'var(--text-mute)' }}>Popularity</span>
                <span style={{ fontFamily: 'var(--font-mono)' }}>#{d.popularity}</span>
              </div>
              <div style={{ display: 'flex', justifyContent: 'space-between' }}>
                <span style={{ color: 'var(--text-mute)' }}>Ranked</span>
                <span style={{ fontFamily: 'var(--font-mono)' }}>#{d.ranked}</span>
              </div>
            </div>
          </div>

          <div>
            <div style={{ marginBottom: 28 }}>
              <div style={{ display: 'flex', alignItems: 'center', gap: 10, marginBottom: 10 }}>
                <span className="pill pill-accent">{d.status}</span>
                <span style={{ fontSize: 12, color: 'var(--text-mute)', fontFamily: 'var(--font-mono)' }}>
                  {d.year} · {d.type}
                </span>
              </div>
              <h1
                style={{
                  margin: 0,
                  fontSize: 44,
                  fontWeight: 700,
                  letterSpacing: '-0.03em',
                  lineHeight: 1.05,
                  textWrap: 'balance',
                }}
              >
                {d.title}
              </h1>
              <div style={{ display: 'flex', gap: 8, marginTop: 16, flexWrap: 'wrap' }}>
                {d.genres.map((g) => (
                  <span key={g} className="pill">
                    {g}
                  </span>
                ))}
              </div>
            </div>

            <p
              style={{
                fontSize: 15,
                lineHeight: 1.65,
                color: 'var(--text)',
                opacity: 0.88,
                marginBottom: 32,
                maxWidth: 720,
                textWrap: 'pretty',
              }}
            >
              {d.synopsis}
            </p>

            <div className="card" style={{ padding: 20, marginBottom: 36 }}>
              <div
                style={{
                  display: 'flex',
                  alignItems: 'center',
                  justifyContent: 'space-between',
                  gap: 24,
                  flexWrap: 'wrap',
                }}
              >
                <div>
                  <div
                    style={{
                      fontSize: 11,
                      textTransform: 'uppercase',
                      letterSpacing: '0.08em',
                      color: 'var(--text-mute)',
                      marginBottom: 4,
                    }}
                  >
                    Your progress
                  </div>
                  <div
                    style={{
                      fontSize: 20,
                      fontWeight: 600,
                      fontFamily: 'var(--font-mono)',
                      letterSpacing: '-0.02em',
                    }}
                  >
                    {totalWatched} <span style={{ color: 'var(--text-mute)' }}>/ {totalEps}</span>
                  </div>
                  <div
                    style={{
                      width: 220,
                      height: 4,
                      background: 'var(--bg-hover)',
                      borderRadius: 2,
                      marginTop: 8,
                      overflow: 'hidden',
                    }}
                  >
                    <div
                      style={{
                        width: `${(totalWatched / totalEps) * 100}%`,
                        height: '100%',
                        background: 'var(--accent)',
                      }}
                    />
                  </div>
                </div>
                <div>
                  <div
                    style={{
                      fontSize: 11,
                      textTransform: 'uppercase',
                      letterSpacing: '0.08em',
                      color: 'var(--text-mute)',
                      marginBottom: 6,
                    }}
                  >
                    Your score
                  </div>
                  <StarInput value={userScore} onChange={setUserScore} />
                </div>
                <div>
                  <div
                    style={{
                      fontSize: 11,
                      textTransform: 'uppercase',
                      letterSpacing: '0.08em',
                      color: 'var(--text-mute)',
                      marginBottom: 6,
                    }}
                  >
                    Started
                  </div>
                  <div style={{ fontFamily: 'var(--font-mono)', fontSize: 14 }}>Sep 12, 2024</div>
                </div>
                <div>
                  <div
                    style={{
                      fontSize: 11,
                      textTransform: 'uppercase',
                      letterSpacing: '0.08em',
                      color: 'var(--text-mute)',
                      marginBottom: 6,
                    }}
                  >
                    Total rewatches
                  </div>
                  <div style={{ fontFamily: 'var(--font-mono)', fontSize: 14 }}>0</div>
                </div>
              </div>
            </div>

            <section style={{ marginBottom: 40 }}>
              <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', marginBottom: 14 }}>
                <h2 style={{ margin: 0, fontSize: 18, fontWeight: 600 }}>Episodes</h2>
                <div
                  style={{
                    display: 'flex',
                    gap: 4,
                    background: 'var(--bg-card)',
                    padding: 3,
                    borderRadius: 8,
                    border: '1px solid var(--border-soft)',
                  }}
                >
                  {d.seasonsData.map((s) => (
                    <button
                      key={s.n}
                      onClick={() => setCurrentSeason(s.n)}
                      style={{
                        padding: '6px 14px',
                        fontSize: 12,
                        fontWeight: 500,
                        borderRadius: 5,
                        color: currentSeason === s.n ? 'var(--text)' : 'var(--text-dim)',
                        background: currentSeason === s.n ? 'var(--bg-hover)' : 'transparent',
                      }}
                    >
                      Season {s.n}
                    </button>
                  ))}
                </div>
              </div>

              <div className="card" style={{ overflow: 'hidden' }}>
                {season.episodes.map((e, i) => {
                  const key = `${season.n}-${e.n}`;
                  const watched = episodes[key];
                  return (
                    <div
                      key={e.n}
                      onClick={() => toggleEp(season.n, e.n)}
                      style={{
                        display: 'flex',
                        alignItems: 'center',
                        gap: 14,
                        padding: '12px 16px',
                        borderBottom: i < season.episodes.length - 1 ? '1px solid var(--border-soft)' : 'none',
                        cursor: 'pointer',
                        opacity: watched ? 1 : 0.92,
                      }}
                    >
                      <div
                        style={{
                          width: 22,
                          height: 22,
                          borderRadius: 6,
                          border: `1.5px solid ${watched ? 'var(--accent)' : 'var(--border)'}`,
                          background: watched ? 'var(--accent)' : 'transparent',
                          display: 'inline-flex',
                          alignItems: 'center',
                          justifyContent: 'center',
                          flexShrink: 0,
                        }}
                      >
                        {watched && (
                          <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="#1a1409" strokeWidth="3">
                            <path d="m5 12 5 5L20 7" />
                          </svg>
                        )}
                      </div>
                      <div
                        style={{
                          fontFamily: 'var(--font-mono)',
                          fontSize: 12,
                          color: 'var(--text-mute)',
                          width: 36,
                        }}
                      >
                        {e.n.toString().padStart(2, '0')}
                      </div>
                      <div
                        style={{
                          width: 80,
                          height: 45,
                          borderRadius: 4,
                          ...posterHatch((d.hue + e.n * 8) % 360),
                          flexShrink: 0,
                        }}
                      />
                      <div style={{ flex: 1, minWidth: 0 }}>
                        <div
                          style={{
                            fontSize: 14,
                            fontWeight: 500,
                            color: watched ? 'var(--text)' : 'var(--text-dim)',
                          }}
                        >
                          {e.title}
                        </div>
                        <div
                          style={{
                            fontSize: 11,
                            color: 'var(--text-mute)',
                            marginTop: 2,
                            fontFamily: 'var(--font-mono)',
                          }}
                        >
                          {e.date} · {e.runtime} min
                        </div>
                      </div>
                      {e.rating > 0 ? (
                        <div
                          style={{
                            fontSize: 13,
                            fontWeight: 600,
                            color: 'var(--accent)',
                            fontFamily: 'var(--font-mono)',
                            minWidth: 36,
                            textAlign: 'right',
                          }}
                        >
                          {e.rating.toFixed(1)}
                        </div>
                      ) : (
                        <div
                          style={{
                            fontSize: 11,
                            color: 'var(--text-mute)',
                            fontFamily: 'var(--font-mono)',
                            minWidth: 36,
                            textAlign: 'right',
                          }}
                        >
                          —
                        </div>
                      )}
                    </div>
                  );
                })}
              </div>
            </section>

            <section style={{ marginBottom: 40 }}>
              <div className="section-head">
                <h2>Cast</h2>
              </div>
              <div style={{ display: 'grid', gridTemplateColumns: 'repeat(3, 1fr)', gap: 10 }}>
                {d.cast.map((c) => (
                  <div
                    key={c.name}
                    className="card"
                    style={{ padding: 10, display: 'flex', gap: 10, alignItems: 'center' }}
                  >
                    <Avatar name={c.name} hue={c.hue} size={42} />
                    <div style={{ flex: 1, minWidth: 0 }}>
                      <div style={{ fontSize: 13, fontWeight: 500 }}>{c.name}</div>
                      <div style={{ fontSize: 11, color: 'var(--text-dim)' }}>{c.role}</div>
                    </div>
                  </div>
                ))}
              </div>
            </section>

            <section style={{ marginBottom: 40 }}>
              <div className="section-head">
                <h2>Tags</h2>
              </div>
              <div style={{ display: 'flex', flexWrap: 'wrap', gap: 8 }}>
                {d.tags.map((t) => (
                  <span key={t} className="pill">
                    {t}
                  </span>
                ))}
              </div>
            </section>

            <section>
              <div className="section-head">
                <h2>Community reviews</h2>
                <a href="#" className="more">
                  All reviews
                </a>
              </div>
              <div style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
                {d.reviews.map((r, i) => (
                  <div key={i} className="card" style={{ padding: 18 }}>
                    <div style={{ display: 'flex', alignItems: 'center', gap: 10, marginBottom: 10 }}>
                      <Avatar name={r.avatar} hue={r.hue} size={32} />
                      <div style={{ flex: 1 }}>
                        <div style={{ fontSize: 13, fontWeight: 600 }}>{r.user}</div>
                        <div style={{ fontSize: 11, color: 'var(--text-mute)' }}>{r.time}</div>
                      </div>
                      <div
                        style={{
                          fontSize: 16,
                          fontWeight: 600,
                          color: 'var(--accent)',
                          fontFamily: 'var(--font-mono)',
                        }}
                      >
                        {r.score}/10
                      </div>
                    </div>
                    <p style={{ margin: 0, fontSize: 13.5, lineHeight: 1.55, textWrap: 'pretty' }}>{r.text}</p>
                    <div style={{ display: 'flex', gap: 16, marginTop: 12, fontSize: 12, color: 'var(--text-mute)' }}>
                      <button style={{ display: 'inline-flex', alignItems: 'center', gap: 6, color: 'inherit' }}>
                        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2">
                          <path d="M20.84 4.61a5.5 5.5 0 0 0-7.78 0L12 5.67l-1.06-1.06a5.5 5.5 0 0 0-7.78 7.78l1.06 1.06L12 21.23l7.78-7.78 1.06-1.06a5.5 5.5 0 0 0 0-7.78z" />
                        </svg>
                        {r.likes}
                      </button>
                      <button style={{ color: 'inherit' }}>Reply</button>
                    </div>
                  </div>
                ))}
              </div>
            </section>
          </div>
        </div>
      </div>
    </div>
  );
}

interface StarInputProps {
  value: number;
  onChange: (n: number) => void;
}

function StarInput({ value, onChange }: StarInputProps) {
  const [hover, setHover] = useState(0);
  return (
    <div style={{ display: 'flex', gap: 2 }}>
      {[1, 2, 3, 4, 5, 6, 7, 8, 9, 10].map((n) => (
        <button
          key={n}
          onMouseEnter={() => setHover(n)}
          onMouseLeave={() => setHover(0)}
          onClick={() => onChange(n)}
          style={{
            width: 18,
            height: 22,
            color: n <= (hover || value) ? 'var(--accent)' : 'var(--border)',
            padding: 0,
          }}
        >
          <svg width="14" height="14" viewBox="0 0 24 24" fill="currentColor">
            <path d="M12 17.3l-6.2 3.7 1.7-7-5.5-4.8 7.2-.6L12 2l2.8 6.6 7.2.6-5.5 4.8 1.7 7z" />
          </svg>
        </button>
      ))}
      <span
        style={{
          marginLeft: 8,
          fontSize: 14,
          fontFamily: 'var(--font-mono)',
          color: 'var(--accent)',
          fontWeight: 600,
        }}
      >
        {(hover || value).toFixed(0)}
      </span>
    </div>
  );
}
