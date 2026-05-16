package com.quacktrack.dto.response;

public record AdminMetricCountsResponse(
        long users,
        long activeUsers,
        long suspendedUsers,
        long bannedUsers,
        long verifiedUsers,
        long posts,
        long reviews,
        long comments,
        long reports,
        long libraryEntries,
        long favorites,
        long collections,
        long activeSessions,
        long announcements
) {
}
