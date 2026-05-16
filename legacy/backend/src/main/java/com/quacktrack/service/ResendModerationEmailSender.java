package com.quacktrack.service;

import com.quacktrack.config.ResendProperties;
import com.resend.Resend;
import com.resend.core.exception.ResendException;
import com.resend.services.emails.model.CreateEmailOptions;
import java.time.OffsetDateTime;
import java.time.format.DateTimeFormatter;
import org.springframework.stereotype.Service;

@Service
public class ResendModerationEmailSender implements ModerationEmailSender {

    private final ResendProperties resendProperties;

    public ResendModerationEmailSender(ResendProperties resendProperties) {
        this.resendProperties = resendProperties;
    }

    @Override
    public void sendWarningEmail(String to, String username, String reason, int warningCount) {
        String htmlBody = EmailTemplates.wrap(
                EmailTemplates.ICON_WARNING,
                "Account Warning",
                EmailTemplates.paragraph("Hi <strong style=\"color:#f5b342;\">" + escape(username) + "</strong>,")
                + EmailTemplates.paragraph("Your account has received an official warning from our moderation team.")
                + EmailTemplates.infoBox("Reason", escape(reason))
                + EmailTemplates.warningDots(warningCount)
                + EmailTemplates.mutedParagraph(
                        "3 warnings result in a one-week suspension. 5 warnings result in a permanent ban.")
        );
        String textBody = """
                Hi %s,

                Your account has received a warning.

                Reason: %s

                You currently have %d warning%s. Three warnings lead to a one week suspension. Five warnings lead to a ban.
                """.formatted(username, reason, warningCount, warningCount == 1 ? "" : "s");
        send(to, "QuackTrack warning notice", htmlBody, textBody);
    }

    @Override
    public void sendSuspensionEmail(
            String to,
            String username,
            String reason,
            OffsetDateTime suspendedUntil,
            String supportEmail
    ) {
        String until = formatDateTime(suspendedUntil);
        String htmlBody = EmailTemplates.wrap(
                EmailTemplates.ICON_SUSPENSION,
                "Account Suspended",
                EmailTemplates.paragraph("Hi <strong style=\"color:#f5b342;\">" + escape(username) + "</strong>,")
                + EmailTemplates.paragraph("Your QuackTrack account has been temporarily suspended.")
                + EmailTemplates.infoBox("Reason", escape(reason))
                + EmailTemplates.infoBox("Suspended Until", escape(until))
                + EmailTemplates.mutedParagraph(
                        "If you believe this action was taken in error, contact"
                        + " <a href=\"mailto:" + escape(supportEmail) + "\" style=\"color:#f5b342;\">"
                        + escape(supportEmail) + "</a> to appeal.")
        );
        String textBody = """
                Hi %s,

                Your account has been suspended until %s.

                Reason: %s

                If you think this is a mistake, email %s.
                """.formatted(username, until, reason, supportEmail);
        send(to, "Your QuackTrack account has been suspended", htmlBody, textBody);
    }

    @Override
    public void sendBanEmail(String to, String username, String reason, OffsetDateTime deletionAfter, String supportEmail) {
        String deletionDate = formatDateTime(deletionAfter);
        String htmlBody = EmailTemplates.wrap(
                EmailTemplates.ICON_BAN,
                "Account Banned",
                EmailTemplates.paragraph("Hi <strong style=\"color:#f5b342;\">" + escape(username) + "</strong>,")
                + EmailTemplates.paragraph("Your QuackTrack account has been permanently banned.")
                + EmailTemplates.infoBox("Reason", escape(reason))
                + EmailTemplates.infoBox("Data Deletion Deadline", escape(deletionDate))
                + EmailTemplates.paragraph(
                        "You have until the deadline above to appeal before your account and all associated data are permanently deleted.")
                + EmailTemplates.mutedParagraph(
                        "To submit an appeal, contact"
                        + " <a href=\"mailto:" + escape(supportEmail) + "\" style=\"color:#f5b342;\">"
                        + escape(supportEmail) + "</a>.")
        );
        String textBody = """
                Hi %s,

                Your account has been banned.

                Reason: %s

                You have until %s to appeal before your account and data are fully deleted.

                To appeal, email %s.
                """.formatted(username, reason, deletionDate, supportEmail);
        send(to, "Your QuackTrack account has been banned", htmlBody, textBody);
    }

    private void send(String to, String subject, String htmlBody, String textBody) {
        if (isBlank(resendProperties.apiKey()) || isBlank(resendProperties.fromEmail())) {
            throw new IllegalStateException("Resend moderation email is not configured");
        }

        Resend resend = new Resend(resendProperties.apiKey());
        CreateEmailOptions params = CreateEmailOptions.builder()
                .from(resendProperties.fromEmail())
                .to(to)
                .subject(subject)
                .html(htmlBody)
                .text(textBody)
                .build();

        try {
            resend.emails().send(params);
        } catch (ResendException exception) {
            throw new IllegalStateException("Could not send moderation email", exception);
        }
    }

    private String formatDateTime(OffsetDateTime value) {
        if (value == null) {
            return "the listed date";
        }
        return DateTimeFormatter.RFC_1123_DATE_TIME.format(value);
    }

    private String escape(String value) {
        if (value == null) {
            return "";
        }
        return value
                .replace("&", "&amp;")
                .replace("<", "&lt;")
                .replace(">", "&gt;")
                .replace("\"", "&quot;")
                .replace("'", "&#39;");
    }

    private boolean isBlank(String value) {
        return value == null || value.isBlank();
    }
}
