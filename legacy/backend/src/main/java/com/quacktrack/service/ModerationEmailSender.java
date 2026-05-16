package com.quacktrack.service;

import java.time.OffsetDateTime;

public interface ModerationEmailSender {

    void sendWarningEmail(String to, String username, String reason, int warningCount);

    void sendSuspensionEmail(String to, String username, String reason, OffsetDateTime suspendedUntil, String supportEmail);

    void sendBanEmail(String to, String username, String reason, OffsetDateTime deletionAfter, String supportEmail);
}
