import { useState, type FormEvent } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { useRegister } from '../auth/queryHooks';
import { PasswordInput } from '../components/PasswordInput';

function validate(input: { email: string; username: string; password: string }): string | null {
  if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(input.email)) return 'Enter a valid email.';
  if (input.username.length < 3 || input.username.length > 30) return 'Username must be 3-30 characters.';
  if (!/^[A-Za-z0-9_. ]+$/.test(input.username)) return 'Username can only contain letters, digits, dots, underscores, and spaces.';
  if (input.password.length < 8 || input.password.length > 120) return 'Password must be 8-120 characters.';
  return null;
}

export function SignupPage() {
  const navigate = useNavigate();
  const registerMutation = useRegister();
  const [email, setEmail] = useState('');
  const [username, setUsername] = useState('');
  const [password, setPassword] = useState('');
  const [clientError, setClientError] = useState<string | null>(null);

  const handleSubmit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    const trimmed = {
      email: email.trim(),
      username: username.trim().replace(/ +/g, ' '),
      password,
    };
    const validationError = validate(trimmed);
    if (validationError) {
      setClientError(validationError);
      return;
    }
    setClientError(null);
    registerMutation.mutate(trimmed, {
      onSuccess: () => navigate('/'),
    });
  };

  const errorMessage = clientError ?? (registerMutation.isError ? registerMutation.error.message : null);

  return (
    <div className="container" style={{ paddingTop: 64, paddingBottom: 80, maxWidth: 440 }}>
      <h1 style={{ fontSize: 24, fontWeight: 600, margin: 0, marginBottom: 8, letterSpacing: '-0.02em' }}>
        Create your account
      </h1>
      <p style={{ margin: 0, marginBottom: 28, color: 'var(--text-dim)', fontSize: 13 }}>
        Start tracking the shows and movies you love.
      </p>

      <form onSubmit={handleSubmit} className="card" style={{ padding: 24, display: 'grid', gap: 16 }}>
        <Field label="Email">
          <input
            type="email"
            value={email}
            onChange={(e) => setEmail(e.target.value)}
            required
            autoComplete="email"
            style={inputStyle}
          />
        </Field>

        <Field label="Username" hint="3-30 chars · letters, digits, _ . space">
          <input
            type="text"
            value={username}
            onChange={(e) => setUsername(e.target.value)}
            required
            autoComplete="username"
            style={inputStyle}
          />
        </Field>

        <Field label="Password" hint="At least 8 characters">
          <PasswordInput value={password} onChange={setPassword} required autoComplete="new-password" />
        </Field>

        {errorMessage && <div style={errorStyle}>{errorMessage}</div>}

        <button
          type="submit"
          className="btn btn-primary"
          disabled={registerMutation.isPending}
          style={{ justifyContent: 'center', marginTop: 4 }}
        >
          {registerMutation.isPending ? 'Creating account…' : 'Sign up'}
        </button>

        <div style={{ fontSize: 13, color: 'var(--text-dim)', textAlign: 'center' }}>
          Already have an account?{' '}
          <Link to="/login" style={{ color: 'var(--accent)', fontWeight: 500 }}>
            Log in
          </Link>
        </div>
      </form>
    </div>
  );
}

function Field({ label, hint, children }: { label: string; hint?: string; children: React.ReactNode }) {
  return (
    <label style={{ display: 'grid', gap: 6 }}>
      <span style={{ fontSize: 12, fontWeight: 500, color: 'var(--text-dim)', display: 'flex', justifyContent: 'space-between' }}>
        <span>{label}</span>
        {hint && <span style={{ color: 'var(--text-mute)', fontWeight: 400 }}>{hint}</span>}
      </span>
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
