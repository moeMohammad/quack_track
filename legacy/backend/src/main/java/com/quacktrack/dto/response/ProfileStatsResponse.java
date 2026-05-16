package com.quacktrack.dto.response;

public record ProfileStatsResponse(
        long totalShows,
        long totalMovies,
        long episodesWatched,
        Double meanScore,
        double daysWatched,
        long watchingCount,
        long completedCount,
        long planningCount,
        long pausedCount,
        long droppedCount,
        long reviewsWritten
) {
    public static ProfileStatsResponse empty() {
        return new ProfileStatsResponse(0, 0, 0, null, 0.0, 0, 0, 0, 0, 0, 0);
    }
}
