package com.quacktrack.dto.response;

import java.time.OffsetDateTime;
import java.util.List;

public record BrowseRecommendationsResponse(
        OffsetDateTime generatedAt,
        List<RecommendationItemResponse> recommendedForYou,
        List<RecommendationItemResponse> peopleYouFollowWatched
) {
}
