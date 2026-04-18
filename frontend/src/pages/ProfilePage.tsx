import { useState } from 'react';
import type { NavFn } from '../types';
import { QT_DATA, QT_SHOW_DETAIL } from '../data';
import { posterHatch } from '../utils';
import { Poster } from '../components/Poster';
import { Avatar } from '../components/Avatar';

type ProfileTab = 'overview' | 'shows' | 'movies' | 'stats' | 'social' | 'reviews';

interface Props {
  onNav: NavFn;
}

export function ProfilePage({ onNav }: Props) {
  const [tab, setTab] = useState<ProfileTab>('overview');
  const u = QT_DATA.user;

  const tabs: ProfileTab[] = ['overview', 'shows', 'movies', 'stats', 'social', 'reviews'];

  return (
    <div>
      <div
        style={{
          height: 220,
          position: 'relative',
          background: 'var(--bg-elev)',
          borderBottom: '1px solid var(--border-soft)',
          overflow: 'hidden',
        }}
      >
        <div
          style={{
            position: 'absolute',
            top: 16,
            right: 24,
            fontFamily: 'var(--font-mono)',
            fontSize: 10,
            color: 'var(--text-mute)',
            letterSpacing: '0.08em',
          }}
        >
          BANNER
        </div>
      </div>

      <div className="container" style={{ marginTop: -72, position: 'relative', zIndex: 10 }}>
        <div style={{ display: 'flex', alignItems: 'flex-end', gap: 24, marginBottom: 32 }}>
          <div
            style={{
              width: 132,
              height: 132,
              borderRadius: '50%',
              border: '4px solid var(--bg)',
              background: 'var(--bg-elev)',
              overflow: 'hidden',
              flexShrink: 0,
            }}
          >
            <div
              style={{
                width: '100%',
                height: '100%',
                background: 'oklch(55% 0.08 28)',
                display: 'flex',
                alignItems: 'center',
                justifyContent: 'center',
                fontSize: 48,
                fontWeight: 600,
                color: '#fff',
              }}
            >
              {u.avatar}
            </div>
          </div>
          <div style={{ flex: 1, paddingBottom: 8 }}>
            <h1 style={{ margin: 0, fontSize: 30, fontWeight: 700, letterSpacing: '-0.02em' }}>{u.name}</h1>
            <p style={{ margin: '4px 0 10px', color: 'var(--text-dim)', fontSize: 14, maxWidth: 520, textWrap: 'pretty' }}>
              {u.bio}
            </p>
            <div style={{ display: 'flex', gap: 14, fontSize: 12, color: 'var(--text-mute)' }}>
              <span>{u.joined}</span>
              <span>·</span>
              <span>
                <strong style={{ color: 'var(--text)' }}>312</strong> following
              </span>
              <span>
                <strong style={{ color: 'var(--text)' }}>1,284</strong> followers
              </span>
            </div>
          </div>
          <div style={{ display: 'flex', gap: 8, paddingBottom: 8 }}>
            <button className="btn">Message</button>
            <button className="btn btn-primary">Follow</button>
          </div>
        </div>

        <div className="card" style={{ display: 'grid', gridTemplateColumns: 'repeat(6, 1fr)', marginBottom: 32 }}>
          {(
            [
              { label: 'Total Shows', val: u.stats.watching + u.stats.completed + u.stats.planning, mono: false, accent: false },
              { label: 'Days Watched', val: u.stats.daysWatched.toFixed(1), mono: true, accent: false },
              { label: 'Episodes', val: u.stats.episodes.toLocaleString(), mono: true, accent: false },
              { label: 'Mean Score', val: u.stats.meanScore.toFixed(1), mono: true, accent: true },
              { label: 'Completed', val: u.stats.completed, mono: false, accent: false },
              { label: 'Watching', val: u.stats.watching, mono: false, accent: false },
            ] as { label: string; val: string | number; mono: boolean; accent: boolean }[]
          ).map((s, i) => (
            <div key={i} style={{ padding: '18px 20px', borderLeft: i === 0 ? 'none' : '1px solid var(--border-soft)' }}>
              <div
                style={{
                  fontSize: 10,
                  color: 'var(--text-mute)',
                  textTransform: 'uppercase',
                  letterSpacing: '0.08em',
                  marginBottom: 6,
                }}
              >
                {s.label}
              </div>
              <div
                style={{
                  fontSize: 22,
                  fontWeight: 600,
                  fontFamily: s.mono ? 'var(--font-mono)' : 'inherit',
                  color: s.accent ? 'var(--accent)' : 'var(--text)',
                  letterSpacing: '-0.02em',
                }}
              >
                {s.val}
              </div>
            </div>
          ))}
        </div>

        <div style={{ display: 'flex', gap: 4, borderBottom: '1px solid var(--border-soft)', marginBottom: 28 }}>
          {tabs.map((t) => (
            <button
              key={t}
              onClick={() => setTab(t)}
              style={{
                padding: '10px 18px',
                fontSize: 13,
                fontWeight: 500,
                textTransform: 'capitalize',
                color: tab === t ? 'var(--text)' : 'var(--text-dim)',
                borderBottom: `2px solid ${tab === t ? 'var(--accent)' : 'transparent'}`,
                marginBottom: -1,
              }}
            >
              {t}
            </button>
          ))}
        </div>

        {tab === 'overview' && <OverviewTab onNav={onNav} />}
        {tab === 'shows' && <ShowListTab onNav={onNav} />}
        {tab === 'movies' && <ShowListTab onNav={onNav} moviesOnly />}
        {tab === 'stats' && <StatsTab />}
        {tab === 'social' && <SocialTab />}
        {tab === 'reviews' && <ReviewsTab />}
      </div>
    </div>
  );
}

