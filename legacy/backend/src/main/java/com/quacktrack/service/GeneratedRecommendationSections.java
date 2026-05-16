package com.quacktrack.service;

import java.util.List;

record GeneratedRecommendationSections(
        List<CacheRecommendationItem> personal,
        List<CacheRecommendationItem> social
) {
}
