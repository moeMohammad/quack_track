import { useState } from 'react';
import type { CollectionInput } from './api';
import { inputStyle } from './inputStyle';

interface Props {
  initial?: { name: string; description: string | null };
  submitLabel: string;
  fallbackError: string;
  inDialog?: boolean;
  style: React.CSSProperties;
  onSubmit: (input: CollectionInput) => Promise<void>;
  onCancel: () => void;
}

export function CollectionForm({ initial, submitLabel, fallbackError, inDialog = false, style, onSubmit, onCancel }: Props) {
  const [name, setName] = useState(initial?.name ?? '');
  const [description, setDescription] = useState(initial?.description ?? '');
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const fieldStyle = inDialog ? { ...inputStyle, background: 'var(--bg)' } : inputStyle;

  const submit = async (event: React.FormEvent) => {
    event.preventDefault();
    setError(null);
    setSubmitting(true);
    try {
      await onSubmit({ name, description: description.trim() ? description : null });
    } catch (err) {
      setError(err instanceof Error ? err.message : fallbackError);
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <form className={inDialog ? undefined : 'card form-grid'} onSubmit={submit} style={style}>
      <label style={{ display: 'grid', gap: 6, fontSize: 12, color: 'var(--text-dim)' }}>
        Collection name
        <input
          aria-label="Collection name"
          value={name}
          onChange={(event) => setName(event.target.value)}
          maxLength={80}
          style={fieldStyle}
        />
      </label>
      <label style={{ display: 'grid', gap: 6, fontSize: 12, color: 'var(--text-dim)' }}>
        Description (Optional)
        <input
          aria-label="Description (Optional)"
          value={description}
          onChange={(event) => setDescription(event.target.value)}
          maxLength={500}
          style={fieldStyle}
        />
      </label>
      <div className={inDialog ? 'dialog-actions' : 'form-actions'}>
        <button className="btn btn-ghost" type="button" onClick={onCancel}>
          Cancel
        </button>
        <button className="btn btn-primary" type="submit" disabled={submitting || !name.trim()}>
          {submitLabel}
        </button>
      </div>
      {error && <div style={{ gridColumn: '1 / -1', color: 'var(--danger)', fontSize: 12 }}>{error}</div>}
    </form>
  );
}
