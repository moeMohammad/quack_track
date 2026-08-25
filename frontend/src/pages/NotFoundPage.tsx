import { Link } from 'react-router-dom';
import { Seo } from '../seo/Seo';

export function NotFoundPage() {
  return (
    <main className="container page-shell" style={{ textAlign: 'center', padding: '60px 20px' }}>
      <Seo
        title="Page Not Found | QuackTrack"
        description="The page you requested could not be found on QuackTrack."
        robots="noindex,noarchive"
      />
      <div className="card" style={{ padding: 40, maxWidth: 540, margin: '0 auto' }}>
        <p style={{ margin: 0, color: 'var(--accent)', fontWeight: 700, letterSpacing: '0.08em', textTransform: 'uppercase', fontSize: '0.85rem' }}>
          404 Error
        </p>
        <h1 style={{ margin: '12px 0 0', fontSize: 32, letterSpacing: '-0.02em' }}>Page Not Found</h1>
        <p style={{ margin: '16px 0 24px', color: 'var(--text-dim)', lineHeight: 1.6 }}>
          We couldn't find the page you're looking for. It may have been moved or removed.
        </p>
        <Link to="/browse" className="btn btn-primary" style={{ display: 'inline-block', padding: '10px 24px', textDecoration: 'none' }}>
          Back to Browse
        </Link>
      </div>
    </main>
  );
}
