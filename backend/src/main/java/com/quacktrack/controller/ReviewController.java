package com.quacktrack.controller;

import com.quacktrack.dto.request.CreateReviewRequest;
import com.quacktrack.dto.request.ModerationActionRequest;
import com.quacktrack.dto.request.ReviewVoteRequest;
import com.quacktrack.dto.response.PagedResponse;
import com.quacktrack.dto.response.ReviewResponse;
import com.quacktrack.security.SessionPrincipal;
import com.quacktrack.service.ModerationService;
import com.quacktrack.service.ReviewService;
import jakarta.validation.Valid;
import java.util.UUID;
import org.springframework.http.HttpStatus;
import org.springframework.http.ResponseEntity;
import org.springframework.security.core.Authentication;
import org.springframework.web.bind.annotation.DeleteMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PutMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;
import org.springframework.web.server.ResponseStatusException;

@RestController
@RequestMapping("/api")
public class ReviewController {

    private final ReviewService reviewService;
    private final ModerationService moderationService;

    public ReviewController(ReviewService reviewService, ModerationService moderationService) {
        this.reviewService = reviewService;
        this.moderationService = moderationService;
    }

    @GetMapping("/media/{mediaType}/{tmdbId}/reviews")
    public PagedResponse<ReviewResponse> listReviews(
            @PathVariable String mediaType,
            @PathVariable long tmdbId,
            @RequestParam(value = "target", defaultValue = "media") String target,
            @RequestParam(value = "season", required = false) Integer season,
            @RequestParam(value = "episode", required = false) Integer episode,
            @RequestParam(value = "variant", defaultValue = "main") String variant,
            @RequestParam(value = "sort", defaultValue = "top") String sort,
            @RequestParam(value = "page", defaultValue = "0") int page,
            @RequestParam(value = "size", defaultValue = "20") int size,
            Authentication authentication
    ) {
        if (isMainVariant(variant)) {
            return reviewService.listReviews(
                    viewerIdOrNull(authentication),
                    mediaType,
                    tmdbId,
                    target,
                    season,
                    episode,
                    sort,
                    page,
                    size
            );
        }
        return reviewService.listReviews(
                viewerIdOrNull(authentication),
                mediaType,
                tmdbId,
                target,
                season,
                episode,
                sort,
                page,
                size,
                variant
        );
    }

    @PutMapping("/media/{mediaType}/{tmdbId}/reviews")
    public ReviewResponse upsertReview(
            @PathVariable String mediaType,
            @PathVariable long tmdbId,
            @RequestParam(value = "target", defaultValue = "media") String target,
            @RequestParam(value = "season", required = false) Integer season,
            @RequestParam(value = "episode", required = false) Integer episode,
            @RequestParam(value = "variant", defaultValue = "main") String variant,
            @RequestBody CreateReviewRequest request,
            Authentication authentication
    ) {
        if (isMainVariant(variant)) {
            return reviewService.upsertReview(
                    requireViewerId(authentication),
                    mediaType,
                    tmdbId,
                    target,
                    season,
                    episode,
                    request.body(),
                    request.sentiment()
            );
        }
        return reviewService.upsertReview(
                requireViewerId(authentication),
                mediaType,
                tmdbId,
                target,
                season,
                episode,
                request.body(),
                request.sentiment(),
                variant
        );
    }

    private boolean isMainVariant(String variant) {
        return variant == null || variant.isBlank() || "main".equalsIgnoreCase(variant);
    }

    @GetMapping("/reviews/{reviewId}")
    public ReviewResponse getReview(@PathVariable UUID reviewId, Authentication authentication) {
        return reviewService.getReview(viewerIdOrNull(authentication), reviewId);
    }

    @DeleteMapping("/reviews/{reviewId}")
    public ResponseEntity<Void> deleteReview(
            @PathVariable UUID reviewId,
            @Valid @RequestBody ModerationActionRequest request,
            Authentication authentication
    ) {
        SessionPrincipal principal = requirePrincipal(authentication);
        moderationService.deleteReview(
                principal.userId(),
                principal.role(),
                reviewId,
                request.reason(),
                Boolean.TRUE.equals(request.warnUser())
        );
        return ResponseEntity.noContent().build();
    }

    @PutMapping("/reviews/{reviewId}/vote")
    public ReviewResponse voteReview(
            @PathVariable UUID reviewId,
            @RequestBody ReviewVoteRequest request,
            Authentication authentication
    ) {
        return reviewService.voteReview(requireViewerId(authentication), reviewId, request.vote());
    }

    @DeleteMapping("/reviews/{reviewId}/vote")
    public ResponseEntity<Void> clearVote(@PathVariable UUID reviewId, Authentication authentication) {
        reviewService.clearVote(requireViewerId(authentication), reviewId);
        return ResponseEntity.noContent().build();
    }

    private UUID viewerIdOrNull(Authentication authentication) {
        if (authentication != null && authentication.getPrincipal() instanceof SessionPrincipal principal) {
            return principal.userId();
        }
        return null;
    }

    private UUID requireViewerId(Authentication authentication) {
        return requirePrincipal(authentication).userId();
    }

    private SessionPrincipal requirePrincipal(Authentication authentication) {
        if (authentication != null && authentication.getPrincipal() instanceof SessionPrincipal principal) {
            return principal;
        }
        throw new ResponseStatusException(HttpStatus.UNAUTHORIZED, "Authentication required");
    }
}
