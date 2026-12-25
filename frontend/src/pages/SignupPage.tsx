import { useState, type FormEvent } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { Field } from '../auth/Field';
import { errorStyle, inputStyle } from '../auth/formStyles';
import { isStrongPassword, PASSWORD_RULE } from '../auth/password';
import { useRegister } from '../auth/queryHooks';
import { PasswordInput } from '../components/PasswordInput';
import { Seo } from '../seo/Seo';
import { NOINDEX_NOFOLLOW_ROBOTS } from '../seo/robots';

function validate(input: { email: string; username: string; password: string; ageConfirmed: boolean; acceptedTerms: boolean }): string | null {
  if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(input.email)) return 'Enter a valid email.';
  if (input.username.length < 3 || input.username.length > 30) return 'Username must be 3-30 characters.';
  if (!/^[A-Za-z0-9_. ]+$/.test(input.username)) return 'Username can only contain letters, digits, dots, underscores, and spaces.';
  if (!isStrongPassword(input.password)) return `Password must be ${PASSWORD_RULE}.`;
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
  const [ageConfirmed, setAgeConfirmed] = useState(false);
  const [acceptedTerms, setAcceptedTerms] = useState(false);
  const [clientError, setClientError] = useState<string | null>(null);

  const handleSubmit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    const trimmed = {
      email: email.trim(),
      username: username.trim().replace(/ +/g, ' '),
      password,
      ageConfirmed,
      acceptedTerms,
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
    <div className="container page-shell-roomy" style={{ maxWidth: 440 }}>
      <Seo
        title="Sign Up | QuackTrack"
        description="Create a free QuackTrack account to track movies and TV shows, write reviews, and build collections."
        robots={NOINDEX_NOFOLLOW_ROBOTS}
        type="website"
      />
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

        <Field label="Password" hint="8+ chars · upper, lower, number, symbol">
          <PasswordInput value={password} onChange={setPassword} required autoComplete="new-password" />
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

const checkboxStyle: React.CSSProperties = {
  display: 'flex',
  alignItems: 'flex-start',
  gap: 10,
  color: 'var(--text-dim)',
  fontSize: 12.5,
  lineHeight: 1.45,
};
