import { useEffect, useId, useMemo, useState } from 'react';
import { absoluteShareUrl, copyShareUrl } from './share';

interface Props {
  title: string;
  shareTitle: string;
  url: string;
  onClose: () => void;
}

type CopyState = 'idle' | 'copied' | 'failed';

export function ShareDialog({ title, shareTitle, url, onClose }: Props) {
  const titleId = useId();
  const [copyState, setCopyState] = useState<CopyState>('idle');
  const absoluteUrl = useMemo(() => absoluteShareUrl(url), [url]);
  const emailHref = useMemo(() => {
    const subject = encodeURIComponent(shareTitle);
    const body = encodeURIComponent(`${shareTitle}\n${absoluteUrl}`);
    return `mailto:?subject=${subject}&body=${body}`;
  }, [absoluteUrl, shareTitle]);
  const whatsappHref = useMemo(
    () => `https://wa.me/?text=${encodeURIComponent(`${shareTitle} ${absoluteUrl}`)}`,
    [absoluteUrl, shareTitle],
  );

  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        onClose();
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [onClose]);

  const copy = async () => {
    const copied = await copyShareUrl(absoluteUrl);
    setCopyState(copied ? 'copied' : 'failed');
  };

  return (
    <div className="dialog-backdrop" role="presentation" onMouseDown={onClose}>
      <div
        className="reason-dialog share-dialog"
        role="dialog"
        aria-modal="true"
        aria-labelledby={titleId}
        onMouseDown={(event) => event.stopPropagation()}
      >
        <h2 id={titleId}>{title}</h2>
        <div className="share-dialog-actions">
          <a className="btn share-dialog-action" href={emailHref}>
            <MailIcon />
            <span>Email</span>
          </a>
          <a className="btn share-dialog-action" href={whatsappHref} target="_blank" rel="noreferrer">
            <WhatsAppIcon />
            <span>WhatsApp</span>
          </a>
          <button type="button" className="btn share-dialog-action" onClick={() => void copy()}>
            <CopyIcon />
            <span>{copyState === 'copied' ? 'Copied' : 'Copy link'}</span>
          </button>
        </div>
        <input
          className="share-dialog-url"
          aria-label="Share link"
          value={absoluteUrl}
          readOnly
          onFocus={(event) => event.currentTarget.select()}
        />
        {copyState === 'failed' && <div className="reason-dialog-error">Could not copy link</div>}
        <div className="dialog-actions">
          <button type="button" className="btn" onClick={onClose}>
            Close
          </button>
        </div>
      </div>
    </div>
  );
}

function MailIcon() {
  return (
    <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" aria-hidden="true">
      <rect x="3" y="5" width="18" height="14" rx="2" />
      <path d="m3 7 9 6 9-6" />
    </svg>
  );
}

function WhatsAppIcon() {
  return (
    <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" aria-hidden="true">
      <path d="M4.4 19.6 5.6 16A8 8 0 1 1 8 18.4l-3.6 1.2Z" />
      <path d="M9 8.8c.4 2.4 1.8 4.1 4.2 5.2l1.5-1.1 2.1 1.1c-.2 1.1-1 1.8-2.3 2-4.1-.5-6.5-2.9-7.2-7.1.2-1.2.9-2 2-2.3l1.2 2.1L9 8.8Z" />
    </svg>
  );
}

function CopyIcon() {
  return (
    <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" aria-hidden="true">
      <rect x="9" y="9" width="11" height="11" rx="2" />
      <path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1" />
    </svg>
  );
}
