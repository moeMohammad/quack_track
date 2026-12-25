import { useQuery } from '@tanstack/react-query';
import { useMe } from '../auth/queryHooks';
import { getBrowseRecommendations } from './api';

export function useBrowseRecommendations() {
  const me = useMe();
  return useQuery({
    queryKey: ['recommendations', 'browse', me.data?.id],
    queryFn: ({ signal }) => getBrowseRecommendations({ signal }),
    enabled: Boolean(me.data),
    staleTime: 5 * 60_000,
  });
}
