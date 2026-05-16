package com.quacktrack.service;

import java.util.List;

interface RecommendationCandidateProvider {

    List<CandidateItem> discover(String mediaType, String genreName);
}
