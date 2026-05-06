import { useState } from 'react';
import type { FormEvent } from 'react';
import { Link } from 'react-router-dom';
import { useActionReportGroup, useAdminReportGroups } from './queryHooks';
import type { AdminReportAction, AdminReportGroup, AdminReportTargetType } from './types';

const actions: Array<{ id: AdminReportAction; label: string }> = [
  { id: 'dismiss', label: 'Dismiss' },
  { id: 'mark_reviewed', label: 'Mark reviewed' },
  { id: 'delete_content', label: 'Delete content' },
  { id: 'warn_user', label: 'Warn user' },
  { id: 'suspend_user', label: 'Suspend user' },
  { id: 'ban_user', label: 'Ban user' },
];

export function AdminReportsPage() {
  const [status, setStatus] = useState('open');
  const [targetType, setTargetType] = useState<AdminReportTargetType | ''>('');
  const groups = useAdminReportGroups({ status, targetType, page: 0, size: 20 });

  return (
    <div className="admin-page">
      <div className="admin-page-head">
        <div>
          <p className="admin-kicker">Moderation queue</p>
          <h1>Reports</h1>
        </div>
      </div>

      <div className="admin-toolbar">
        <label>
          <span>Status</span>
          <select value={status} onChange={(event) => setStatus(event.currentTarget.value)}>
            <option value="open">Open</option>
            <option value="reviewed">Reviewed</option>
            <option value="dismissed">Dismissed</option>
            <option value="actioned">Actioned</option>
            <option value="">All</option>
          </select>
        </label>
        <label>
          <span>Target</span>
          <select
            value={targetType}
            onChange={(event) => setTargetType(event.currentTarget.value as AdminReportTargetType | '')}
          >
            <option value="">All targets</option>
            <option value="post">Posts</option>
            <option value="review">Reviews</option>
            <option value="comment">Comments</option>
            <option value="user">Users</option>
          </select>
        </label>
      </div>

      {groups.isLoading ? (
        <div className="admin-panel admin-empty">Loading reports...</div>
      ) : groups.isError || !groups.data ? (
        <div className="admin-panel admin-error">Could not load report queue.</div>
      ) : groups.data.content.length === 0 ? (
        <div className="admin-panel admin-empty">No report groups match these filters.</div>
      ) : (
        <div className="admin-report-list">
          {groups.data.content.map((group) => (
            <ReportGroupCard key={`${group.targetType}-${group.targetId}`} group={group} />
          ))}
        </div>
      )}
    </div>
  );
}

function ReportGroupCard({ group }: { group: AdminReportGroup }) {
  const [action, setAction] = useState<AdminReportAction>('dismiss');
  const [reason, setReason] = useState('');
  const [suspendedUntil, setSuspendedUntil] = useState('');
  const mutation = useActionReportGroup();
  const requiresSuspension = action === 'suspend_user';

  const submit = (event: FormEvent) => {
    event.preventDefault();
    mutation.mutate({
      targetType: group.targetType,
      targetId: group.targetId,
      action,
      reason,
      suspendedUntil: requiresSuspension && suspendedUntil ? new Date(suspendedUntil).toISOString() : null,
    });
  };

  return (
    <section className="admin-panel admin-report-card">
      <div className="admin-report-head">
        <div>
          <h2>{group.targetType} report</h2>
          <p>{group.reportCount} open reporter{group.reportCount === 1 ? '' : 's'} · newest {formatDate(group.latestReportedAt)}</p>
        </div>
        <span className="admin-status-pill">{group.status}</span>
      </div>

      <ReportTargetPreview group={group} />

      {group.reports.length > 0 && (
        <details className="admin-report-details">
          <summary>Reporter reasons</summary>
          <ul>
            {group.reports.map((report) => (
              <li key={report.id}>
                <strong>{report.reporter?.username ?? 'Reporter'}</strong>
                <span>{report.reason}</span>
              </li>
            ))}
          </ul>
        </details>
      )}

      <form className="admin-action-row" onSubmit={submit}>
        <label>
          <span>Action</span>
          <select value={action} onChange={(event) => setAction(event.currentTarget.value as AdminReportAction)}>
            {actions.map((item) => (
              <option key={item.id} value={item.id}>{item.label}</option>
            ))}
          </select>
        </label>
        {requiresSuspension && (
          <label>
            <span>Until</span>
            <input type="datetime-local" value={suspendedUntil} onChange={(event) => setSuspendedUntil(event.currentTarget.value)} />
          </label>
        )}
        <label className="admin-grow">
          <span>Reason</span>
          <input value={reason} onChange={(event) => setReason(event.currentTarget.value)} placeholder="Required reason" />
        </label>
        <button className="btn btn-primary" type="submit" disabled={mutation.isPending || !reason.trim()}>
          Apply
        </button>
      </form>
      {mutation.isError && <div className="admin-error-text">{mutation.error.message}</div>}
    </section>
  );
}

function ReportTargetPreview({ group }: { group: AdminReportGroup }) {
  const target = group.target;
  if (!target) {
    return <p className="admin-report-preview">{group.targetPreview ?? group.targetId}</p>;
  }

  const targetLabel = target.targetType === 'user' ? 'user' : target.targetType;
  const meta = [
    target.author?.username ? `@${target.author.username}` : null,
    target.media?.title ?? null,
    target.status,
    target.createdAt ? formatDate(target.createdAt) : null,
  ].filter(Boolean);

  return (
    <div className="admin-report-target">
      <div className="admin-report-target-head">
        <div>
          <h3>{target.title}</h3>
          {meta.length > 0 && <p>{meta.join(' · ')}</p>}
        </div>
        {target.url && (
          <Link className="btn btn-ghost admin-target-link" to={target.url}>
            Open {targetLabel}
          </Link>
        )}
      </div>
      {target.body ? (
        <p className="admin-report-target-body">{target.body}</p>
      ) : (
        <p className="admin-report-target-body admin-report-target-muted">No text body for this target.</p>
      )}
    </div>
  );
}

function formatDate(value: string | null | undefined) {
  if (!value) return 'unknown';
  return new Date(value).toLocaleString();
}
