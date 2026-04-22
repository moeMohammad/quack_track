package com.quacktrack.service;

import java.net.URI;
import java.time.Duration;

public interface ProfileMediaStorageClient {

    URI createPresignedUploadUrl(String objectKey, String contentType, Duration expiry);

    void deleteObject(String objectKey);
}
