import { useQuery } from '@tanstack/react-query';
import { listActiveAnnouncements, type AnnouncementPlacement } from './api';

export function useActiveAnnouncements(placement: AnnouncementPlacement) {
  return useQuery({
    queryKey: ['announcements', 'active', placement],
    queryFn: () => listActiveAnnouncements(placement),
    staleTime: 60_000,
  });
}
