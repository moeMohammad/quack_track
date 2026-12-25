import { useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { apiFetch, apiUrl } from '../api/client';
import { LoadError } from '../components/LoadError';
import { copyShareUrl } from '../moderation/share';
import { errorStyle, headingStyle, noteStyle, rowStyle, sectionStyle, textStyle } from './styles';

const STATUS_KEY = ['calendar-feed'] as const;

interface FeedStatus {
  enabled: boolean;
  createdAt: string | null;
}

export function CalendarSection() {
  const queryClient = useQueryClient();
  const [feedUrl, setFeedUrl] = useState<string | null>(null);
  const [copyResult, setCopyResult] = useState<'copied' | 'failed' | null>(null);
  const status = useQuery({
    queryKey: STATUS_KEY,
    queryFn: () => apiFetch<FeedStatus>('/api/library/calendar-feed'),
  });
  const create = useMutation({
    mutationFn: () => apiFetch<{ path: string }>('/api/library/calendar-feed', { method: 'POST' }),
    onSuccess: ({ path }) => {
      setFeedUrl(new URL(apiUrl(path), window.location.origin).href);
      setCopyResult(null);
      void queryClient.invalidateQueries({ queryKey: STATUS_KEY });
    },
  });
  const disable = useMutation({
    mutationFn: () => apiFetch<void>('/api/library/calendar-feed', { method: 'DELETE' }),
    onSuccess: () => {
      setFeedUrl(null);
      void queryClient.invalidateQueries({ queryKey: STATUS_KEY });
    },
  });

  const copy = async () => {
    if (!feedUrl) return;
    setCopyResult((await copyShareUrl(feedUrl)) ? 'copied' : 'failed');
  };

  const enabled = status.data?.enabled ?? false;
  const failure = create.error ?? disable.error;

  return (
    <section className="card" style={sectionStyle} aria-labelledby="calendar-heading">
      <div>
        <h2 id="calendar-heading" style={headingStyle}>Calendar feed</h2>
        <p style={textStyle}>
          See upcoming episodes of the shows you're watching in Apple Calendar, Google Calendar, or Outlook. Calendar
          apps check for updates on their own schedule, so new episodes can take a few hours to appear.
        </p>
      </div>

      {status.isLoadingError && (
        <LoadError message="Could not load your calendar link status." onRetry={() => void status.refetch()} />
      )}
      {failure && <div role="alert" style={errorStyle}>{failure.message}</div>}

      {feedUrl && (
        <div style={{ display: 'grid', gap: 8 }}>
          <label style={{ display: 'grid', gap: 6, fontSize: 12, color: 'var(--text-dim)' }}>
            Your private calendar link
            <input
              readOnly
              value={feedUrl}
              onFocus={(event) => event.target.select()}
              style={{ width: '100%', minWidth: 0, fontFamily: 'var(--font-mono, monospace)', fontSize: 12 }}
            />
          </label>
          <div style={rowStyle}>
            <button type="button" className="btn btn-primary" onClick={copy}>{copyResult === 'copied' ? 'Copied' : 'Copy link'}</button>
            <a href={feedUrl.replace(/^https?:/, 'webcal:')} className="btn btn-ghost" style={{ textDecoration: 'none' }}>
              Open in calendar app
            </a>
          </div>
          {copyResult === 'failed' && (
            <div role="alert" style={errorStyle}>Could not copy the link. Select it above and copy it yourself.</div>
          )}
          <p style={noteStyle}>
            We only show this link once, so save it now. Anyone with it can see your upcoming episodes, so treat it
            like a password.
          </p>
        </div>
      )}

      {!feedUrl && enabled && (
        <p style={noteStyle}>Your calendar link is on. For security we can't show it again, but you can make a new one.</p>
      )}

      <div style={rowStyle}>
        {(!feedUrl || !enabled) && (
          <button
            type="button"
            className={enabled ? 'btn btn-ghost' : 'btn btn-primary'}
            onClick={() => {
              disable.reset();
              create.mutate();
            }}
            disabled={create.isPending || !status.data}
          >
            {enabled ? 'Replace link' : 'Create calendar link'}
          </button>
        )}
        {enabled && (
          <button
            type="button"
            className="btn btn-ghost"
            onClick={() => {
              create.reset();
              disable.mutate();
            }}
            disabled={disable.isPending}
          >
            Turn off
          </button>
        )}
      </div>
      {enabled && !feedUrl && <p style={noteStyle}>Replacing the link stops the old one from working.</p>}
    </section>
  );
}
