import { useEffect, useId, useState, type FormEvent } from 'react';

interface Props {
  title: string;
  submitLabel: string;
  reasonLabel?: string;
  pending?: boolean;
  error?: string | null;
  warnOption?: boolean;
  warnValue?: boolean;
  onWarnChange?: (value: boolean) => void;
  onCancel: () => void;
  onSubmit: (reason: string) => void;
}

export function ReasonDialog({
  title,
  submitLabel,
  reasonLabel = 'Reason (required)',
  pending = false,
  error = null,
  warnOption = false,
  warnValue = false,
  onWarnChange,
  onCancel,
  onSubmit,
}: Props) {
  const titleId = useId();
  const [reason, setReason] = useState('');
  const trimmed = reason.trim();

  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        onCancel();
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [onCancel]);

  const submit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (!trimmed || pending) return;
    onSubmit(trimmed);
  };

  return (
    <div className="dialog-backdrop" role="presentation" onMouseDown={onCancel}>
      <form
        className="reason-dialog"
        role="dialog"
        aria-modal="true"
        aria-labelledby={titleId}
        onSubmit={submit}
        onMouseDown={(event) => event.stopPropagation()}
      >
        <h2 id={titleId}>{title}</h2>
        <label className="reason-dialog-field">
          <span>{reasonLabel}</span>
          <textarea
            autoFocus
            value={reason}
            maxLength={1000}
            onChange={(event) => setReason(event.currentTarget.value)}
            required
          />
        </label>
        {warnOption && (
          <label className="reason-dialog-check">
            <input
              type="checkbox"
              checked={warnValue}
              onChange={(event) => onWarnChange?.(event.currentTarget.checked)}
            />
            <span>Warn user</span>
          </label>
        )}
        {error && <div className="reason-dialog-error">{error}</div>}
        <div className="dialog-actions">
          <button type="button" className="btn" onClick={onCancel} disabled={pending}>
            Cancel
          </button>
          <button type="submit" className="btn btn-primary" disabled={!trimmed || pending}>
            {pending ? 'Submitting...' : submitLabel}
          </button>
        </div>
      </form>
    </div>
  );
}
