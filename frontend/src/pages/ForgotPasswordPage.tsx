import { useState, type FormEvent } from 'react';
import { Link } from 'react-router-dom';
import { Field } from '../auth/Field';
import { errorStyle, inputStyle, successStyle } from '../auth/formStyles';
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

  const handleSubmit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    const trimmedEmail = email.trim();
    const validationError = validateEmail(trimmedEmail);
    if (validationError) {
      setClientError(validationError);
      return;
    }

    setClientError(null);
    requestReset.mutate({ email: trimmedEmail });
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

        {requestReset.isSuccess && <div style={successStyle}>Check your email for a password reset link.</div>}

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
