import { useEffect, useState, type ImgHTMLAttributes, type ReactNode } from 'react';

const RETRY_DELAY_MS = 2_000;

interface Props extends Omit<ImgHTMLAttributes<HTMLImageElement>, 'src' | 'onError'> {
  src: string;
  /** Shown while waiting to retry, and for good once the retry fails too. */
  fallback: ReactNode;
}

/** An `<img>` that retries once after a failed load instead of showing the broken-image icon. */
export function RetryImage(props: Props) {
  return <RetryImageAttempts key={props.src} {...props} />;
}

function RetryImageAttempts({ fallback, alt, ...imgProps }: Props) {
  const [state, setState] = useState<'first' | 'waiting' | 'retry' | 'failed'>('first');

  useEffect(() => {
    if (state !== 'waiting') return;
    const timer = window.setTimeout(() => setState('retry'), RETRY_DELAY_MS);
    return () => window.clearTimeout(timer);
  }, [state]);

  if (state === 'waiting' || state === 'failed') {
    return fallback;
  }
  return <img {...imgProps} alt={alt} onError={() => setState(state === 'first' ? 'waiting' : 'failed')} />;
}
