package com.quacktrack.dto.response;

/**
 * Summarizes a user's current position so the UI can render a progress
 * affordance (the "mark next episode" button for TV, "mark completed"
 * button for movies).
 *
 * @param canAdvance    whether clicking the button will do something:
 *                      for TV, there is an aired, unwatched episode;
 *                      for movies, the title is released (and not already
 *                      completed)
 * @param lastWatched   the most recently watched (season, episode) for TV,
 *                      or null (always null for movies)
 */
public record NextEpisodeInfoResponse(
        boolean canAdvance,
        EpisodePosition lastWatched
) {
    public record EpisodePosition(int seasonNumber, int episodeNumber) {
    }
}
