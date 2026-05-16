package com.quacktrack.service;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertNull;
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.verifyNoInteractions;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

import com.quacktrack.config.ProfileMediaProperties;
import com.quacktrack.dto.response.ProfileMediaUploadResponse;
import com.quacktrack.entity.UserEntity;
import com.quacktrack.repository.UserRepository;
import java.net.URI;
import java.time.Duration;
import java.util.Map;
import java.util.Optional;
import java.util.UUID;
import org.junit.jupiter.api.Test;
import org.springframework.test.util.ReflectionTestUtils;
import org.springframework.web.server.ResponseStatusException;

class ProfileMediaServiceTest {

    @Test
    void createUploadBuildsManagedAvatarKeyAndPublicUrl() {
        UserRepository userRepository = mock(UserRepository.class);
        RecordingStorageClient storageClient = new RecordingStorageClient();
        ProfileMediaService service = new ProfileMediaService(
                userRepository,
                storageClient,
                properties(),
                () -> UUID.fromString("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa")
        );

        UUID userId = UUID.fromString("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb");

        ProfileMediaUploadResponse response = service.createUpload(userId, "avatar", "image/webp", 128_000L);

        assertEquals(
                "users/bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb/profile/avatar/aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa.webp",
                response.objectKey()
        );
        assertEquals(
                "https://cdn.quacktrack.test/users/bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb/profile/avatar/aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa.webp",
                response.publicUrl()
        );
        assertEquals("https://upload.quacktrack.test/avatar", response.uploadUrl());
        assertEquals(Map.of("Content-Type", "image/webp"), response.uploadHeaders());
        assertEquals("users/bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb/profile/avatar/aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa.webp", storageClient.lastObjectKey);
        assertEquals("image/webp", storageClient.lastContentType);
        assertEquals(Duration.ofSeconds(600), storageClient.lastExpiry);
    }

    @Test
    void createUploadAcceptsPngCanvasFallbackWithMatchingExtensionAndHeaders() {
        UserRepository userRepository = mock(UserRepository.class);
        RecordingStorageClient storageClient = new RecordingStorageClient();
        ProfileMediaService service = new ProfileMediaService(
                userRepository,
                storageClient,
                properties(),
                () -> UUID.fromString("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa")
        );

        UUID userId = UUID.fromString("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb");

        ProfileMediaUploadResponse response = service.createUpload(userId, "avatar", "image/png", 128_000L);

        assertEquals(
                "users/bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb/profile/avatar/aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa.png",
                response.objectKey()
        );
        assertEquals(
                "https://cdn.quacktrack.test/users/bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb/profile/avatar/aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa.png",
                response.publicUrl()
        );
        assertEquals(Map.of("Content-Type", "image/png"), response.uploadHeaders());
        assertEquals("users/bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb/profile/avatar/aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa.png", storageClient.lastObjectKey);
        assertEquals("image/png", storageClient.lastContentType);
    }

    @Test
    void createUploadRejectsUnsupportedProfileMediaType() {
        UserRepository userRepository = mock(UserRepository.class);
        RecordingStorageClient storageClient = new RecordingStorageClient();
        ProfileMediaService service = new ProfileMediaService(
                userRepository,
                storageClient,
                properties(),
                UUID::randomUUID
        );

        ResponseStatusException error = assertThrows(
                ResponseStatusException.class,
                () -> service.createUpload(UUID.randomUUID(), "avatar", "image/gif", 128_000L)
        );

        assertEquals("Profile media uploads must use image/webp, image/png, or image/jpeg", error.getReason());
        verifyNoInteractions(userRepository);
    }

    @Test
    void createUploadRejectsOversizeBanner() {
        UserRepository userRepository = mock(UserRepository.class);
        RecordingStorageClient storageClient = new RecordingStorageClient();
        ProfileMediaService service = new ProfileMediaService(
                userRepository,
                storageClient,
                properties(),
                UUID::randomUUID
        );

        ResponseStatusException error = assertThrows(
                ResponseStatusException.class,
                () -> service.createUpload(UUID.randomUUID(), "banner", "image/webp", 6_000_000L)
        );

        assertEquals("Banner images must be 5242880 bytes or smaller", error.getReason());
        verifyNoInteractions(userRepository);
    }

