package com.quacktrack.dto.response;

import java.util.List;

public record SeoSnapshotResponse(
        String kind,
        String eyebrow,
        String title,
        String summary,
        String imageUrl,
        String imageAlt,
        List<String> facts,
        List<SeoSnapshotLinkResponse> links
) {
}
