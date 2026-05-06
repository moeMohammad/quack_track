export const ANNOUNCEMENT_TITLE_PREFIX = 'Announcment: ';

export function formatAnnouncementTitle(title: string) {
  return title.startsWith(ANNOUNCEMENT_TITLE_PREFIX) ? title : `${ANNOUNCEMENT_TITLE_PREFIX}${title}`;
}
