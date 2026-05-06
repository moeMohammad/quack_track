package com.quacktrack.dto.response;

public record AdminModerationSummaryResponse(
        long openReports,
        long actionedReports,
        long dismissedReports,
        long warnings,
        long suspensions,
        long bans,
        long unbans,
        long bannedAccountsPastAppeal
) {
}
