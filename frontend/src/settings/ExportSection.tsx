import { useMutation } from '@tanstack/react-query';
import { apiFetch } from '../api/client';
import { errorStyle, headingStyle, sectionStyle, textStyle } from './styles';

async function downloadExport() {
  const data = await apiFetch<unknown>('/api/auth/me/export');
  const url = URL.createObjectURL(new Blob([JSON.stringify(data, null, 2)], { type: 'application/json' }));
  const link = document.createElement('a');
  link.href = url;
  link.download = `quacktrack-export-${new Date().toISOString().slice(0, 10)}.json`;
  link.click();
  URL.revokeObjectURL(url);
}

export function ExportSection() {
  const download = useMutation({ mutationFn: downloadExport });

  return (
    <section className="card" style={sectionStyle} aria-labelledby="export-heading">
      <div>
        <h2 id="export-heading" style={headingStyle}>Download your data</h2>
        <p style={textStyle}>
          Get a JSON file with your profile, library, progress, reviews, posts, comments, collections, follows,
          notifications, moderation history, and sign-in sessions.
        </p>
      </div>
      {download.isError && <div role="alert" style={errorStyle}>{download.error.message}</div>}
      <div>
        <button type="button" className="btn btn-ghost" onClick={() => download.mutate()} disabled={download.isPending}>
          {download.isPending ? 'Preparing download...' : 'Download my data'}
        </button>
      </div>
    </section>
  );
}
