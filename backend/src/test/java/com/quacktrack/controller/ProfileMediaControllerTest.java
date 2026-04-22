package com.quacktrack.controller;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.when;

import com.quacktrack.dto.request.CompleteProfileMediaUploadRequest;
import com.quacktrack.dto.request.CreateProfileMediaUploadRequest;
import com.quacktrack.dto.response.AuthUserResponse;
import com.quacktrack.dto.response.ProfileMediaUploadResponse;
import com.quacktrack.entity.UserEntity;
import com.quacktrack.security.SessionPrincipal;
import com.quacktrack.service.AuthService;
import com.quacktrack.service.ProfileMediaService;
import java.util.Map;
import java.util.UUID;
import org.junit.jupiter.api.Test;
import org.springframework.http.HttpStatus;
import org.springframework.security.authentication.UsernamePasswordAuthenticationToken;
import org.springframework.web.server.ResponseStatusException;

class ProfileMediaControllerTest {

    @Test
    void createUploadReturnsPresignedPayloadForAuthenticatedUser() {
        ProfileMediaService profileMediaService = mock(ProfileMediaService.class);
        AuthService authService = mock(AuthService.class);
        ProfileMediaController controller = new ProfileMediaController(profileMediaService, authService);
        SessionPrincipal principal = new SessionPrincipal(
                UUID.fromString("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb"),
                "duck@example.com",
                "duckfan",
                "",
                null,
                null
        );

        when(profileMediaService.createUpload(
                UUID.fromString("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb"),
                "avatar",
                "image/webp",
                120_000L
        )).thenReturn(new ProfileMediaUploadResponse(
                "users/bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb/profile/avatar/aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa.webp",
                "https://cdn.quacktrack.test/users/bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb/profile/avatar/aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa.webp",
                "https://upload.quacktrack.test/avatar",
                Map.of("Content-Type", "image/webp")
        ));

        ProfileMediaUploadResponse response = controller.createUpload(
                new UsernamePasswordAuthenticationToken(principal, null),
                new CreateProfileMediaUploadRequest("avatar", "image/webp", 120_000L)
        );

        assertEquals("https://upload.quacktrack.test/avatar", response.uploadUrl());
        assertEquals("image/webp", response.uploadHeaders().get("Content-Type"));
    }

    @Test
    void completeUploadReturnsUpdatedAuthUser() {
        ProfileMediaService profileMediaService = mock(ProfileMediaService.class);
        AuthService authService = mock(AuthService.class);
        ProfileMediaController controller = new ProfileMediaController(profileMediaService, authService);
        SessionPrincipal principal = new SessionPrincipal(
                UUID.fromString("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb"),
                "duck@example.com",
                "duckfan",
                "",
                null,
                null
        );

        UserEntity updatedUser = new UserEntity(
                "duck@example.com",
                "duckfan",
                "",
                "https://cdn.quacktrack.test/users/bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb/profile/avatar/aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa.webp",
                null
        );

        when(profileMediaService.completeUpload(
                UUID.fromString("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb"),
                "avatar",
                "users/bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb/profile/avatar/aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa.webp"
        )).thenReturn(updatedUser);
        when(authService.toResponse(updatedUser)).thenReturn(new AuthUserResponse(
                UUID.fromString("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb"),
                "duck@example.com",
                "duckfan",
                "",
                "https://cdn.quacktrack.test/users/bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb/profile/avatar/aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa.webp",
                null
        ));

        AuthUserResponse response = controller.completeUpload(
                new UsernamePasswordAuthenticationToken(principal, null),
                new CompleteProfileMediaUploadRequest(
                        "avatar",
                        "users/bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb/profile/avatar/aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa.webp"
                )
        );

        assertEquals(
                "https://cdn.quacktrack.test/users/bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb/profile/avatar/aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa.webp",
                response.avatarUrl()
        );
    }

    @Test
    void createUploadRejectsMissingPrincipal() {
        ProfileMediaController controller = new ProfileMediaController(mock(ProfileMediaService.class), mock(AuthService.class));

        ResponseStatusException error = assertThrows(
                ResponseStatusException.class,
                () -> controller.createUpload(null, new CreateProfileMediaUploadRequest("avatar", "image/webp", 120_000L))
        );

        assertEquals(HttpStatus.UNAUTHORIZED, error.getStatusCode());
    }
}
