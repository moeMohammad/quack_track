import { useMemo, useState } from 'react';
import type { NavFn } from '../types';
import { Skeleton } from '../components/Skeleton';
import { EmptyState } from '../components/EmptyState';
import type { LibraryEntryDetail } from '../library/api';
import { EMPTY_LIBRARY_ENTRIES, useUserLibrary } from '../library/queryHooks';
import { SectionTitleSkeleton } from '../library/PosterGrid';

export function StatsTabSkeleton() {
  return (
    <div className="profile-stats-layout" aria-label="Loading stats" aria-busy="true">
      {Array.from({ length: 3 }, (_, index) => (
        <section key={index} style={index === 2 ? { gridColumn: '1 / -1' } : undefined}>
          <SectionTitleSkeleton width={index === 2 ? 180 : 160} />
          <div className="card" style={{ padding: 24 }}>
            <div className="profile-skeleton-section">
              {Array.from({ length: index === 2 ? 5 : 6 }, (_, row) => (
                <Skeleton key={row} style={{ width: `${92 - row * 8}%`, height: index === 2 ? 18 : 13 }} />
              ))}
            </div>
          </div>
        </section>
      ))}
    </div>
  );
}

interface GenreSlice {
  name: string;
  count: number;
  pct: number;
}

function buildGenreBreakdown(entries: LibraryEntryDetail[]): GenreSlice[] {
  const counts = new Map<string, number>();
  for (const e of entries) {
    for (const g of e.genres) {
      counts.set(g, (counts.get(g) ?? 0) + 1);
    }
  }
  if (counts.size === 0) return [];
  const total = Array.from(counts.values()).reduce((a, b) => a + b, 0);
  return Array.from(counts.entries())
    .map(([name, count]) => ({ name, count, pct: (count / total) * 100 }))
    .sort((a, b) => b.count - a.count)
    .slice(0, 8);
}

