package com.quacktrack.controller;

import com.quacktrack.dto.response.LibraryItemDetailResponse;
import com.quacktrack.dto.response.CollectionDetailResponse;
import com.quacktrack.dto.response.CollectionSummaryResponse;
import com.quacktrack.dto.response.LibraryStatusCountsResponse;
import com.quacktrack.dto.response.PagedResponse;
import com.quacktrack.dto.response.ReviewResponse;
import com.quacktrack.dto.response.UserProfileResponse;
import com.quacktrack.dto.response.UserSummaryResponse;
import com.quacktrack.entity.UserEntity;
import com.quacktrack.entity.enums.LibraryStatus;
import com.quacktrack.entity.enums.MediaKind;
import com.quacktrack.repository.UserRepository;
import com.quacktrack.security.SessionPrincipal;
import com.quacktrack.service.CollectionService;
import com.quacktrack.service.LibraryService;
import com.quacktrack.service.ReviewService;
import com.quacktrack.service.UserProfileService;
import java.util.List;
import java.util.UUID;
import org.springframework.http.HttpStatus;
import org.springframework.security.core.Authentication;
import org.springframework.web.bind.annotation.DeleteMapping;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;
import org.springframework.web.server.ResponseStatusException;

@RestController
@RequestMapping("/api/users")
public class UserController {

    private final UserProfileService userProfileService;
    private final LibraryService libraryService;
    private final ReviewService reviewService;
    private final UserRepository userRepository;
    private final CollectionService collectionService;

    public UserController(
            UserProfileService userProfileService,
            LibraryService libraryService,
            ReviewService reviewService,
            UserRepository userRepository,
            CollectionService collectionService
    ) {
        this.userProfileService = userProfileService;
        this.libraryService = libraryService;
        this.reviewService = reviewService;
        this.userRepository = userRepository;
        this.collectionService = collectionService;
    }

    @GetMapping
    public List<UserSummaryResponse> searchUsers(@RequestParam("q") String query) {
        return userProfileService.searchUsers(query);
    }

    @GetMapping("/{username}")
    public UserProfileResponse getProfile(@PathVariable String username, Authentication authentication) {
        return userProfileService.getProfile(username, viewerIdOrNull(authentication));
    }

    @GetMapping("/{username}/following")
    public List<UserSummaryResponse> getFollowing(@PathVariable String username) {
        return userProfileService.listFollowing(username);
    }

    @GetMapping("/{username}/followers")
    public List<UserSummaryResponse> getFollowers(@PathVariable String username) {
        return userProfileService.listFollowers(username);
    }

    @GetMapping("/{username}/reviews")
    public PagedResponse<ReviewResponse> getReviews(
            @PathVariable String username,
            @RequestParam(value = "page", defaultValue = "0") int page,
            @RequestParam(value = "size", defaultValue = "20") int size,
            Authentication authentication
    ) {
        return reviewService.listUserReviews(viewerIdOrNull(authentication), username, page, size);
    }

    @GetMapping("/{username}/collections")
    public List<CollectionSummaryResponse> getCollections(
            @PathVariable String username,
            Authentication authentication
    ) {
        return collectionService.listUserCollections(username, viewerIdOrNull(authentication));
    }

    @GetMapping("/{username}/collections/{slug}")
    public CollectionDetailResponse getCollection(
            @PathVariable String username,
            @PathVariable String slug,
            Authentication authentication
    ) {
        return collectionService.getUserCollection(username, slug, viewerIdOrNull(authentication));
    }

    @PostMapping("/{username}/follow")
    public UserProfileResponse follow(@PathVariable String username, Authentication authentication) {
        return userProfileService.follow(username, requireViewerId(authentication));
    }

    @DeleteMapping("/{username}/follow")
    public UserProfileResponse unfollow(@PathVariable String username, Authentication authentication) {
        return userProfileService.unfollow(username, requireViewerId(authentication));
    }

    @GetMapping("/{username}/library")
    public List<LibraryItemDetailResponse> getUserLibrary(
            @PathVariable String username,
            @RequestParam(value = "mediaType", required = false) String mediaType,
            @RequestParam(value = "status", required = false) String status
    ) {
        UserEntity user = findActiveUser(username);
        MediaKind kind = parseMediaKind(mediaType);
        LibraryStatus libraryStatus = parseLibraryStatus(status);
        return libraryService.listForUser(user.getId(), kind, libraryStatus);
    }

    @GetMapping("/{username}/library/counts")
    public LibraryStatusCountsResponse getUserLibraryCounts(
            @PathVariable String username,
            @RequestParam("mediaType") String mediaType
    ) {
        UserEntity user = findActiveUser(username);
        return libraryService.countsForUser(user.getId(), parseRequiredMediaKind(mediaType));
    }

    @GetMapping("/{username}/library/page")
    public PagedResponse<LibraryItemDetailResponse> getUserLibraryPage(
            @PathVariable String username,
            @RequestParam("mediaType") String mediaType,
            @RequestParam("status") String status,
            @RequestParam(value = "page", defaultValue = "0") int page,
            @RequestParam(value = "size", defaultValue = "50") int size,
            @RequestParam(value = "sort", defaultValue = "default") String sort,
            @RequestParam(value = "direction", defaultValue = "desc") String direction
    ) {
        UserEntity user = findActiveUser(username);
        return libraryService.pageForUser(
                user.getId(),
                parseRequiredMediaKind(mediaType),
                parseRequiredLibraryStatus(status),
                sort,
                direction,
                page,
                size
        );
    }

    private UserEntity findActiveUser(String username) {
        UserEntity user = userRepository.findByUsernameIgnoreCase(username)
                .orElseThrow(() -> new ResponseStatusException(HttpStatus.NOT_FOUND, "User not found"));
        if (!user.isActive()) {
            throw new ResponseStatusException(HttpStatus.NOT_FOUND, "User not found");
        }
        return user;
    }

    private MediaKind parseRequiredMediaKind(String raw) {
        MediaKind kind = parseMediaKind(raw);
        if (kind == null) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "mediaType is required");
        }
        return kind;
    }

    private LibraryStatus parseRequiredLibraryStatus(String raw) {
        LibraryStatus status = parseLibraryStatus(raw);
        if (status == null) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "status is required");
        }
        return status;
    }

    private MediaKind parseMediaKind(String raw) {
        if (raw == null || raw.isBlank()) return null;
        try {
            return MediaKind.fromString(raw);
        } catch (IllegalArgumentException ex) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "Unsupported mediaType: " + raw);
        }
    }

    private LibraryStatus parseLibraryStatus(String raw) {
        if (raw == null || raw.isBlank()) return null;
        try {
            return LibraryStatus.fromString(raw);
        } catch (IllegalArgumentException ex) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "Unsupported status: " + raw);
        }
    }

    private UUID viewerIdOrNull(Authentication authentication) {
        if (authentication != null && authentication.getPrincipal() instanceof SessionPrincipal principal) {
            return principal.userId();
        }
        return null;
    }

    private UUID requireViewerId(Authentication authentication) {
        if (authentication == null || !(authentication.getPrincipal() instanceof SessionPrincipal principal)) {
            throw new ResponseStatusException(HttpStatus.UNAUTHORIZED, "Authentication required");
        }
        return principal.userId();
    }
}
