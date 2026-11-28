import { useState, type FormEvent } from 'react';
import { Link } from 'react-router-dom';
import { useRequestPasswordReset } from '../auth/queryHooks';
import { Seo } from '../seo/Seo';
import { NOINDEX_NOFOLLOW_ROBOTS } from '../seo/robots';

function validateEmail(email: string): string | null {
  if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email)) return 'Enter a valid email.';
  return null;
}

export function ForgotPasswordPage() {
  const requestReset = useRequestPasswordReset();
  const [email, setEmail] = useState('');
  const [clientError, setClientError] = useState<string | null>(null);
  const [sent, setSent] = useState(false);

  const handleSubmit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    const trimmedEmail = email.trim();
    const validationError = validateEmail(trimmedEmail);
    if (validationError) {
      setClientError(validationError);
      return;
    }

    setClientError(null);
    setSent(false);
    requestReset.mutate(
      { email: trimmedEmail },
      {
        onSuccess: () => setSent(true),
        onError: () => setSent(false),
      },
    );
  };

  const errorMessage = clientError ?? (requestReset.isError ? requestReset.error.message : null);

  return (
    <div className="container page-shell-roomy" style={{ maxWidth: 440 }}>
      <Seo
        title="Forgot Password | QuackTrack"
        description="Request a password reset email for your QuackTrack account."
        robots={NOINDEX_NOFOLLOW_ROBOTS}
        type="website"
      />
      <h1 style={{ fontSize: 24, fontWeight: 600, margin: 0, marginBottom: 8, letterSpacing: '-0.02em' }}>
        Reset your password
      </h1>
      <p style={{ margin: 0, marginBottom: 28, color: 'var(--text-dim)', fontSize: 13 }}>
        Enter the email address connected to your account.
      </p>

      <form onSubmit={handleSubmit} className="card" style={{ padding: 24, display: 'grid', gap: 16 }}>
        <Field label="Email">
          <input
            type="email"
            value={email}
            onChange={(event) => setEmail(event.target.value)}
            required
            autoComplete="email"
            style={inputStyle}
          />
        </Field>

        {sent && <div style={successStyle}>Check your email for a password reset link.</div>}

        {errorMessage && <div style={errorStyle}>{errorMessage}</div>}

        <button
          type="submit"
          className="btn btn-primary"
          disabled={requestReset.isPending}
          style={{ justifyContent: 'center', marginTop: 4 }}
        >
          {requestReset.isPending ? 'Sending…' : 'Send reset link'}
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