function OverviewTab({ onNav }: { onNav: NavFn }) {
  const fav = QT_DATA.shows.filter((s) => s.score >= 8.5).slice(0, 6);
  const recent = QT_DATA.shows.filter((s) => s.status === 'watching').slice(0, 6);
  return (
    <div style={{ display: 'grid', gridTemplateColumns: '2fr 1fr', gap: 32, paddingBottom: 80 }}>
      <div style={{ display: 'flex', flexDirection: 'column', gap: 32 }}>
        <section>
          <div className="section-head">
            <h2>Favorites</h2>
            <a href="#" className="more" onClick={(e) => e.preventDefault()}>
              See all
            </a>
          </div>
          <div style={{ display: 'grid', gridTemplateColumns: 'repeat(6, 1fr)', gap: 14 }}>
            {fav.map((s) => (
              <Poster key={s.id} show={s} onClick={() => onNav('show')} showTitle />
            ))}
          </div>
        </section>
        <section>
          <div className="section-head">
            <h2>Currently watching</h2>
            <a
              href="#"
              className="more"
              onClick={(e) => {
                e.preventDefault();
                onNav('shows');
              }}
            >
              See list
            </a>
          </div>
          <div style={{ display: 'grid', gridTemplateColumns: 'repeat(6, 1fr)', gap: 14 }}>
            {recent.map((s) => (
              <Poster key={s.id} show={s} onClick={() => onNav('show')} showTitle />
            ))}
          </div>
        </section>
        <section>
          <div className="section-head">
            <h2>Activity</h2>
          </div>
          <HeatmapChart />
        </section>
      </div>

      <aside style={{ display: 'flex', flexDirection: 'column', gap: 28 }}>
        <section>
          <div className="section-head">
            <h2>Genre breakdown</h2>
          </div>
          <div className="card" style={{ padding: 20 }}>
            <GenreChart />
          </div>
        </section>
        <section>
          <div className="section-head">
            <h2>Score distribution</h2>
          </div>
          <div className="card" style={{ padding: 20 }}>
            <ScoreChart />
          </div>
        </section>
      </aside>
    </div>
  );
}

function HeatmapChart() {
  const days: number[] = [];
  for (let i = 0; i < 17 * 7; i++) {
    const v = Math.random();
    let level = 0;
    if (v > 0.85) level = 4;
    else if (v > 0.7) level = 3;
    else if (v > 0.5) level = 2;
    else if (v > 0.3) level = 1;
    days.push(level);
  }
  const colorFor = (lvl: number) => {
    if (lvl === 0) return 'var(--bg-hover)';
    return `oklch(${45 + lvl * 8}% ${0.05 + lvl * 0.04} 60)`;
  };
  return (
    <div className="card" style={{ padding: 20 }}>
      <div style={{ display: 'flex', gap: 3 }}>
        {Array.from({ length: 17 }, (_, w) => (
          <div key={w} style={{ display: 'flex', flexDirection: 'column', gap: 3 }}>
            {Array.from({ length: 7 }, (_, d) => {
              const lvl = days[w * 7 + d];
              return (
                <div
                  key={d}
                  title={`${lvl} episodes`}
                  style={{ width: 14, height: 14, borderRadius: 3, background: colorFor(lvl) }}
                />
              );
            })}
          </div>
        ))}
      </div>
      <div
        style={{
          display: 'flex',
          justifyContent: 'space-between',
          alignItems: 'center',
          marginTop: 14,
          fontSize: 11,
          color: 'var(--text-mute)',
        }}
      >
        <span>4 months ago</span>
        <div style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
          <span>Less</span>
          {[0, 1, 2, 3, 4].map((l) => (
            <div key={l} style={{ width: 11, height: 11, borderRadius: 3, background: colorFor(l) }} />
          ))}
          <span>More</span>
        </div>
        <span>Today</span>
      </div>
    </div>
  );
}

