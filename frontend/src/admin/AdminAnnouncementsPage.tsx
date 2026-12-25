import { useState } from 'react';
import type { FormEvent } from 'react';
import { formatAnnouncementTitle } from '../announcements/format';
import { MarkdownContent } from '../components/MarkdownContent';
import {
  useAdminAnnouncements,
  useCreateAnnouncement,
  usePublishAnnouncement,
  useUnpublishAnnouncement,
} from './queryHooks';
import type { AdminAnnouncementInput, Announcement } from './types';

export function AdminAnnouncementsPage() {
  const announcements = useAdminAnnouncements();
  const createMutation = useCreateAnnouncement();
  const [form, setForm] = useState<AdminAnnouncementInput>({
    title: '',
    body: '',
    placements: ['home', 'social'],
    status: 'draft',
    startsAt: null,
    expiresAt: null,
  });

  const submit = (event: FormEvent) => {
    event.preventDefault();
    createMutation.mutate(form, {
      onSuccess: () => setForm({ title: '', body: '', placements: ['home', 'social'], status: 'draft', startsAt: null, expiresAt: null }),
    });
  };

  return (
    <div className="admin-page">
      <div className="admin-page-head">
        <div>
          <p className="admin-kicker">Broadcasts</p>
          <h1>Announcements</h1>
        </div>
      </div>

      <section className="admin-panel">
        <h2>New announcement</h2>
        <form className="admin-announcement-form" onSubmit={submit}>
          <input
            value={form.title}
            onChange={(event) => {
              const value = event.currentTarget.value;
              setForm((current) => ({ ...current, title: value }));
            }}
            placeholder="Title"
          />
          <textarea
            value={form.body}
            onChange={(event) => {
              const value = event.currentTarget.value;
              setForm((current) => ({ ...current, body: value }));
            }}
            placeholder="Announcement body"
            rows={5}
          />
          <div className="admin-checkbox-row">
            {(['home', 'social'] as const).map((placement) => (
              <label key={placement}>
                <input
                  type="checkbox"
                  checked={form.placements.includes(placement)}
                  onChange={(event) => {
                    const checked = event.currentTarget.checked;
                    setForm((current) => ({
                      ...current,
                      placements: checked
                        ? [...current.placements, placement]
                        : current.placements.filter((item) => item !== placement),
                    }));
                  }}
                />
                <span>{placement}</span>
              </label>
            ))}
          </div>
          <div className="admin-form-grid">
            <label>
              <span>Status</span>
              <select
                value={form.status}
                onChange={(event) => {
                  const value = event.currentTarget.value as AdminAnnouncementInput['status'];
                  setForm((current) => ({ ...current, status: value }));
                }}
              >
                <option value="draft">Draft</option>
                <option value="scheduled">Scheduled</option>
                <option value="published">Published</option>
              </select>
            </label>
            <label>
              <span>Starts</span>
              <input
                type="datetime-local"
                required={form.status === 'scheduled'}
                value={toLocalInput(form.startsAt)}
                onChange={(event) => {
                  const value = fromLocalInput(event.currentTarget.value);
                  setForm((current) => ({ ...current, startsAt: value }));
                }}
              />
            </label>
            <label>
              <span>Expires</span>
              <input
                type="datetime-local"
                value={toLocalInput(form.expiresAt)}
                onChange={(event) => {
                  const value = fromLocalInput(event.currentTarget.value);
                  setForm((current) => ({ ...current, expiresAt: value }));
                }}
              />
            </label>
          </div>
          <button className="btn btn-primary" type="submit" disabled={createMutation.isPending || !form.title.trim() || !form.body.trim() || form.placements.length === 0}>
            Create
          </button>
          {createMutation.isError && <div className="admin-error-text">{createMutation.error.message}</div>}
        </form>
      </section>

      <section className="admin-section">
        <div className="admin-section-head">
          <h2>Existing announcements</h2>
        </div>
        {announcements.isLoading ? (
          <div className="admin-panel admin-empty">Loading announcements...</div>
        ) : announcements.isError || !announcements.data ? (
          <div className="admin-panel admin-error">Could not load announcements.</div>
        ) : announcements.data.length === 0 ? (
          <div className="admin-panel admin-empty">No announcements yet.</div>
        ) : (
          <div className="admin-announcement-list">
            {announcements.data.map((announcement) => (
              <AnnouncementRow key={announcement.id} announcement={announcement} />
            ))}
          </div>
        )}
      </section>
    </div>
  );
}

function AnnouncementRow({ announcement }: { announcement: Announcement }) {
  const publish = usePublishAnnouncement();
  const unpublish = useUnpublishAnnouncement();
  const error = publish.error ?? unpublish.error;

  return (
    <article className="admin-panel admin-announcement-row">
      <div className="admin-report-head">
        <div>
          <h2>{formatAnnouncementTitle(announcement.title)}</h2>
          <p>{announcement.placements.join(', ')} · {announcement.status}</p>
        </div>
        <div className="admin-row-actions">
          <button className="btn" type="button" onClick={() => { unpublish.reset(); publish.mutate(announcement.id); }} disabled={publish.isPending}>
            Publish
          </button>
          <button className="btn" type="button" onClick={() => { publish.reset(); unpublish.mutate(announcement.id); }} disabled={unpublish.isPending}>
            Unpublish
          </button>
        </div>
      </div>
      {error && <div className="admin-error-text" role="alert">{error.message}</div>}
      <MarkdownContent content={announcement.body} />
    </article>
  );
}

function fromLocalInput(value: string) {
  return value ? new Date(value).toISOString() : null;
}

function toLocalInput(value: string | null | undefined) {
  if (!value) return '';
  const date = new Date(value);
  const offsetMs = date.getTimezoneOffset() * 60_000;
  return new Date(date.getTime() - offsetMs).toISOString().slice(0, 16);
}