    @Test
    void completeUploadRejectsObjectKeyOutsideCurrentUsersSlotNamespace() {
        UserRepository userRepository = mock(UserRepository.class);
        RecordingStorageClient storageClient = new RecordingStorageClient();
        ProfileMediaService service = new ProfileMediaService(
                userRepository,
                storageClient,
                properties(),
                UUID::randomUUID
        );

        UserEntity user = new UserEntity("duck@example.com", "duckfan", "", null, null);
        ReflectionTestUtils.setField(user, "id", UUID.fromString("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb"));
        when(userRepository.findById(UUID.fromString("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb"))).thenReturn(Optional.of(user));

        ResponseStatusException error = assertThrows(
                ResponseStatusException.class,
                () -> service.completeUpload(
                        UUID.fromString("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb"),
                        "avatar",
                        "users/cccccccc-cccc-cccc-cccc-cccccccccccc/profile/avatar/aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa.webp"
                )
        );

        assertEquals("Upload key is not valid for this profile media slot", error.getReason());
        assertNull(storageClient.lastObjectKey);
    }

    @Test
    void completeUploadAcceptsPngCanvasFallbackWhenMetadataMatches() {
        UserRepository userRepository = mock(UserRepository.class);
        RecordingStorageClient storageClient = new RecordingStorageClient();
        storageClient.objectMetadata = Optional.of(new ProfileMediaStorageClient.ObjectMetadata("image/png", 128_000L));
        ProfileMediaService service = new ProfileMediaService(
                userRepository,
                storageClient,
                properties(),
                UUID::randomUUID
        );

        UUID userId = UUID.fromString("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb");
        UserEntity user = new UserEntity("duck@example.com", "duckfan", "", null, null);
        ReflectionTestUtils.setField(user, "id", userId);
        when(userRepository.findById(userId)).thenReturn(Optional.of(user));
        when(userRepository.save(user)).thenReturn(user);

        UserEntity updated = service.completeUpload(
                userId,
                "avatar",
                "users/bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb/profile/avatar/aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa.png"
        );

        assertEquals(
                "https://cdn.quacktrack.test/users/bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb/profile/avatar/aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa.png",
                updated.getAvatarUrl()
        );
        verify(userRepository).save(user);
    }

    @Test
    void completeUploadReplacesManagedAvatarAndDeletesPreviousManagedObject() {
        UserRepository userRepository = mock(UserRepository.class);
        RecordingStorageClient storageClient = new RecordingStorageClient();
        ProfileMediaService service = new ProfileMediaService(
                userRepository,
                storageClient,
                properties(),
                UUID::randomUUID
        );

        UUID userId = UUID.fromString("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb");
        UserEntity user = new UserEntity(
                "duck@example.com",
                "duckfan",
                "",
                "https://cdn.quacktrack.test/users/bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb/profile/avatar/11111111-1111-1111-1111-111111111111.webp",
                null
        );
        ReflectionTestUtils.setField(user, "id", userId);

        when(userRepository.findById(userId)).thenReturn(Optional.of(user));
        when(userRepository.save(user)).thenReturn(user);

        UserEntity updated = service.completeUpload(
                userId,
                "avatar",
                "users/bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb/profile/avatar/aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa.webp"
        );

        assertEquals(
                "https://cdn.quacktrack.test/users/bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb/profile/avatar/aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa.webp",
                updated.getAvatarUrl()
        );
        assertEquals(
                "users/bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb/profile/avatar/11111111-1111-1111-1111-111111111111.webp",
                storageClient.deletedObjectKey
        );
        verify(userRepository).save(user);
    }

    @Test
    void completeUploadRejectsMissingUploadedObject() {
        UserRepository userRepository = mock(UserRepository.class);
        RecordingStorageClient storageClient = new RecordingStorageClient();
        storageClient.objectMetadata = Optional.empty();
        ProfileMediaService service = new ProfileMediaService(
                userRepository,
                storageClient,
                properties(),
                UUID::randomUUID
        );

        UUID userId = UUID.fromString("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb");
        UserEntity user = new UserEntity("duck@example.com", "duckfan", "", null, null);
        ReflectionTestUtils.setField(user, "id", userId);
        when(userRepository.findById(userId)).thenReturn(Optional.of(user));

        ResponseStatusException error = assertThrows(
                ResponseStatusException.class,
                () -> service.completeUpload(
                        userId,
                        "avatar",
                        "users/bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb/profile/avatar/aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa.webp"
                )
        );

        assertEquals("Uploaded profile media was not found", error.getReason());
        verify(userRepository, org.mockito.Mockito.never()).save(user);
    }