function GenreChart() {
  const genres = [
    { name: 'Drama', pct: 42, count: 78 },
    { name: 'Mystery', pct: 24, count: 45 },
    { name: 'Sci-Fi', pct: 18, count: 34 },
    { name: 'Comedy', pct: 14, count: 26 },
    { name: 'Historical', pct: 12, count: 22 },
    { name: 'Thriller', pct: 11, count: 21 },
    { name: 'Crime', pct: 9, count: 17 },
    { name: 'Documentary', pct: 6, count: 11 },
  ];
  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 10 }}>
      {genres.map((g, i) => (
        <div key={g.name}>
          <div style={{ display: 'flex', justifyContent: 'space-between', fontSize: 12, marginBottom: 4 }}>
            <span>{g.name}</span>
            <span style={{ fontFamily: 'var(--font-mono)', color: 'var(--text-dim)' }}>{g.count}</span>
          </div>
          <div style={{ height: 6, background: 'var(--bg-hover)', borderRadius: 3, overflow: 'hidden' }}>
            <div
              style={{
                width: `${g.pct * 2}%`,
                height: '100%',
                background: `oklch(${60 + i * 3}% 0.12 ${40 + i * 30})`,
                borderRadius: 3,
              }}
            />
          </div>
        </div>
      ))}
    </div>
  );
}

function ScoreChart() {
  const bars = [2, 1, 0, 2, 5, 12, 24, 38, 62, 38];
  const max = Math.max(...bars);
  return (
    <div>
      <div style={{ display: 'flex', alignItems: 'flex-end', gap: 6, height: 120 }}>
        {bars.map((v, i) => (
          <div key={i} style={{ flex: 1, display: 'flex', flexDirection: 'column', alignItems: 'center', gap: 6 }}>
            <div
              style={{
                width: '100%',
                height: `${(v / max) * 100}%`,
                background: i >= 7 ? 'var(--accent)' : `oklch(55% 0.04 ${200 + i * 5})`,
                borderRadius: '3px 3px 0 0',
                minHeight: 4,
              }}
            />
          </div>
        ))}
      </div>
      <div style={{ display: 'flex', gap: 6, marginTop: 6 }}>
        {bars.map((_, i) => (
          <div
            key={i}
            style={{
              flex: 1,
              textAlign: 'center',
              fontSize: 10,
              color: 'var(--text-mute)',
              fontFamily: 'var(--font-mono)',
            }}
          >
            {i + 1}
          </div>
        ))}
      </div>
    </div>
  );
}

