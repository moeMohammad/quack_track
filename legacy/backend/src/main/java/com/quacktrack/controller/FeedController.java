package com.quacktrack.controller;

import com.quacktrack.dto.request.CreatePostRequest;
import com.quacktrack.dto.response.FeedItemResponse;
import com.quacktrack.dto.response.PagedResponse;
import com.quacktrack.security.SessionPrincipal;
import com.quacktrack.service.FeedService;
import com.quacktrack.service.PostService;
import java.util.UUID;
import org.springframework.http.HttpStatus;
import org.springframework.http.ResponseEntity;
import org.springframework.security.core.Authentication;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;
import org.springframework.web.server.ResponseStatusException;

@RestController
@RequestMapping("/api/feed")
public class FeedController {

    private final FeedService feedService;
    private final PostService postService;

    public FeedController(FeedService feedService, PostService postService) {
        this.feedService = feedService;
        this.postService = postService;
    }

    @GetMapping
    public PagedResponse<FeedItemResponse> getFeed(
            @RequestParam(value = "scope", defaultValue = "following") String scope,
            @RequestParam(value = "page", defaultValue = "0") int page,
            @RequestParam(value = "size", defaultValue = "20") int size,
            @RequestParam(value = "types", required = false) String types,
            Authentication authentication
    ) {
        return feedService.feed(viewerIdOrNull(authentication), scope, page, size, types);
    }

    @PostMapping
    public ResponseEntity<FeedItemResponse> createPost(
            @RequestBody CreatePostRequest request,
            Authentication authentication
    ) {
        FeedItemResponse created = postService.createPost(requireViewerId(authentication), request.body());
        return ResponseEntity.status(HttpStatus.CREATED).body(created);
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
