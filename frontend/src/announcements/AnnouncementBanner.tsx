import { MarkdownContent } from '../components/MarkdownContent';
import { useActiveAnnouncements } from './queryHooks';
import type { AnnouncementPlacement } from './api';
import { formatAnnouncementTitle } from './format';

interface Props {
  placement: AnnouncementPlacement;
}

export function AnnouncementBanner({ placement }: Props) {
  const query = useActiveAnnouncements(placement);
  const announcements = query.data ?? [];

  if (query.isLoading || query.isError || announcements.length === 0) {
    return null;
  }

  return (
    <div className={`announcement-stack announcement-stack-${placement}`} aria-label="Announcements">
      {announcements.map((announcement) => (
        <article key={announcement.id} className="announcement-banner">
          <h2>{formatAnnouncementTitle(announcement.title)}</h2>
          <MarkdownContent content={announcement.body} />
        </article>
      ))}
    </div>
  );
}
