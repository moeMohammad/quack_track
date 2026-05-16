package com.quacktrack.dto.response;

public record LibraryStatusCountsResponse(
        long all,
        long watching,
        long completed,
        long planning,
        long paused,
        long dropped
) {
}