export function ShowListTab({ onNav, moviesOnly = false }: { onNav: NavFn; moviesOnly?: boolean }) {
  const [filter, setFilter] = useState<'all' | 'watching' | 'completed' | 'planning' | 'paused' | 'dropped'>('all');
  const [view, setView] = useState<'grid' | 'list'>('grid');

  let shows = QT_DATA.shows;
  shows = moviesOnly ? shows.filter((s) => s.type === 'Movie') : shows.filter((s) => s.type === 'TV');

  const filtered = filter === 'all' ? shows : shows.filter((s) => s.status === filter);

  const statuses = [
    { id: 'all' as const, label: 'All' },
    { id: 'watching' as const, label: 'Watching' },
    { id: 'completed' as const, label: 'Completed' },
    { id: 'planning' as const, label: 'Planning' },
    { id: 'paused' as const, label: 'Paused' },
    { id: 'dropped' as const, label: 'Dropped' },
  ];

  const grouped: Record<string, typeof QT_DATA.shows> = {};
  filtered.forEach((s) => {
    (grouped[s.status] = grouped[s.status] || []).push(s);
  });
  const groupOrder = ['watching', 'completed', 'planning', 'paused', 'dropped'] as const;

  return (
    <div style={{ display: 'grid', gridTemplateColumns: '220px 1fr', gap: 28, paddingBottom: 80 }}>
      <aside>
        <div style={{ position: 'sticky', top: 76, display: 'flex', flexDirection: 'column', gap: 18 }}>
          <div>
            <div
              style={{
                fontSize: 10,
                textTransform: 'uppercase',
                letterSpacing: '0.08em',
                color: 'var(--text-mute)',
                marginBottom: 10,
              }}
            >
              Lists
            </div>
            <div style={{ display: 'flex', flexDirection: 'column', gap: 2 }}>
              {statuses.map((s) => {
                const count = s.id === 'all' ? shows.length : shows.filter((x) => x.status === s.id).length;
                return (
                  <button
                    key={s.id}
                    onClick={() => setFilter(s.id)}
                    style={{
                      display: 'flex',
                      justifyContent: 'space-between',
                      alignItems: 'center',
                      padding: '8px 12px',
                      borderRadius: 6,
                      fontSize: 13,
                      background: filter === s.id ? 'var(--bg-hover)' : 'transparent',
                      color: filter === s.id ? 'var(--text)' : 'var(--text-dim)',
                    }}
                  >
                    <span style={{ display: 'inline-flex', alignItems: 'center', gap: 8 }}>
                      {s.id !== 'all' && (
                        <span
                          className={`status-dot status-${s.id}`}
                          style={{ width: 6, height: 6, border: 'none', position: 'static' }}
                        />
                      )}
                      {s.label}
                    </span>
                    <span style={{ fontSize: 11, fontFamily: 'var(--font-mono)', color: 'var(--text-mute)' }}>
                      {count}
                    </span>
                  </button>
                );
              })}
            </div>
          </div>
          <div>
            <div
              style={{
                fontSize: 10,
                textTransform: 'uppercase',
                letterSpacing: '0.08em',
                color: 'var(--text-mute)',
                marginBottom: 10,
              }}
            >
              Filters
            </div>
            {['Genre', 'Year', 'Format', 'Country'].map((f) => (
              <button
                key={f}
                style={{
                  display: 'flex',
                  justifyContent: 'space-between',
                  alignItems: 'center',
                  width: '100%',
                  padding: '8px 12px',
                  background: 'var(--bg-card)',
                  border: '1px solid var(--border-soft)',
                  borderRadius: 6,
                  fontSize: 12,
                  color: 'var(--text-dim)',
                  marginBottom: 6,
                }}
              >
                <span>{f}</span>
                <svg width="10" height="10" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2">
                  <path d="m6 9 6 6 6-6" />
                </svg>
              </button>
            ))}
          </div>
        </div>
      </aside>

      <div>
        <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', marginBottom: 18 }}>
          <div style={{ fontSize: 12, color: 'var(--text-dim)' }}>
            <span style={{ color: 'var(--text)', fontWeight: 600 }}>{filtered.length}</span>{' '}
            {moviesOnly ? 'movies' : 'shows'}
          </div>
          <div style={{ display: 'flex', gap: 8 }}>
            <button className="btn" style={{ padding: '6px 12px', fontSize: 12 }}>
              Sort: Score ↓
            </button>
            <div
              style={{
                display: 'flex',
                background: 'var(--bg-card)',
                borderRadius: 6,
                padding: 2,
                border: '1px solid var(--border-soft)',
              }}
            >
              {(['grid', 'list'] as const).map((v) => (
                <button
                  key={v}
                  onClick={() => setView(v)}
                  style={{
                    padding: '5px 10px',
                    borderRadius: 4,
                    background: view === v ? 'var(--bg-hover)' : 'transparent',
                    color: view === v ? 'var(--text)' : 'var(--text-dim)',
                  }}
                >
                  {v === 'grid' ? (
                    <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2">
                      <rect x="3" y="3" width="7" height="7" />
                      <rect x="14" y="3" width="7" height="7" />
                      <rect x="3" y="14" width="7" height="7" />
                      <rect x="14" y="14" width="7" height="7" />
                    </svg>
                  ) : (
                    <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2">
                      <line x1="8" y1="6" x2="21" y2="6" />
                      <line x1="8" y1="12" x2="21" y2="12" />
                      <line x1="8" y1="18" x2="21" y2="18" />
                      <line x1="3" y1="6" x2="3.01" y2="6" />
                      <line x1="3" y1="12" x2="3.01" y2="12" />
                      <line x1="3" y1="18" x2="3.01" y2="18" />
                    </svg>
                  )}
                </button>
              ))}
            </div>
          </div>
        </div>

        {groupOrder.map((gk) => {
          if (!grouped[gk] || grouped[gk].length === 0) return null;
          return (
            <section key={gk} style={{ marginBottom: 36 }}>
              <h3
                style={{
                  fontSize: 13,
                  fontWeight: 500,
                  letterSpacing: '0.06em',
                  textTransform: 'uppercase',
                  color: 'var(--text-dim)',
                  margin: '0 0 14px',
                  display: 'flex',
                  alignItems: 'center',
                  gap: 8,
                }}
              >
                <span
                  className={`status-dot status-${gk}`}
                  style={{ width: 8, height: 8, border: 'none', position: 'static' }}
                />
                {gk}
                <span style={{ fontFamily: 'var(--font-mono)', color: 'var(--text-mute)', fontSize: 11 }}>
                  {grouped[gk].length}
                </span>
              </h3>
              {view === 'grid' ? (
                <div style={{ display: 'grid', gridTemplateColumns: 'repeat(6, 1fr)', gap: 14 }}>
                  {grouped[gk].map((s) => (
                    <Poster key={s.id} show={s} onClick={() => onNav('show')} showTitle />
                  ))}
                </div>
              ) : (
                <div className="card">
                  <table style={{ width: '100%', borderCollapse: 'collapse', fontSize: 13 }}>
                    <thead>
                      <tr style={{ borderBottom: '1px solid var(--border-soft)' }}>
                        {['Title', 'Score', 'Progress', 'Year'].map((h) => (
                          <th
                            key={h}
                            style={{
                              textAlign: 'left',
                              padding: '10px 14px',
                              fontSize: 11,
                              fontWeight: 500,
                              color: 'var(--text-mute)',
                              textTransform: 'uppercase',
                              letterSpacing: '0.08em',
                            }}
                          >
                            {h}
                          </th>
                        ))}
                      </tr>
                    </thead>
                    <tbody>
                      {grouped[gk].map((s) => (
                        <tr
                          key={s.id}
                          onClick={() => onNav('show')}
                          style={{ cursor: 'pointer', borderBottom: '1px solid var(--border-soft)' }}
                        >
                          <td style={{ padding: '10px 14px', display: 'flex', alignItems: 'center', gap: 10 }}>
                            <div style={{ width: 30, height: 44, borderRadius: 3, ...posterHatch(s.hue) }} />
                            <span style={{ fontWeight: 500 }}>{s.title}</span>
                          </td>
                          <td
                            style={{
                              padding: '10px 14px',
                              color: s.score > 0 ? 'var(--accent)' : 'var(--text-mute)',
                              fontFamily: 'var(--font-mono)',
                              fontWeight: 600,
                            }}
                          >
                            {s.score > 0 ? s.score.toFixed(1) : '—'}
                          </td>
                          <td style={{ padding: '10px 14px', fontFamily: 'var(--font-mono)', color: 'var(--text-dim)' }}>
                            {s.progress}/{s.total}
                          </td>
                          <td style={{ padding: '10px 14px', color: 'var(--text-dim)', fontFamily: 'var(--font-mono)' }}>
                            {s.year}
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
            </section>
          );
        })}
      </div>
    </div>
  );
}

function StatsTab() {
  return (
    <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 24, paddingBottom: 80 }}>
      <section>
        <div className="section-head">
          <h2>Genres watched</h2>
        </div>
        <div className="card" style={{ padding: 24 }}>
          <GenreChart />
        </div>
      </section>
      <section>
        <div className="section-head">
          <h2>Score distribution</h2>
        </div>
        <div className="card" style={{ padding: 24 }}>
          <ScoreChart />
        </div>
      </section>
      <section style={{ gridColumn: '1 / -1' }}>
        <div className="section-head">
          <h2>Watching activity</h2>
        </div>
        <HeatmapChart />
      </section>
    </div>
  );
}

function SocialTab() {
  return (
    <div style={{ paddingBottom: 80, color: 'var(--text-dim)', fontSize: 14 }}>
      Social feed (followers, friends' recent activity) lives here.
    </div>
  );
}

function ReviewsTab() {
  return (
    <div style={{ paddingBottom: 80, display: 'flex', flexDirection: 'column', gap: 14 }}>
      {QT_SHOW_DETAIL.reviews.map((r, i) => (
        <div key={i} className="card" style={{ padding: 18 }}>
          <div style={{ display: 'flex', alignItems: 'center', gap: 10, marginBottom: 10 }}>
            <Avatar name={r.avatar} hue={r.hue} size={32} />
            <div style={{ flex: 1 }}>
              <div style={{ fontSize: 13, fontWeight: 600 }}>{r.user}</div>
              <div style={{ fontSize: 11, color: 'var(--text-mute)' }}>{r.time}</div>
            </div>
            <div style={{ fontSize: 16, fontWeight: 600, color: 'var(--accent)', fontFamily: 'var(--font-mono)' }}>
              {r.score}/10
            </div>
          </div>
          <p style={{ margin: 0, fontSize: 13.5, lineHeight: 1.55, color: 'var(--text)' }}>{r.text}</p>
        </div>
      ))}
    </div>
  );
}
