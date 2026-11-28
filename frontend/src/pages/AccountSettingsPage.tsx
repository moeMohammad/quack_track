import { useState, type FormEvent } from 'react';
import { useNavigate } from 'react-router-dom';
import { useDeleteMe } from '../auth/queryHooks';
import { PasswordInput } from '../components/PasswordInput';
import { CalendarSection } from '../settings/CalendarSection';
import { ExportSection } from '../settings/ExportSection';
import { ImportSection } from '../settings/ImportSection';
import { Seo } from '../seo/Seo';
import { NOINDEX_NOFOLLOW_ROBOTS } from '../seo/robots';

export function AccountSettingsPage() {
  const navigate = useNavigate();
  const deleteMutation = useDeleteMe();
  const [password, setPassword] = useState('');
  const [clientError, setClientError] = useState<string | null>(null);

  const handleSubmit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    const currentPassword = password.trim();
    if (!currentPassword) {
      setClientError('Enter your current password to delete your account.');
      return;
    }

    setClientError(null);
    deleteMutation.mutate({ password: currentPassword }, {
      onSuccess: () => navigate('/browse', { replace: true }),
    });
  };

  const errorMessage = clientError ?? (deleteMutation.isError ? deleteMutation.error.message : null);

  return (
    <main className="container page-shell" style={pageStyle}>
      <Seo
        title="Account Settings | QuackTrack"
        description="Manage your QuackTrack account settings, imports, exports, and calendar feed."
        robots={NOINDEX_NOFOLLOW_ROBOTS}
        type="website"
      />
      <header style={{ marginBottom: 28 }}>
        <p style={eyebrowStyle}>Settings</p>
        <h1 style={titleStyle}>Account settings</h1>
        <p style={leadStyle}>Move your data in and out of QuackTrack, or delete your account.</p>
      </header>

      <ImportSection />
      <CalendarSection />
      <ExportSection />

      <section className="card" style={dangerStyle}>
        <div>
          <h2 style={{ margin: 0, fontSize: 18 }}>Delete account</h2>
          <p style={paragraphStyle}>
            Deletion starts immediately and does not have a waiting period or recovery window. This permanently
            deletes your QuackTrack account and user-owned data. This action cannot be undone.
          </p>
        </div>

        <form onSubmit={handleSubmit} style={{ display: 'grid', gap: 14 }}>
          <label style={{ display: 'grid', gap: 6 }}>
            <span style={labelStyle}>Current password</span>
            <PasswordInput value={password} onChange={setPassword} autoComplete="current-password" />
          </label>

          {errorMessage && <div style={errorStyle}>{errorMessage}</div>}

          <button
            type="submit"
            className="btn btn-primary"
            disabled={deleteMutation.isPending}
            style={{ justifyContent: 'center', background: '#d44848', borderColor: '#d44848' }}
          >
            {deleteMutation.isPending ? 'Deleting account...' : 'Delete account'}
          </button>
        </form>
      </section>
    </main>
  );
}

const pageStyle: React.CSSProperties = {
  maxWidth: 620,
};

const eyebrowStyle: React.CSSProperties = {
  margin: 0,
  marginBottom: 8,
  color: 'var(--accent)',
  fontSize: 12,
  fontWeight: 700,
  textTransform: 'uppercase',
  letterSpacing: 0,
};

const titleStyle: React.CSSProperties = {
  margin: 0,
  fontSize: 30,
  lineHeight: 1.1,
};

const leadStyle: React.CSSProperties = {
  margin: '12px 0 0',
  color: 'var(--text-dim)',
  fontSize: 14,
};

const dangerStyle: React.CSSProperties = {
  display: 'grid',
  gap: 20,
  padding: 22,
  borderColor: 'color-mix(in oklab, #d44848 55%, var(--border))',
};

const paragraphStyle: React.CSSProperties = {
  margin: '8px 0 0',
  color: 'var(--text-dim)',
  fontSize: 13,
  lineHeight: 1.6,
};

const labelStyle: React.CSSProperties = {
  fontSize: 12,
  fontWeight: 500,
  color: 'var(--text-dim)',
};

const errorStyle: React.CSSProperties = {
  padding: '10px 12px',
  background: 'color-mix(in oklab, #d44848 12%, transparent)',
  border: '1px solid color-mix(in oklab, #d44848 48%, transparent)',
  borderRadius: 8,
  fontSize: 12,
  color: 'var(--text)',
};
