import { ALL_FEED_TYPES, type FeedType } from './api';

export function isAllFeedTypesSelected(types: readonly FeedType[]) {
  return ALL_FEED_TYPES.every((type) => types.includes(type)) && types.length === ALL_FEED_TYPES.length;
}
