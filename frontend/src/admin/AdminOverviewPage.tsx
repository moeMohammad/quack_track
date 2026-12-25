import { useState } from 'react';
import { useAdminStats } from './queryHooks';
import type { AdminPeriod, AdminStats } from './types';

const periods: Array<{ id: AdminPeriod; label: string }> = [
  { id: 'lifetime', label: 'Lifetime' },
  { id: '365d', label: '365d' },
  { id: '30d', label: '30d' },
  { id: '7d', label: '7d' },
];

export function AdminOverviewPage() {
  const [period, setPeriod] = useState<AdminPeriod>('lifetime');
  const stats = useAdminStats(period);

  return (
    <div className="admin-page">
      <div className="admin-page-head">
        <div>
          <p className="admin-kicker">Overview</p>
          <h1>Admin dashboard</h1>
        </div>
        <div className="admin-periods" aria-label="Stats period">
          {periods.map((item) => (
            <button
              key={item.id}
              type="button"
              className={period === item.id ? 'admin-period-active' : ''}
              onClick={() => setPeriod(item.id)}
            >
              {item.label}
            </button>
          ))}
        </div>
      </div>

      {stats.isLoading ? (
        <div className="admin-panel admin-empty">Loading dashboard stats...</div>
      ) : stats.isError || !stats.data ? (
        <div className="admin-panel admin-error">Could not load dashboard stats.</div>
      ) : (
        <OverviewStats stats={stats.data} />
      )}
    </div>
  );
}

function OverviewStats({ stats }: { stats: AdminStats }) {
  const countCards = [
    ['Users', stats.counts.users],
    ['Active users', stats.counts.activeUsers],
    ['Suspended users', stats.counts.suspendedUsers],
    ['Banned users', stats.counts.bannedUsers],
    ['Verified users', stats.counts.verifiedUsers],
    ['Posts', stats.counts.posts],
    ['Reviews', stats.counts.reviews],
    ['Comments', stats.counts.comments],
    ['Reports', stats.counts.reports],
    ['Library entries', stats.counts.libraryEntries],
    ['Favorites', stats.counts.favorites],
    ['Collections', stats.counts.collections],
    ['Active sessions', stats.counts.activeSessions],
    ['Announcements', stats.counts.announcements],
  ] as const;

  const moderationCards = [
    ['Open reports', stats.moderation.openReports],
    ['Actioned reports', stats.moderation.actionedReports],
    ['Dismissed reports', stats.moderation.dismissedReports],
    ['Warnings', stats.moderation.warnings],
    ['Suspensions', stats.moderation.suspensions],
    ['Bans', stats.moderation.bans],
    ['Unbans', stats.moderation.unbans],
    ['Past appeal cleanup', stats.moderation.bannedAccountsPastAppeal],
  ] as const;

  const mediaPanels = [
    ['Most reviewed shows', stats.mostReviewedShows],
    ['Most reviewed movies', stats.mostReviewedMovies],
    ['Most favorite show', stats.mostFavoritedShows],
    ['Most favorite movie', stats.mostFavoritedMovies],
    ['Most posted-about media', stats.mostPostedMedia],
  ] as const;

  return (
    <>
      <section className="admin-stat-grid" aria-label="Core stats">
        {countCards.map(([label, value]) => (
          <MetricCard key={label} label={label} value={value} />
        ))}
      </section>

      <section className="admin-section">
        <div className="admin-section-head">
          <h2>Moderation</h2>
        </div>
        <div className="admin-stat-grid admin-stat-grid-compact">
          {moderationCards.map(([label, value]) => (
            <MetricCard key={label} label={label} value={value} />
          ))}
        </div>
      </section>

      <div className="admin-two-col">
        {mediaPanels.map(([title, items]) => (
          <RankedPanel
            key={title}
            title={title}
            empty="No data"
            items={items}
            label={(item) => item.title}
            count={(item) => item.count}
          />
        ))}
        <RankedPanel
          title="Most active users"
          empty="No user activity"
          items={stats.mostActiveUsers}
          label={(item) => item.username}
          count={(item) => item.count}
        />
        <RankedPanel
          title="Highest-report targets"
          empty="No report targets"
          items={stats.highestReportTargets}
          label={(item) => `${item.targetType} · ${item.preview ?? item.targetId}`}
          count={(item) => item.reportCount}
        />
      </div>
    </>
  );
}

function MetricCard({ label, value }: { label: string; value: number }) {
  return (
    <div className="admin-metric">
      <span>{label}</span>
      <strong>{formatNumber(value)}</strong>
    </div>
  );
}

function RankedPanel<T>({
  title,
  empty,
  items,
  label,
  count,
}: {
  title: string;
  empty: string;
  items: T[];
  label: (item: T) => string;
  count: (item: T) => number;
}) {
  return (
    <section className="admin-panel">
      <h2>{title}</h2>
      {items.length === 0 ? (
        <div className="admin-empty-list">{empty}</div>
      ) : (
        <ol className="admin-ranked-list">
          {items.map((item, index) => (
            <li key={index}>
              <span>{label(item)}</span>
              <strong>{formatNumber(count(item))}</strong>
            </li>
          ))}
        </ol>
      )}
    </section>
  );
}

function formatNumber(value: number) {
  return new Intl.NumberFormat().format(value);
}
