import { useState } from 'react';
import type { ReactNode } from 'react';
import { useAdminStats } from './queryHooks';
import type { AdminPeriod, AdminStats, AdminTopMedia, AdminTopReportTarget, AdminTopUser } from './types';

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
        <TopMediaPanel title="Most reviewed shows" items={stats.mostReviewedShows} />
        <TopMediaPanel title="Most reviewed movies" items={stats.mostReviewedMovies} />
        <TopMediaPanel title="Most favorite show" items={stats.mostFavoritedShows} />
        <TopMediaPanel title="Most favorite movie" items={stats.mostFavoritedMovies} />
        <TopMediaPanel title="Most posted-about media" items={stats.mostPostedMedia} />
        <TopUsersPanel title="Most active users" items={stats.mostActiveUsers} />
        <TopReportsPanel title="Highest-report targets" items={stats.highestReportTargets} />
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

function TopMediaPanel({ title, items }: { title: string; items: AdminTopMedia[] }) {
  return (
    <section className="admin-panel">
      <h2>{title}</h2>
      <RankedList
        empty="No data"
        items={items}
        render={(item) => (
          <>
            <span>{item.title}</span>
            <strong>{formatNumber(item.count)}</strong>
          </>
        )}
      />
    </section>
  );
}

function TopUsersPanel({ title, items }: { title: string; items: AdminTopUser[] }) {
  return (
    <section className="admin-panel">
      <h2>{title}</h2>
      <RankedList
        empty="No user activity"
        items={items}
        render={(item) => (
          <>
            <span>{item.username}</span>
            <strong>{formatNumber(item.count)}</strong>
          </>
        )}
      />
    </section>
  );
}

function TopReportsPanel({ title, items }: { title: string; items: AdminTopReportTarget[] }) {
  return (
    <section className="admin-panel">
      <h2>{title}</h2>
      <RankedList
        empty="No report targets"
        items={items}
        render={(item) => (
          <>
            <span>{item.targetType} · {item.preview ?? item.targetId}</span>
            <strong>{formatNumber(item.reportCount)}</strong>
          </>
        )}
      />
    </section>
  );
}

function RankedList<T>({
  items,
  empty,
  render,
}: {
  items: T[];
  empty: string;
  render: (item: T) => ReactNode;
}) {
  if (items.length === 0) {
    return <div className="admin-empty-list">{empty}</div>;
  }
  return (
    <ol className="admin-ranked-list">
      {items.map((item, index) => (
        <li key={index}>{render(item)}</li>
      ))}
    </ol>
  );
}

function formatNumber(value: number) {
  return new Intl.NumberFormat().format(value);
}
