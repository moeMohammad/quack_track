package com.quacktrack.service;

import com.quacktrack.config.ProfileMediaProperties;
import com.quacktrack.dto.response.ProfileMediaUploadResponse;
import com.quacktrack.entity.UserEntity;
import com.quacktrack.repository.UserRepository;
import java.time.Duration;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Set;
import java.util.UUID;
import java.util.function.Supplier;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.web.server.ResponseStatusException;

@Service
public class ProfileMediaService {

    private static final List<ProfileMediaFormat> SUPPORTED_OUTPUT_FORMATS = List.of(
            new ProfileMediaFormat("image/webp", "webp"),
            new ProfileMediaFormat("image/png", "png"),
            new ProfileMediaFormat("image/jpeg", "jpg")
    );
    private static final String SUPPORTED_OUTPUT_TYPES_MESSAGE =
            "Profile media uploads must use image/webp, image/png, or image/jpeg";
    private static final Logger log = LoggerFactory.getLogger(ProfileMediaService.class);

    private final UserRepository userRepository;
    private final ProfileMediaStorageClient storageClient;
    private final ProfileMediaProperties properties;
    private final Supplier<UUID> keyGenerator;

    @Autowired
    public ProfileMediaService(
            UserRepository userRepository,
            ProfileMediaStorageClient storageClient,
            ProfileMediaProperties properties
    ) {
        this(userRepository, storageClient, properties, UUID::randomUUID);
    }

    ProfileMediaService(
            UserRepository userRepository,
            ProfileMediaStorageClient storageClient,
            ProfileMediaProperties properties,
            Supplier<UUID> keyGenerator
    ) {
        this.userRepository = userRepository;
        this.storageClient = storageClient;
        this.properties = properties;
        this.keyGenerator = keyGenerator;
    }

    public ProfileMediaUploadResponse createUpload(UUID userId, String slotValue, String contentType, long contentLength) {
        ProfileMediaSlot slot = ProfileMediaSlot.fromValue(slotValue);
        ProfileMediaFormat outputFormat = requireSupportedOutputFormat(contentType);
        requireFileSize(slot, contentLength);
        String publicBaseUrl = requirePublicBaseUrl();

        String objectKey = "users/" + userId + "/profile/" + slot.value() + "/" + keyGenerator.get() + "." + outputFormat.extension();
        Duration expiry = Duration.ofSeconds(properties.uploadExpirySeconds());
        String uploadUrl = storageClient.createPresignedUploadUrl(objectKey, outputFormat.contentType(), expiry).toString();

        return new ProfileMediaUploadResponse(
                objectKey,
                publicBaseUrl + "/" + objectKey,
                uploadUrl,
                Map.of("Content-Type", outputFormat.contentType())
        );
    }

