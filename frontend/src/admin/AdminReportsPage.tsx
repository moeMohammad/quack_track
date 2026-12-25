import { useState } from 'react';
import type { FormEvent } from 'react';
import { Link } from 'react-router-dom';
import { Pager } from '../components/Pager';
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
  const [page, setPage] = useState(0);
  const groups = useAdminReportGroups({ status, targetType, page, size: 20 });

  // Handling the last group on a page can leave that page empty.
  if (page > 0 && groups.data?.content.length === 0) {
    setPage(page - 1);
  }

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
          <select value={status} onChange={(event) => { setStatus(event.currentTarget.value); setPage(0); }}>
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
            onChange={(event) => {
              setTargetType(event.currentTarget.value as AdminReportTargetType | '');
              setPage(0);
            }}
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
        <>
          <p className="admin-total">
            {groups.data.totalElements} reported {groups.data.totalElements === 1 ? 'target' : 'targets'}
          </p>
          <div className="admin-report-list">
            {groups.data.content.map((group) => (
              <ReportGroupCard
                key={`${group.targetType}-${group.targetId}`}
                group={group}
                openOnly={status === 'open'}
              />
            ))}
          </div>
          <div className="admin-pager">
            <Pager
              label="Report queue pages"
              page={page + 1}
              totalPages={groups.data.totalPages}
              onPageChange={(next) => setPage(next - 1)}
            />
          </div>
        </>
      )}
    </div>
  );
}

function ReportGroupCard({ group, openOnly }: { group: AdminReportGroup; openOnly: boolean }) {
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
      suspendedUntil: requiresSuspension ? new Date(suspendedUntil).toISOString() : null,
    });
  };

  return (
    <section className="admin-panel admin-report-card">
      <div className="admin-report-head">
        <div>
          <h2>{group.targetType} report</h2>
          <p>{group.reportCount} {openOnly ? 'open ' : ''}report{group.reportCount === 1 ? '' : 's'} · newest {new Date(group.latestReportedAt).toLocaleString()}</p>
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
            <input type="datetime-local" required value={suspendedUntil} onChange={(event) => setSuspendedUntil(event.currentTarget.value)} />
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

  const meta = [
    target.author?.username ? `@${target.author.username}` : null,
    target.media?.title ?? null,
    target.status,
    target.createdAt ? new Date(target.createdAt).toLocaleString() : null,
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
            Open {target.targetType}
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
