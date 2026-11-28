import { useState, type FormEvent } from 'react';
import { Link, useNavigate, useSearchParams } from 'react-router-dom';
import { useResetPassword } from '../auth/queryHooks';
import { PasswordInput } from '../components/PasswordInput';
import { Seo } from '../seo/Seo';
import { NOINDEX_NOFOLLOW_ROBOTS } from '../seo/robots';

export function ResetPasswordPage() {
  const navigate = useNavigate();
  const [searchParams] = useSearchParams();
  const resetPassword = useResetPassword();
  const [newPassword, setNewPassword] = useState('');
  const [confirmPassword, setConfirmPassword] = useState('');
  const [clientError, setClientError] = useState<string | null>(null);
  const token = searchParams.get('token') ?? '';

  const handleSubmit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();

    if (!token) {
      setClientError('Password reset link is missing or invalid.');
      return;
    }

    if (newPassword.length < 8 || newPassword.length > 120) {
      setClientError('Password must be 8-120 characters.');
      return;
    }

    if (newPassword !== confirmPassword) {
      setClientError('Passwords do not match.');
      return;
    }

    setClientError(null);
    resetPassword.mutate(
      { token, newPassword, confirmPassword },
      {
        onSuccess: () => navigate('/login?reset=success', { replace: true }),
      },
    );
  };

  const errorMessage = clientError ?? (resetPassword.isError ? resetPassword.error.message : null);

  return (
    <div className="container page-shell-roomy" style={{ maxWidth: 440 }}>
      <Seo
        title="Reset Password | QuackTrack"
        description="Set a new password for your QuackTrack account."
        robots={NOINDEX_NOFOLLOW_ROBOTS}
        type="website"
      />
      <h1 style={{ fontSize: 24, fontWeight: 600, margin: 0, marginBottom: 8, letterSpacing: '-0.02em' }}>
        Choose a new password
      </h1>
      <p style={{ margin: 0, marginBottom: 28, color: 'var(--text-dim)', fontSize: 13 }}>
        Use a password with at least 8 characters.
      </p>

      <form onSubmit={handleSubmit} className="card" style={{ padding: 24, display: 'grid', gap: 16 }}>
        <Field label="New Password">
          <PasswordInput value={newPassword} onChange={setNewPassword} required autoComplete="new-password" />
        </Field>

        <Field label="Confirm Password">
          <PasswordInput value={confirmPassword} onChange={setConfirmPassword} required autoComplete="new-password" />
        </Field>

        {errorMessage && <div style={errorStyle}>{errorMessage}</div>}

        <button
          type="submit"
          className="btn btn-primary"
          disabled={resetPassword.isPending}
          style={{ justifyContent: 'center', marginTop: 4 }}
        >
          {resetPassword.isPending ? 'Resetting…' : 'Reset password'}
        </button>

        <div style={{ fontSize: 13, color: 'var(--text-dim)', textAlign: 'center' }}>
          <Link to="/login" style={{ color: 'var(--accent)', fontWeight: 500 }}>
            Back to login
          </Link>
        </div>
      </form>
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

const errorStyle: React.CSSProperties = {
  padding: '10px 12px',
  background: 'color-mix(in oklab, var(--accent) 12%, transparent)',
  border: '1px solid color-mix(in oklab, var(--accent) 40%, transparent)',
  borderRadius: 8,
  fontSize: 12,
  color: 'var(--text)',
};
