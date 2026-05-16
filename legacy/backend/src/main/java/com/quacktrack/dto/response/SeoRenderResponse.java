package com.quacktrack.dto.response;

import java.util.List;
import java.util.Map;

public record SeoRenderResponse(
        String title,
        String description,
        String canonicalPath,
        String redirectPath,
        String robots,
        String imageUrl,
        List<Map<String, Object>> structuredData,
        SeoSnapshotResponse snapshot
) {
    public SeoRenderResponse(
            String title,
            String description,
            String canonicalPath,
            String robots,
            String imageUrl,
            List<Map<String, Object>> structuredData,
            SeoSnapshotResponse snapshot
    ) {
        this(title, description, canonicalPath, null, robots, imageUrl, structuredData, snapshot);
    }
}
