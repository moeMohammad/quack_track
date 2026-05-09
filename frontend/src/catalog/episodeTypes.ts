const END_OF_SEASON_EPISODE_TYPES = new Set([
  'finale',
  'season finale',
  'series finale',
  'end of season',
]);

export function isEndOfSeasonEpisode(episodeType: string | null | undefined) {
  if (!episodeType) {
    return false;
  }

  const normalized = episodeType.trim().toLowerCase().replace(/[_-]+/g, ' ');
  return END_OF_SEASON_EPISODE_TYPES.has(normalized);
}
