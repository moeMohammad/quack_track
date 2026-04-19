package com.quacktrack.controller;

import com.quacktrack.dto.response.PagedResponse;
import com.quacktrack.dto.response.ReviewResponse;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

import java.util.List;

/**
 * Public stub endpoint for community reviews. Returns an empty page until
 * reviews are wired to persistence.
 */
@RestController
@RequestMapping("/api/media")
public class ReviewController {

    @GetMapping("/{mediaType}/{tmdbId}/reviews")
    public PagedResponse<ReviewResponse> listReviews(
            @PathVariable String mediaType,
            @PathVariable long tmdbId,
            @RequestParam(value = "page", defaultValue = "1") int page,
            @RequestParam(value = "size", defaultValue = "20") int size
    ) {
        return new PagedResponse<>(List.<ReviewResponse>of(), page, size, 0L, 0, true);
    }
}
