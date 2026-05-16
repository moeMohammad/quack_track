package com.quacktrack.controller;

import com.quacktrack.dto.request.CompleteProfileMediaUploadRequest;
import com.quacktrack.dto.request.CreateProfileMediaUploadRequest;
import com.quacktrack.dto.response.AuthUserResponse;
import com.quacktrack.dto.response.ProfileMediaUploadResponse;
import com.quacktrack.entity.UserEntity;
import com.quacktrack.security.SessionPrincipal;
import com.quacktrack.service.AuthService;
import com.quacktrack.service.ProfileMediaService;
import jakarta.validation.Valid;
import org.springframework.http.HttpStatus;
import org.springframework.security.core.Authentication;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;
import org.springframework.web.server.ResponseStatusException;

@RestController
@RequestMapping("/api/profile-media")
public class ProfileMediaController {

    private final ProfileMediaService profileMediaService;
    private final AuthService authService;

    public ProfileMediaController(ProfileMediaService profileMediaService, AuthService authService) {
        this.profileMediaService = profileMediaService;
        this.authService = authService;
    }

    @PostMapping("/upload")
    public ProfileMediaUploadResponse createUpload(
            Authentication authentication,
            @Valid @RequestBody CreateProfileMediaUploadRequest request
    ) {
        SessionPrincipal principal = requirePrincipal(authentication);
        return profileMediaService.createUpload(principal.userId(), request.slot(), request.contentType(), request.fileSize());
    }

    @PostMapping("/complete")
    public AuthUserResponse completeUpload(
            Authentication authentication,
            @Valid @RequestBody CompleteProfileMediaUploadRequest request
    ) {
        SessionPrincipal principal = requirePrincipal(authentication);
        UserEntity updatedUser = profileMediaService.completeUpload(principal.userId(), request.slot(), request.objectKey());
        return authService.toResponse(updatedUser);
    }

    private SessionPrincipal requirePrincipal(Authentication authentication) {
        if (authentication == null || !(authentication.getPrincipal() instanceof SessionPrincipal principal)) {
            throw new ResponseStatusException(HttpStatus.UNAUTHORIZED, "Authentication required");
        }
        return principal;
    }
}
