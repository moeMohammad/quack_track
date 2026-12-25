export function CatalogState({ label }: { label: string }) {
  return (
    <div className="card" data-nosnippet="" style={{ padding: 20, color: 'var(--text-dim)' }}>
      {label}
    </div>
  );
}
