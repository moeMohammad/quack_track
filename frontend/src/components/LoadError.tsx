export function LoadError({ message, onRetry }: { message: string; onRetry: () => void }) {
  return (
    <div className="card" role="alert" style={{ padding: 20, textAlign: 'center', color: 'var(--text-dim)' }}>
      <p style={{ margin: '0 0 12px' }}>{message}</p>
      <button type="button" className="btn" onClick={onRetry}>
        Try again
      </button>
    </div>
  );
}
