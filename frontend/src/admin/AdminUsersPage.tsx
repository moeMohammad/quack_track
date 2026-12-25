import { useState } from 'react';
import type { FormEvent } from 'react';
import { isNotFoundError } from '../api/client';
import { useAdminUserAction, useAdminUserLookup } from './queryHooks';
import type { AdminUserAction, AdminUserDetail } from './types';

export function AdminUsersPage() {
  const [draft, setDraft] = useState('');
  const [identifier, setIdentifier] = useState<string | null>(null);
  const userQuery = useAdminUserLookup(identifier);

  const submit = (event: FormEvent) => {
    event.preventDefault();
    setIdentifier(draft.trim());
  };

  return (
    <div className="admin-page">
      <div className="admin-page-head">
        <div>
          <p className="admin-kicker">Exact lookup</p>
          <h1>Users</h1>
        </div>
      </div>

      <form className="admin-lookup" onSubmit={submit}>
        <label>
          <span>Username or email</span>
          <input
            value={draft}
            onChange={(event) => setDraft(event.currentTarget.value)}
            placeholder="Exact username or email"
            autoComplete="off"
          />
        </label>
        <button className="btn btn-primary" type="submit" disabled={!draft.trim()}>
          Search
        </button>
      </form>

      {!identifier ? (
        <div className="admin-panel admin-empty">Search exact username or email to load one account.</div>
      ) : userQuery.isLoading ? (
        <div className="admin-panel admin-empty">Looking up account...</div>
      ) : userQuery.isError ? (
        <div className="admin-panel admin-error">
          {isNotFoundError(userQuery.error)
            ? 'No exact account match.'
            : `Could not look up this account: ${userQuery.error.message}`}
        </div>
      ) : userQuery.data ? (
        <UserPanel key={userQuery.data.id} user={userQuery.data} />
      ) : null}
    </div>
  );
}

function UserPanel({ user }: { user: AdminUserDetail }) {
  return (
    <section className="admin-panel">
      <div className="admin-user-head">
        <div>
          <h2>{user.username}</h2>
          <p>{user.email}</p>
        </div>
        <span className={`admin-status-pill admin-status-${user.accountStatus}`}>{user.accountStatus}</span>
      </div>

      <dl className="admin-detail-grid">
        <div><dt>Role</dt><dd>{user.role}</dd></div>
        <div><dt>Verified</dt><dd>{user.emailVerified ? 'Yes' : 'No'}</dd></div>
        <div><dt>Joined</dt><dd>{formatDate(user.createdAt)}</dd></div>
        <div><dt>Warnings</dt><dd>{user.warningCount}</dd></div>
        <div><dt>Sessions</dt><dd>{user.activeSessionCount}</dd></div>
        <div><dt>Suspended until</dt><dd>{formatDate(user.suspendedUntil)}</dd></div>
        <div><dt>Ban cleanup after</dt><dd>{formatDate(user.banDeleteAfter)}</dd></div>
      </dl>

      {user.moderationReason && <p className="admin-reason-note">{user.moderationReason}</p>}

      <div className="admin-user-actions">
        <UserActionForm userId={user.id} action="warn" label="Warn" />
        <UserActionForm userId={user.id} action="suspend" label="Suspend" suspension />
        <UserActionForm userId={user.id} action="ban" label="Ban" />
        <UserActionForm userId={user.id} action="clear-restriction" label="Unban / unsuspend" />
        <UserActionForm userId={user.id} action="anonymize-after-ban" label="Cleanup banned account" />
      </div>
    </section>
  );
}

function UserActionForm({
  userId,
  action,
  label,
  suspension = false,
}: {
  userId: string;
  action: AdminUserAction;
  label: string;
  suspension?: boolean;
}) {
  const mutation = useAdminUserAction(action);
  const [reason, setReason] = useState('');
  const [preset, setPreset] = useState('7');
  const [customUntil, setCustomUntil] = useState('');

  const submit = (event: FormEvent) => {
    event.preventDefault();
    const suspendedUntil = suspension ? suspensionDate(preset, customUntil) : null;
    mutation.mutate({ userId, input: { reason, suspendedUntil } }, { onSuccess: () => setReason('') });
  };

  return (
    <form className="admin-user-action" onSubmit={submit}>
      <div className="admin-user-action-title">{label}</div>
      {suspension && (
        <div className="admin-suspension-row">
          <select value={preset} onChange={(event) => setPreset(event.currentTarget.value)}>
            <option value="1">1 day</option>
            <option value="3">3 days</option>
            <option value="7">7 days</option>
            <option value="30">30 days</option>
            <option value="custom">Custom</option>
          </select>
          {preset === 'custom' && (
            <input type="datetime-local" required value={customUntil} onChange={(event) => setCustomUntil(event.currentTarget.value)} />
          )}
        </div>
      )}
      <input value={reason} onChange={(event) => setReason(event.currentTarget.value)} placeholder="Reason" />
      <button className="btn" type="submit" disabled={!reason.trim() || mutation.isPending}>
        {label}
      </button>
      {mutation.isError && <div className="admin-error-text">{mutation.error.message}</div>}
    </form>
  );
}

function suspensionDate(preset: string, customUntil: string) {
  if (preset === 'custom') {
    return new Date(customUntil).toISOString();
  }
  const days = Number(preset);
  const date = new Date();
  date.setDate(date.getDate() + days);
  return date.toISOString();
}

function formatDate(value: string | null | undefined) {
  if (!value) return 'None';
  return new Date(value).toLocaleString();
}
