import { useState } from 'react';
import { Pager } from '../components/Pager';
import { useDebouncedValue } from '../components/useDebouncedValue';
import { useAdminAuditLog } from './queryHooks';

export function AdminAuditPage() {
  const [actionType, setActionType] = useState('');
  const [targetType, setTargetType] = useState('');
  const [page, setPage] = useState(0);
  const audit = useAdminAuditLog({
    actionType: useDebouncedValue(actionType),
    targetType: useDebouncedValue(targetType),
    page,
    size: 25,
  });

  return (
    <div className="admin-page">
      <div className="admin-page-head">
        <div>
          <p className="admin-kicker">History</p>
          <h1>Audit log</h1>
        </div>
      </div>

      <div className="admin-toolbar">
        <label>
          <span>Action</span>
          <input value={actionType} onChange={(event) => { setActionType(event.currentTarget.value); setPage(0); }} placeholder="ban_user" />
        </label>
        <label>
          <span>Target</span>
          <input value={targetType} onChange={(event) => { setTargetType(event.currentTarget.value); setPage(0); }} placeholder="user" />
        </label>
      </div>

      {audit.isLoading ? (
        <div className="admin-panel admin-empty">Loading audit entries...</div>
      ) : audit.isError || !audit.data ? (
        <div className="admin-panel admin-error">Could not load audit log.</div>
      ) : audit.data.content.length === 0 ? (
        <div className="admin-panel admin-empty">No audit entries match these filters.</div>
      ) : (
        <>
          <p className="admin-total">{audit.data.totalElements} {audit.data.totalElements === 1 ? 'entry' : 'entries'}</p>
          <div className="admin-table-wrap">
            <table className="admin-table">
              <thead>
                <tr>
                  <th>Time</th>
                  <th>Actor</th>
                  <th>Action</th>
                  <th>Target</th>
                  <th>Reason</th>
                </tr>
              </thead>
              <tbody>
                {audit.data.content.map((entry) => (
                  <tr key={entry.id}>
                    <td>{new Date(entry.createdAt).toLocaleString()}</td>
                    <td>{entry.actorUsername ?? entry.actorRole}</td>
                    <td>{entry.actionType}</td>
                    <td>{entry.targetType}{entry.targetId ? `:${entry.targetId.slice(0, 8)}` : ''}</td>
                    <td>{entry.reason ?? 'None'}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <div className="admin-pager">
            <Pager
              label="Audit log pages"
              page={page + 1}
              totalPages={audit.data.totalPages}
              onPageChange={(next) => setPage(next - 1)}
            />
          </div>
        </>
      )}
    </div>
  );
}
