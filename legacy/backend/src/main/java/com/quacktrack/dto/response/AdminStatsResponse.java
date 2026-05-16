package com.quacktrack.dto.response;

import java.util.List;

public record AdminStatsResponse(
        String period,
        AdminMetricCountsResponse counts,
        List<AdminTopMediaResponse> mostReviewedShows,
        List<AdminTopMediaResponse> mostReviewedMovies,
        List<AdminTopMediaResponse> mostFavoritedShows,
        List<AdminTopMediaResponse> mostFavoritedMovies,
        List<AdminTopMediaResponse> mostPostedMedia,
        List<AdminTopUserResponse> mostActiveUsers,
        List<AdminTopReportTargetResponse> highestReportTargets,
        AdminModerationSummaryResponse moderation
) {
}