function GenreBreakdownChart({ genres }: { genres: GenreSlice[] }) {
  const max = Math.max(1, ...genres.map((g) => g.pct));
  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 10 }}>
      {genres.map((g, i) => (
        <div key={g.name}>
          <div
            style={{
              display: 'flex',
              justifyContent: 'space-between',
              fontSize: 12,
              marginBottom: 4,
            }}
          >
            <span>{g.name}</span>
            <span style={{ fontFamily: 'var(--font-mono)', color: 'var(--text-dim)' }}>
              {g.count}
            </span>
          </div>
          <div
            style={{
              height: 6,
              background: 'var(--bg-hover)',
              borderRadius: 3,
              overflow: 'hidden',
            }}
          >
            <div
              style={{
                width: `${(g.pct / max) * 100}%`,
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

function buildScoreDistribution(entries: LibraryEntryDetail[]): number[] {
  const buckets = new Array(10).fill(0) as number[];
  for (const e of entries) {
    if (e.score == null) continue;
    const idx = Math.max(0, Math.min(9, Math.ceil(e.score) - 1));
    buckets[idx] = (buckets[idx] ?? 0) + 1;
  }
  return buckets;
}

function formatRatingCount(count: number) {
  return `${count} ${count === 1 ? 'rating' : 'ratings'}`;
}

function ScoreDistributionChart({ buckets }: { buckets: number[] }) {
  const [hoveredBucket, setHoveredBucket] = useState<number | null>(null);
  const max = Math.max(1, ...buckets);
  return (
    <div>
      <div style={{ display: 'flex', alignItems: 'flex-end', gap: 6, height: 120 }}>
        {buckets.map((v, i) => {
          const countLabel = formatRatingCount(v);
          const tooltipAlign =
            i === 0 ? { left: 0, transform: 'none' }
            : i === buckets.length - 1 ? { right: 0, transform: 'none' }
            : { left: '50%', transform: 'translateX(-50%)' };
          return (
          <div
            key={i}
            style={{
              position: 'relative',
              flex: 1,
              height: '100%',
              display: 'flex',
              flexDirection: 'column',
              alignItems: 'center',
              justifyContent: 'flex-end',
              gap: 6,
            }}
          >
            {v > 0 && hoveredBucket === i && (
              <div
                style={{
                  position: 'absolute',
                  top: 0,
                  ...tooltipAlign,
                  padding: '4px 8px',
                  borderRadius: 6,
                  background: 'var(--bg)',
                  border: '1px solid var(--border)',
                  color: 'var(--text)',
                  fontSize: 11,
                  lineHeight: 1.2,
                  fontFamily: 'var(--font-mono)',
                  whiteSpace: 'nowrap',
                  pointerEvents: 'none',
                  zIndex: 2,
                }}
              >
                {countLabel}
              </div>
            )}
            <div
              role="img"
              aria-label={`Score ${i + 1}: ${countLabel}`}
              tabIndex={v > 0 ? 0 : -1}
              onMouseEnter={() => setHoveredBucket(i)}
              onMouseLeave={() => setHoveredBucket(null)}
              onFocus={() => setHoveredBucket(i)}
              onBlur={() => setHoveredBucket(null)}
              style={{
                position: 'relative',
                width: '100%',
                height: `${(v / max) * 100}%`,
                background: i >= 7 ? 'var(--accent)' : `oklch(55% 0.04 ${200 + i * 5})`,
                borderRadius: '3px 3px 0 0',
                minHeight: v > 0 ? 4 : 0,
                outline: 'none',
              }}
            />
          </div>
          );
        })}
      </div>
      <div style={{ display: 'flex', gap: 6, marginTop: 6 }}>
        {buckets.map((_, i) => (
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

export function StatsTab({ onNav, username }: { onNav: NavFn; username: string | null }) {
  const query = useUserLibrary(username);
  const entries = query.data ?? EMPTY_LIBRARY_ENTRIES;

  const scoreDistribution = useMemo(() => buildScoreDistribution(entries), [entries]);
  const genreBreakdown = useMemo(() => buildGenreBreakdown(entries), [entries]);
  const heatmap = useMemo(() => buildActivityHeatmap(entries), [entries]);

  if (query.isLoading) {
    return <StatsTabSkeleton />;
  }

  if (entries.length === 0) {
    return <EmptyState label="No stats to show yet" onNav={onNav} />;
  }

  return (
    <div className="profile-stats-layout">
      <section>
        <div className="section-head"><h2>Genres watched</h2></div>
        <div className="card" style={{ padding: 24 }}>
          {genreBreakdown.length > 0 ? (
            <GenreBreakdownChart genres={genreBreakdown} />
          ) : (
            <EmptyPanel>No genre data yet.</EmptyPanel>
          )}
        </div>
      </section>
      <section>
        <div className="section-head"><h2>Score distribution</h2></div>
        <div className="card" style={{ padding: 24 }}>
          {scoreDistribution.some((v) => v > 0) ? (
            <ScoreDistributionChart buckets={scoreDistribution} />
          ) : (
            <EmptyPanel>Rate titles to see your score distribution.</EmptyPanel>
          )}
        </div>
      </section>
      <section style={{ gridColumn: '1 / -1' }}>
        <div className="section-head"><h2>Watching activity</h2></div>
        <ActivityHeatmap days={heatmap.days} endDate={heatmap.endDate} />
      </section>
    </div>
  );
}

function EmptyPanel({ children }: { children: React.ReactNode }) {
  return (
    <div style={{ color: 'var(--text-mute)', fontSize: 13, padding: '12px 0' }}>
      {children}
    </div>
  );
}

const HEATMAP_WEEKS = 17;
const HEATMAP_DAYS = HEATMAP_WEEKS * 7;

interface ActivityHeatmapData {
  days: number[];
  endDate: Date;
}

function startOfDay(d: Date): Date {
  return new Date(d.getFullYear(), d.getMonth(), d.getDate());
}

function buildActivityHeatmap(entries: LibraryEntryDetail[]): ActivityHeatmapData {
  const end = startOfDay(new Date());
  const start = new Date(end);
  start.setDate(start.getDate() - (HEATMAP_DAYS - 1));
  const days = new Array(HEATMAP_DAYS).fill(0) as number[];

  const bump = (iso: string | null) => {
    if (!iso) return;
    const date = new Date(iso);
    if (Number.isNaN(date.getTime())) return;
    const day = startOfDay(date);
    const diff = Math.floor((day.getTime() - start.getTime()) / 86_400_000);
    if (diff < 0 || diff >= HEATMAP_DAYS) return;
    days[diff] = (days[diff] ?? 0) + 1;
  };

  for (const e of entries) {
    bump(e.completedAt);
    if (e.startedAt && e.startedAt !== e.completedAt) {
      bump(e.startedAt);
    }
  }

  return { days, endDate: end };
}

function ActivityHeatmap({ days, endDate }: ActivityHeatmapData) {
  const max = Math.max(1, ...days);
  const level = (count: number) => {
    if (count <= 0) return 0;
    const ratio = count / max;
    if (ratio > 0.75) return 4;
    if (ratio > 0.5) return 3;
    if (ratio > 0.25) return 2;
    return 1;
  };
  const colorFor = (lvl: number) => {
    if (lvl === 0) return 'var(--bg-hover)';
    return `oklch(${45 + lvl * 8}% ${0.05 + lvl * 0.04} 60)`;
  };

  const start = new Date(endDate);
  start.setDate(start.getDate() - (HEATMAP_DAYS - 1));

  const formatDay = (offset: number) => {
    const d = new Date(start);
    d.setDate(d.getDate() + offset);
    return d.toLocaleDateString(undefined, { month: 'short', day: 'numeric' });
  };

  const startLabel = start.toLocaleDateString(undefined, { month: 'short', day: 'numeric' });
  const endLabel = endDate.toLocaleDateString(undefined, { month: 'short', day: 'numeric' });

  return (
    <div className="card" style={{ padding: 20 }}>
      <div style={{ display: 'flex', gap: 3 }}>
        {Array.from({ length: HEATMAP_WEEKS }, (_, w) => (
          <div key={w} style={{ display: 'flex', flexDirection: 'column', gap: 3 }}>
            {Array.from({ length: 7 }, (_, d) => {
              const idx = w * 7 + d;
              const count = days[idx] ?? 0;
              return (
                <div
                  key={d}
                  title={`${formatDay(idx)} · ${count} ${count === 1 ? 'event' : 'events'}`}
                  style={{
                    width: 14,
                    height: 14,
                    borderRadius: 3,
                    background: colorFor(level(count)),
                  }}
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
        <span>{startLabel}</span>
        <div style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
          <span>Less</span>
          {[0, 1, 2, 3, 4].map((l) => (
            <div
              key={l}
              style={{ width: 11, height: 11, borderRadius: 3, background: colorFor(l) }}
            />
          ))}
          <span>More</span>
        </div>
        <span>{endLabel}</span>
      </div>
    </div>
  );
}