    @Test
    void completeUploadRejectsObjectWithUnexpectedMetadata() {
        UserRepository userRepository = mock(UserRepository.class);
        RecordingStorageClient storageClient = new RecordingStorageClient();
        storageClient.objectMetadata = Optional.of(new ProfileMediaStorageClient.ObjectMetadata("text/html", 128_000L));
        ProfileMediaService service = new ProfileMediaService(
                userRepository,
                storageClient,
                properties(),
                UUID::randomUUID
        );

        UUID userId = UUID.fromString("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb");
        UserEntity user = new UserEntity("duck@example.com", "duckfan", "", null, null);
        ReflectionTestUtils.setField(user, "id", userId);
        when(userRepository.findById(userId)).thenReturn(Optional.of(user));

        ResponseStatusException error = assertThrows(
                ResponseStatusException.class,
                () -> service.completeUpload(
                        userId,
                        "avatar",
                        "users/bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb/profile/avatar/aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa.webp"
                )
        );

        assertEquals("Uploaded profile media metadata is invalid", error.getReason());
        verify(userRepository, org.mockito.Mockito.never()).save(user);
    }

    @Test
    void deleteManagedProfileMediaDeletesAvatarAndBannerObjects() {
        UserRepository userRepository = mock(UserRepository.class);
        RecordingStorageClient storageClient = new RecordingStorageClient();
        ProfileMediaService service = new ProfileMediaService(
                userRepository,
                storageClient,
                properties(),
                UUID::randomUUID
        );

        UserEntity user = new UserEntity(
                "duck@example.com",
                "duckfan",
                "",
                "https://cdn.quacktrack.test/users/bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb/profile/avatar/11111111-1111-1111-1111-111111111111.webp",
                "https://cdn.quacktrack.test/users/bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb/profile/banner/22222222-2222-2222-2222-222222222222.webp"
        );

        service.deleteManagedProfileMedia(user);

        assertEquals(java.util.List.of(
                "users/bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb/profile/avatar/11111111-1111-1111-1111-111111111111.webp",
                "users/bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb/profile/banner/22222222-2222-2222-2222-222222222222.webp"
        ), storageClient.deletedObjectKeys);
    }

    private ProfileMediaProperties properties() {
        return new ProfileMediaProperties(
                new ProfileMediaProperties.R2Properties(
                        "https://example.r2.cloudflarestorage.com",
                        "auto",
                        "quack-track-media",
                        "key-id",
                        "secret"
                ),
                "https://cdn.quacktrack.test",
                600,
                2_097_152,
                5_242_880
        );
    }

    private static final class RecordingStorageClient implements ProfileMediaStorageClient {
        private String lastObjectKey;
        private String lastContentType;
        private Duration lastExpiry;
        private String deletedObjectKey;
        private java.util.List<String> deletedObjectKeys = new java.util.ArrayList<>();
        private Optional<ProfileMediaStorageClient.ObjectMetadata> objectMetadata =
                Optional.of(new ProfileMediaStorageClient.ObjectMetadata("image/webp", 128_000L));

        @Override
        public URI createPresignedUploadUrl(String objectKey, String contentType, Duration expiry) {
            lastObjectKey = objectKey;
            lastContentType = contentType;
            lastExpiry = expiry;
            return URI.create("https://upload.quacktrack.test/avatar");
        }

        @Override
        public void deleteObject(String objectKey) {
            deletedObjectKey = objectKey;
            deletedObjectKeys.add(objectKey);
        }

        @Override
        public Optional<ProfileMediaStorageClient.ObjectMetadata> objectMetadata(String objectKey) {
            lastObjectKey = objectKey;
            return objectMetadata;
        }
    }
}
