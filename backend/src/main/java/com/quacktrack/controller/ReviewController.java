package com.quacktrack.controller;

import com.quacktrack.dto.request.CreateReviewRequest;
import com.quacktrack.dto.request.ReviewVoteRequest;
import com.quacktrack.dto.response.PagedResponse;
import com.quacktrack.dto.response.ReviewResponse;
import com.quacktrack.security.SessionPrincipal;
import com.quacktrack.service.ReviewService;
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

    public ReviewController(ReviewService reviewService) {
        this.reviewService = reviewService;
    }

    @GetMapping("/media/{mediaType}/{tmdbId}/reviews")
    public PagedResponse<ReviewResponse> listReviews(
            @PathVariable String mediaType,
            @PathVariable long tmdbId,
            @RequestParam(value = "target", defaultValue = "media") String target,
            @RequestParam(value = "season", required = false) Integer season,
            @RequestParam(value = "episode", required = false) Integer episode,
            @RequestParam(value = "sort", defaultValue = "top") String sort,
            @RequestParam(value = "page", defaultValue = "0") int page,
            @RequestParam(value = "size", defaultValue = "20") int size,
            Authentication authentication
    ) {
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

    @PutMapping("/media/{mediaType}/{tmdbId}/reviews")
    public ReviewResponse upsertReview(
            @PathVariable String mediaType,
            @PathVariable long tmdbId,
            @RequestParam(value = "target", defaultValue = "media") String target,
            @RequestParam(value = "season", required = false) Integer season,
            @RequestParam(value = "episode", required = false) Integer episode,
            @RequestBody CreateReviewRequest request,
            Authentication authentication
    ) {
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

    @DeleteMapping("/reviews/{reviewId}")
    public ResponseEntity<Void> deleteReview(@PathVariable UUID reviewId, Authentication authentication) {
        reviewService.deleteReview(requireViewerId(authentication), reviewId);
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
        UUID viewerId = viewerIdOrNull(authentication);
        if (viewerId == null) {
            throw new ResponseStatusException(HttpStatus.UNAUTHORIZED, "Authentication required");
        }
        return viewerId;
    }
}
