package com.quacktrack.controller;

import com.quacktrack.dto.response.FeedItemResponse;
import com.quacktrack.dto.response.PagedResponse;
import com.quacktrack.security.SessionPrincipal;
import com.quacktrack.service.FeedService;
import java.util.UUID;
import org.springframework.security.core.Authentication;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

@RestController
@RequestMapping("/api/feed")
public class FeedController {

    private final FeedService feedService;

    public FeedController(FeedService feedService) {
        this.feedService = feedService;
    }

    @GetMapping
    public PagedResponse<FeedItemResponse> getFeed(
            @RequestParam(value = "scope", defaultValue = "following") String scope,
            @RequestParam(value = "page", defaultValue = "0") int page,
            @RequestParam(value = "size", defaultValue = "20") int size,
            Authentication authentication
    ) {
        return feedService.feed(viewerIdOrNull(authentication), scope, page, size);
    }

    private UUID viewerIdOrNull(Authentication authentication) {
        if (authentication != null && authentication.getPrincipal() instanceof SessionPrincipal principal) {
            return principal.userId();
        }
        return null;
    }
}
