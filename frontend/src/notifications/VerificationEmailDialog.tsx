import { useState } from 'react';
import { useResendVerificationEmail } from '../auth/queryHooks';

interface Props {
  email: string;
  onClose: () => void;
}

export function VerificationEmailDialog({ email, onClose }: Props) {
  const resendVerificationEmail = useResendVerificationEmail();
  const [error, setError] = useState<string | null>(null);

  const handleConfirm = async () => {
    setError(null);
    try {
      await resendVerificationEmail.mutateAsync();
      onClose();
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : 'Could not send verification email.');
    }
  };

  return (
    <div className="dialog-backdrop" role="presentation" onMouseDown={onClose}>
      <div
        className="verification-dialog"
        role="dialog"
        aria-modal="true"
        aria-labelledby="verification-email-dialog-title"
        onMouseDown={(event) => event.stopPropagation()}
      >
        <div>
          <h2 id="verification-email-dialog-title">Verify email address</h2>
          <p>
            A verification email will be sent to <strong>{email}</strong>.
          </p>
        </div>

        {error && <p className="verification-dialog-error" role="alert">{error}</p>}

        <div className="dialog-actions">
          <button
            className="btn btn-ghost"
            type="button"
            disabled={resendVerificationEmail.isPending}
            onClick={onClose}
          >
            Cancel
          </button>
          <button
            className="btn btn-primary"
            type="button"
            disabled={resendVerificationEmail.isPending}
            onClick={() => void handleConfirm()}
          >
            {resendVerificationEmail.isPending ? 'Sending...' : 'Okay'}
          </button>
        </div>
      </div>
    </div>
  );
}
