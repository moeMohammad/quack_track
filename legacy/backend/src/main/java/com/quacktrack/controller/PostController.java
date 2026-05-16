package com.quacktrack.controller;

import com.quacktrack.dto.request.CreateCommentRequest;
import com.quacktrack.dto.request.ModerationActionRequest;
import com.quacktrack.dto.response.FeedItemResponse;
import com.quacktrack.dto.response.PagedResponse;
import com.quacktrack.dto.response.PostCommentResponse;
import com.quacktrack.security.SessionPrincipal;
import com.quacktrack.service.ModerationService;
import com.quacktrack.service.PostEngagementService;
import jakarta.validation.Valid;
import java.util.UUID;
import org.springframework.http.HttpStatus;
import org.springframework.http.ResponseEntity;
import org.springframework.security.core.Authentication;
import org.springframework.web.bind.annotation.DeleteMapping;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PatchMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.PutMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;
import org.springframework.web.server.ResponseStatusException;

@RestController
@RequestMapping("/api/posts")
public class PostController {

    private final PostEngagementService postEngagementService;
    private final ModerationService moderationService;

    public PostController(PostEngagementService postEngagementService, ModerationService moderationService) {
        this.postEngagementService = postEngagementService;
        this.moderationService = moderationService;
    }

    @GetMapping("/{postId}")
    public FeedItemResponse getPost(@PathVariable UUID postId, Authentication authentication) {
        return postEngagementService.getPost(viewerIdOrNull(authentication), postId);
    }

    @PutMapping("/{postId}/like")
    public FeedItemResponse likePost(@PathVariable UUID postId, Authentication authentication) {
        return postEngagementService.likePost(requireViewerId(authentication), postId);
    }

    @DeleteMapping("/{postId}/like")
    public FeedItemResponse unlikePost(@PathVariable UUID postId, Authentication authentication) {
        return postEngagementService.unlikePost(requireViewerId(authentication), postId);
    }

    @DeleteMapping("/{postId}")
    public ResponseEntity<Void> deletePost(
            @PathVariable UUID postId,
            @Valid @RequestBody ModerationActionRequest request,
            Authentication authentication
    ) {
        SessionPrincipal principal = requirePrincipal(authentication);
        moderationService.deletePost(
                principal.userId(),
                principal.role(),
                postId,
                request.reason(),
                Boolean.TRUE.equals(request.warnUser())
        );
        return ResponseEntity.noContent().build();
    }

    @GetMapping("/{postId}/comments")
    public PagedResponse<PostCommentResponse> listComments(
            @PathVariable UUID postId,
            @RequestParam(value = "page", defaultValue = "0") int page,
            @RequestParam(value = "size", defaultValue = "20") int size,
            @RequestParam(value = "sort", defaultValue = "oldest") String sort
    ) {
        return postEngagementService.listComments(postId, page, size, sort);
    }

    @PostMapping("/{postId}/comments")
    public ResponseEntity<PostCommentResponse> createComment(
            @PathVariable UUID postId,
            @RequestBody CreateCommentRequest request,
            Authentication authentication
    ) {
        PostCommentResponse created = postEngagementService.createComment(
                requireViewerId(authentication),
                postId,
                request.body(),
                request.parentCommentId()
        );
        return ResponseEntity.status(HttpStatus.CREATED).body(created);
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