    @Transactional
    public UserEntity completeUpload(UUID userId, String slotValue, String objectKey) {
        ProfileMediaSlot slot = ProfileMediaSlot.fromValue(slotValue);
        UserEntity user = userRepository.findById(userId)
                .orElseThrow(() -> new ResponseStatusException(HttpStatus.NOT_FOUND, "User not found"));

        if (!isManagedKeyForUserSlot(userId, slot, objectKey)) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "Upload key is not valid for this profile media slot");
        }
        verifyUploadedObject(slot, objectKey);

        String publicBaseUrl = requirePublicBaseUrl();
        String previousUrl = slot == ProfileMediaSlot.AVATAR ? user.getAvatarUrl() : user.getBannerUrl();
        String previousObjectKey = managedKeyFromPublicUrl(previousUrl);
        String publicUrl = publicBaseUrl + "/" + objectKey;
        if (slot == ProfileMediaSlot.AVATAR) {
            user.setAvatarUrl(publicUrl);
        } else {
            user.setBannerUrl(publicUrl);
        }
        UserEntity savedUser = userRepository.save(user);

        if (previousObjectKey != null && !previousObjectKey.equals(objectKey)) {
            try {
                storageClient.deleteObject(previousObjectKey);
            } catch (RuntimeException exception) {
                log.warn("Failed to delete replaced profile media object {}", previousObjectKey, exception);
            }
        }

        return savedUser;
    }

    public void deleteManagedProfileMedia(UserEntity user) {
        Set<String> objectKeys = new LinkedHashSet<>();
        String avatarKey = managedKeyFromPublicUrl(user.getAvatarUrl());
        String bannerKey = managedKeyFromPublicUrl(user.getBannerUrl());
        if (avatarKey != null) {
            objectKeys.add(avatarKey);
        }
        if (bannerKey != null) {
            objectKeys.add(bannerKey);
        }

        for (String objectKey : objectKeys) {
            try {
                storageClient.deleteObject(objectKey);
            } catch (RuntimeException exception) {
                throw new ResponseStatusException(
                        HttpStatus.SERVICE_UNAVAILABLE,
                        "Could not delete profile media",
                        exception
                );
            }
        }
    }

    private void verifyUploadedObject(ProfileMediaSlot slot, String objectKey) {
        ProfileMediaFormat expectedFormat = formatForObjectKey(objectKey);
        ProfileMediaStorageClient.ObjectMetadata metadata = storageClient.objectMetadata(objectKey)
                .orElseThrow(() -> new ResponseStatusException(
                        HttpStatus.BAD_REQUEST,
                        "Uploaded profile media was not found"
                ));

        if (expectedFormat == null
                || !expectedFormat.contentType().equals(normalizeContentType(metadata.contentType()))
                || metadata.contentLength() <= 0
                || metadata.contentLength() > properties.maxBytesFor(slot)) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "Uploaded profile media metadata is invalid");
        }
    }

    private ProfileMediaFormat requireSupportedOutputFormat(String contentType) {
        ProfileMediaFormat format = formatForContentType(contentType);
        if (format == null) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, SUPPORTED_OUTPUT_TYPES_MESSAGE);
        }
        return format;
    }

    private void requireFileSize(ProfileMediaSlot slot, long contentLength) {
        if (contentLength <= 0) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, slot.label() + " images must not be empty");
        }

        long maxBytes = properties.maxBytesFor(slot);
        if (contentLength > maxBytes) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, slot.label() + " images must be " + maxBytes + " bytes or smaller");
        }
    }

    private boolean isManagedKeyForUserSlot(UUID userId, ProfileMediaSlot slot, String objectKey) {
        if (objectKey == null || objectKey.isBlank()) {
            return false;
        }

        String prefix = "users/" + userId + "/profile/" + slot.value() + "/";
        ProfileMediaFormat format = formatForObjectKey(objectKey);
        if (!objectKey.startsWith(prefix) || format == null) {
            return false;
        }

        String suffix = "." + format.extension();
        String fileName = objectKey.substring(prefix.length(), objectKey.length() - suffix.length());
        try {
            UUID.fromString(fileName);
            return true;
        } catch (IllegalArgumentException exception) {
            return false;
        }
    }

    private ProfileMediaFormat formatForContentType(String contentType) {
        String normalized = normalizeContentType(contentType);
        for (ProfileMediaFormat format : SUPPORTED_OUTPUT_FORMATS) {
            if (format.contentType().equals(normalized)) {
                return format;
            }
        }
        return null;
    }

    private ProfileMediaFormat formatForObjectKey(String objectKey) {
        if (objectKey == null) {
            return null;
        }
        for (ProfileMediaFormat format : SUPPORTED_OUTPUT_FORMATS) {
            if (objectKey.endsWith("." + format.extension())) {
                return format;
            }
        }
        return null;
    }

    private String normalizeContentType(String contentType) {
        if (contentType == null) {
            return "";
        }
        String normalized = contentType.trim().toLowerCase(Locale.ROOT);
        int parametersIndex = normalized.indexOf(';');
        if (parametersIndex >= 0) {
            normalized = normalized.substring(0, parametersIndex).trim();
        }
        return normalized;
    }

    private String managedKeyFromPublicUrl(String publicUrl) {
        if (publicUrl == null || publicUrl.isBlank()) {
            return null;
        }
        String publicBaseUrl = requirePublicBaseUrl();
        String prefix = publicBaseUrl + "/";
        if (!publicUrl.startsWith(prefix)) {
            return null;
        }
        String objectKey = publicUrl.substring(prefix.length());
        return objectKey.isBlank() ? null : objectKey;
    }

    private String requirePublicBaseUrl() {
        if (properties.publicBaseUrl() == null) {
            throw new ResponseStatusException(HttpStatus.SERVICE_UNAVAILABLE, "Profile media public base URL is not configured");
        }
        return properties.publicBaseUrl();
    }

    private record ProfileMediaFormat(String contentType, String extension) {
    }
}
