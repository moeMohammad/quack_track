package com.quacktrack.controller;

import com.quacktrack.dto.request.RecommendationEventRequest;
import com.quacktrack.dto.response.BrowseRecommendationsResponse;
import com.quacktrack.security.SessionPrincipal;
import com.quacktrack.service.RecommendationFeedbackEvent;
import com.quacktrack.service.RecommendationFeedbackService;
import com.quacktrack.service.RecommendationService;
import java.util.Map;
import java.util.UUID;
import org.springframework.http.HttpStatus;
import org.springframework.security.core.Authentication;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.ResponseStatus;
import org.springframework.web.bind.annotation.RestController;
import org.springframework.web.server.ResponseStatusException;

@RestController
@RequestMapping("/api/recommendations")
public class RecommendationController {

    private final RecommendationService recommendationService;
    private final RecommendationFeedbackService feedbackService;

    public RecommendationController(
            RecommendationService recommendationService,
            RecommendationFeedbackService feedbackService
    ) {
        this.recommendationService = recommendationService;
        this.feedbackService = feedbackService;
    }

    @GetMapping("/browse")
    public BrowseRecommendationsResponse browse(Authentication authentication) {
        return recommendationService.browseRecommendations(requireUserId(authentication));
    }

    @PostMapping("/events")
    @ResponseStatus(HttpStatus.NO_CONTENT)
    public void recordEvent(@RequestBody RecommendationEventRequest request, Authentication authentication) {
        feedbackService.recordEvent(requireUserId(authentication), new RecommendationFeedbackEvent(
                request.eventType(),
                request.mediaType(),
                request.mediaVariant(),
                request.tmdbId() == null ? 0L : request.tmdbId(),
                request.section(),
                request.rank(),
                request.reasonCode(),
                request.requestId(),
                request.metadata() == null ? Map.of() : request.metadata()
        ));
    }

    private UUID requireUserId(Authentication authentication) {
        if (authentication == null || !(authentication.getPrincipal() instanceof SessionPrincipal principal)) {
            throw new ResponseStatusException(HttpStatus.UNAUTHORIZED, "Authentication required");
        }
        return principal.userId();
    }
}
