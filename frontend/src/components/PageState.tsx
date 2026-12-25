import { Seo } from '../seo/Seo';

export function PageState({ title, description, robots }: { title: string; description?: string; robots?: string }) {
  return (
    <main className="container page-shell">
      {robots && <Seo title={`${title} | QuackTrack`} robots={robots} />}
      <div className="card" style={{ padding: 28, maxWidth: 640, margin: '0 auto', textAlign: 'center' }}>
        <h1 style={{ margin: 0, fontSize: 28, letterSpacing: '-0.02em' }}>{title}</h1>
        {description && <p style={{ margin: '10px 0 0', color: 'var(--text-dim)', lineHeight: 1.6 }}>{description}</p>}
      </div>
    </main>
  );
}
