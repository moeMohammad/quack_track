import { useState } from 'react';
import { ALL_FEED_TYPES, isDefaultFeedTypes, type FeedType } from './api';

export function useFeedFilters() {
  const [types, setTypes] = useState<readonly FeedType[]>(ALL_FEED_TYPES);

  return {
    types,
    active: !isDefaultFeedTypes(types),
    toggle: (type: FeedType) =>
      setTypes((current) =>
        current.includes(type)
          ? current.filter((selected) => selected !== type)
          : ALL_FEED_TYPES.filter((candidate) => candidate === type || current.includes(candidate)),
      ),
    reset: () => setTypes(ALL_FEED_TYPES),
  };
}
