package com.quacktrack.service;

import java.net.URI;
import java.time.Duration;
import java.util.Optional;

public interface ProfileMediaStorageClient {

    URI createPresignedUploadUrl(String objectKey, String contentType, Duration expiry);

    Optional<ObjectMetadata> objectMetadata(String objectKey);

    void deleteObject(String objectKey);

    record ObjectMetadata(String contentType, long contentLength) {
    }
}
