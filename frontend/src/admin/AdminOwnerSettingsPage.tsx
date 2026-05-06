import { useState } from 'react';
import type { FormEvent } from 'react';
import { useMe } from '../auth/queryHooks';
import { useAdminUserLookup, useRoleChange } from './queryHooks';

export function AdminOwnerSettingsPage() {
  const me = useMe();
  const [draft, setDraft] = useState('');
  const [identifier, setIdentifier] = useState<string | null>(null);
  const [role, setRole] = useState<'user' | 'moderator' | 'admin'>('user');
  const [reason, setReason] = useState('');
  const userQuery = useAdminUserLookup(identifier);
  const changeRole = useRoleChange();

  if (me.data?.role !== 'owner') {
    return (
      <div className="admin-page">
        <div className="admin-panel admin-empty">Owner settings are only available to the owner role.</div>
      </div>
    );
  }

  const lookup = (event: FormEvent) => {
    event.preventDefault();
    setIdentifier(draft.trim());
  };

  return (
    <div className="admin-page">
      <div className="admin-page-head">
        <div>
          <p className="admin-kicker">Owner only</p>
          <h1>Owner Settings</h1>
        </div>
      </div>

      <form className="admin-lookup" onSubmit={lookup}>
        <label>
          <span>Username or email</span>
          <input value={draft} onChange={(event) => setDraft(event.currentTarget.value)} placeholder="Exact username or email" />
        </label>
        <button className="btn btn-primary" type="submit" disabled={!draft.trim()}>
          Lookup
        </button>
      </form>

      {userQuery.data && (
        <section className="admin-panel">
          <div className="admin-user-head">
            <div>
              <h2>{userQuery.data.username}</h2>
              <p>{userQuery.data.email} · current role {userQuery.data.role}</p>
            </div>
          </div>
          <form
            className="admin-action-row"
            onSubmit={(event) => {
              event.preventDefault();
              changeRole.mutate({ userId: userQuery.data.id, role, reason });
            }}
          >
            <label>
              <span>New role</span>
              <select value={role} onChange={(event) => setRole(event.currentTarget.value as typeof role)}>
                <option value="user">User</option>
                <option value="moderator">Moderator</option>
                <option value="admin">Admin</option>
              </select>
            </label>
            <label className="admin-grow">
              <span>Reason</span>
              <input value={reason} onChange={(event) => setReason(event.currentTarget.value)} placeholder="Required reason" />
            </label>
            <button className="btn btn-primary" type="submit" disabled={!reason.trim() || changeRole.isPending}>
              Change role
            </button>
          </form>
          {changeRole.isError && <div className="admin-error-text">{changeRole.error.message}</div>}
        </section>
      )}

      {identifier && userQuery.isError && <div className="admin-panel admin-error">No exact account match.</div>}
    </div>
  );
}
