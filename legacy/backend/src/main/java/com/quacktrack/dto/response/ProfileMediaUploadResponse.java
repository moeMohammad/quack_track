package com.quacktrack.dto.response;

import java.util.Map;

public record ProfileMediaUploadResponse(
        String objectKey,
        String publicUrl,
        String uploadUrl,
        Map<String, String> uploadHeaders
) {
}
