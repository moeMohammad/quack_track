import { useState, type FormEvent } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { useRegister } from '../auth/queryHooks';
import { PasswordInput } from '../components/PasswordInput';

function validate(input: {
  email: string;
  username: string;
  password: string;
  confirmPassword: string;
  ageConfirmed: boolean;
  acceptedTerms: boolean;
}): string | null {
  if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(input.email)) return 'Enter a valid email.';
  if (input.username.length < 3 || input.username.length > 30) return 'Username must be 3-30 characters.';
  if (!/^[A-Za-z0-9_. ]+$/.test(input.username)) return 'Username can only contain letters, digits, dots, underscores, and spaces.';
  if (input.password.length < 8 || input.password.length > 120) return 'Password must be 8-120 characters.';
  if (input.password !== input.confirmPassword) return 'Passwords do not match.';
  if (!input.ageConfirmed) return 'Confirm you are at least 16 years old.';
  if (!input.acceptedTerms) return 'Accept the Terms of Service to create an account.';
  return null;
}

export function SignupPage() {
  const navigate = useNavigate();
  const registerMutation = useRegister();
  const [email, setEmail] = useState('');
  const [username, setUsername] = useState('');
  const [password, setPassword] = useState('');
  const [confirmPassword, setConfirmPassword] = useState('');
  const [ageConfirmed, setAgeConfirmed] = useState(false);
  const [acceptedTerms, setAcceptedTerms] = useState(false);
  const [clientError, setClientError] = useState<string | null>(null);

  const handleSubmit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    const trimmed = {
      email: email.trim(),
      username: username.trim().replace(/ +/g, ' '),
      password,
      confirmPassword,
      ageConfirmed,
      acceptedTerms,
    };
    const validationError = validate(trimmed);
    if (validationError) {
      setClientError(validationError);
      return;
    }
    setClientError(null);
    registerMutation.mutate({
      email: trimmed.email,
      username: trimmed.username,
      password: trimmed.password,
      ageConfirmed: trimmed.ageConfirmed,
      acceptedTerms: trimmed.acceptedTerms,
    }, {
      onSuccess: () => navigate('/'),
    });
  };

  const errorMessage = clientError ?? (registerMutation.isError ? registerMutation.error.message : null);

  return (
    <div className="container page-shell-roomy" style={{ maxWidth: 440 }}>
      <h1 style={{ fontSize: 24, fontWeight: 600, margin: 0, marginBottom: 8, letterSpacing: '-0.02em' }}>
        Create your account
      </h1>
      <p style={{ margin: 0, marginBottom: 28, color: 'var(--text-dim)', fontSize: 13 }}>
        Start tracking the shows and movies you love.
      </p>

      <form
        aria-label="Create account"
        onSubmit={handleSubmit}
        className="card"
        style={{ padding: 24, display: 'grid', gap: 16 }}
      >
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

        <Field label="Confirm Password">
          <PasswordInput value={confirmPassword} onChange={setConfirmPassword} required autoComplete="new-password" />
        </Field>

        <label style={checkboxStyle}>
          <input
            type="checkbox"
            checked={ageConfirmed}
            onChange={(e) => setAgeConfirmed(e.target.checked)}
          />
          <span>I confirm I am at least 16 years old.</span>
        </label>

        <label style={checkboxStyle}>
          <input
            type="checkbox"
            checked={acceptedTerms}
            onChange={(e) => setAcceptedTerms(e.target.checked)}
          />
          <span>
            I agree to the{' '}
            <Link to="/terms" style={{ color: 'var(--accent)', fontWeight: 600 }}>
              Terms of Service
            </Link>{' '}
            and have read the{' '}
            <Link to="/privacy" style={{ color: 'var(--accent)', fontWeight: 600 }}>
              Privacy Policy
            </Link>
            .
          </span>
        </label>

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

const checkboxStyle: React.CSSProperties = {
  display: 'flex',
  alignItems: 'flex-start',
  gap: 10,
  color: 'var(--text-dim)',
  fontSize: 12.5,
  lineHeight: 1.45,
};
