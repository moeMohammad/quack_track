import { useEffect, useRef } from 'react';
import { createPortal } from 'react-dom';
import type { ShareResult } from './share';

type ShareCopyResult = Exclude<ShareResult, 'shared'>;

export type ShareCopyToastNotice = {
  id: number;
  result: ShareCopyResult;
};

const SHARE_COPY_TOAST_DURATION_MS = 850;

interface ShareCopyToastProps {
  notice: ShareCopyToastNotice | null;
  onDismiss: () => void;
}

export function ShareCopyToast({ notice, onDismiss }: ShareCopyToastProps) {
  const onDismissRef = useRef(onDismiss);

  useEffect(() => {
    onDismissRef.current = onDismiss;
  }, [onDismiss]);

  useEffect(() => {
    if (!notice) return;
    const timeout = window.setTimeout(() => onDismissRef.current(), SHARE_COPY_TOAST_DURATION_MS);
    return () => window.clearTimeout(timeout);
  }, [notice]);

  if (!notice || typeof document === 'undefined') return null;

  const failed = notice.result === 'failed';

  return createPortal(
    <div className={`share-copy-toast ${failed ? 'share-copy-toast-error' : ''}`} role={failed ? 'alert' : 'status'}>
      {failed ? 'Could not copy link' : 'Link copied'}
    </div>,
    document.body,
  );
}
