import { useState, type FormEvent } from 'react';
import { Link, useNavigate, useSearchParams } from 'react-router-dom';
import { AccountRestrictionError } from '../auth/api';
import { useLogin } from '../auth/queryHooks';
import { PasswordInput } from '../components/PasswordInput';
import { Seo } from '../seo/Seo';
import { NOINDEX_NOFOLLOW_ROBOTS } from '../seo/robots';

export function LoginPage() {
  const navigate = useNavigate();
  const [searchParams] = useSearchParams();
  const loginMutation = useLogin();
  const [identifier, setIdentifier] = useState('');
  const [password, setPassword] = useState('');
  const [restrictionOpen, setRestrictionOpen] = useState(false);
  const resetSuccess = searchParams.get('reset') === 'success';
  const restriction =
    loginMutation.error instanceof AccountRestrictionError ? loginMutation.error.restriction : null;

  const handleSubmit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    loginMutation.mutate(
      { identifier: identifier.trim(), password },
      {
        onSuccess: () => navigate('/'),
        onError: (error) => {
          if (error instanceof AccountRestrictionError) {
            setRestrictionOpen(true);
          }
        },
      },
    );
  };

  return (
    <div className="container page-shell-roomy" style={{ maxWidth: 440 }}>
      <Seo
        title="Log In | QuackTrack"
        description="Log in to your QuackTrack account to track movies, TV shows, watchlists, and reviews."
        robots={NOINDEX_NOFOLLOW_ROBOTS}
        type="website"
      />
      <h1 style={{ fontSize: 24, fontWeight: 600, margin: 0, marginBottom: 8, letterSpacing: '-0.02em' }}>
        Welcome back
      </h1>
      <p style={{ margin: 0, marginBottom: 28, color: 'var(--text-dim)', fontSize: 13 }}>
        Log in to keep tracking what you watch.
      </p>

      <form onSubmit={handleSubmit} className="card" style={{ padding: 24, display: 'grid', gap: 16 }}>
        <Field label="Email or username">
          <input
            type="text"
            value={identifier}
            onChange={(e) => setIdentifier(e.target.value)}
            required
            autoComplete="username"
            style={inputStyle}
          />
        </Field>

        <Field label="Password">
          <PasswordInput value={password} onChange={setPassword} required autoComplete="current-password" />
        </Field>

        <div style={{ display: 'flex', justifyContent: 'flex-end', marginTop: -8 }}>
          <Link to="/forgot-password" style={{ color: 'var(--accent)', fontSize: 13, fontWeight: 500 }}>
            Forgot Password?
          </Link>
        </div>

        {resetSuccess && (
          <div style={successStyle}>Password reset. You can log in with your new password.</div>
        )}

        {loginMutation.isError && !restriction && (
          <div style={errorStyle}>{loginMutation.error.message}</div>
        )}

        <button
          type="submit"
          className="btn btn-primary"
          disabled={loginMutation.isPending}
          style={{ justifyContent: 'center', marginTop: 4 }}
        >
          {loginMutation.isPending ? 'Logging in…' : 'Log in'}
        </button>

        <div style={{ fontSize: 13, color: 'var(--text-dim)', textAlign: 'center' }}>
          New here?{' '}
          <Link to="/signup" style={{ color: 'var(--accent)', fontWeight: 500 }}>
            Create an account
          </Link>
        </div>
      </form>
      {restriction && restrictionOpen && (
        <div className="dialog-backdrop" role="presentation" onMouseDown={() => setRestrictionOpen(false)}>
          <div
            className="verification-dialog"
            role="dialog"
            aria-modal="true"
            aria-labelledby="account-restriction-title"
            onMouseDown={(event) => event.stopPropagation()}
          >
            <h2 id="account-restriction-title">
              {restriction.accountStatus === 'banned' ? 'Account banned' : 'Account suspended'}
            </h2>
            <p>
              {restriction.accountStatus === 'banned'
                ? `Your account has been banned. You have until ${formatDateTime(restriction.banDeleteAfter)} to appeal before your account and data are fully deleted.`
                : `Your account is suspended until ${formatDateTime(restriction.suspendedUntil)}.`}
            </p>
            {restriction.reason && <p>Reason: {restriction.reason}</p>}
            <p>If you think this is a mistake, email support@quacktrack.tv.</p>
            <div className="dialog-actions">
              <button type="button" className="btn btn-primary" onClick={() => setRestrictionOpen(false)}>
                Okay
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}

function Field({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <label style={{ display: 'grid', gap: 6 }}>
      <span style={{ fontSize: 12, fontWeight: 500, color: 'var(--text-dim)' }}>{label}</span>
      {children}
    </label>
  );
}

const inputStyle: React.CSSProperties = {
  padding: '10px 12px',
  background: 'var(--bg-card)',
  border: '1px solid var(--border)',
  borderRadius: 8,
  color: 'var(--text)',
  fontSize: 14,
  fontFamily: 'inherit',
  outline: 'none',
};

const errorStyle: React.CSSProperties = {
  padding: '10px 12px',
  background: 'color-mix(in oklab, var(--accent) 12%, transparent)',
  border: '1px solid color-mix(in oklab, var(--accent) 40%, transparent)',
  borderRadius: 8,
  fontSize: 12,
  color: 'var(--text)',
};

const successStyle: React.CSSProperties = {
  padding: '10px 12px',
  background: 'color-mix(in oklab, var(--accent) 10%, transparent)',
  border: '1px solid color-mix(in oklab, var(--accent) 35%, transparent)',
  borderRadius: 8,
  fontSize: 12,
  color: 'var(--text)',
};

function formatDateTime(value: string | null) {
  if (!value) return 'the listed date';
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return value;
  return date.toLocaleString(undefined, {
    year: 'numeric',
    month: 'short',
    day: 'numeric',
    hour: 'numeric',
    minute: '2-digit',
  });
}
