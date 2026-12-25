export function ActionError({ error }: { error: Error | null }) {
  return (
    error && (
      <div role="alert" style={{ marginTop: 6, color: 'var(--danger)', fontSize: 12 }}>
        {error.message}
      </div>
    )
  );
}
