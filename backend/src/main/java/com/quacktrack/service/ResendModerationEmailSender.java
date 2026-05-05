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
        send(
                to,
                "QuackTrack warning notice",
                """
                        <p>Hi %s,</p>
                        <p>Your account has received a warning.</p>
                        <p><strong>Reason:</strong> %s</p>
                        <p>You currently have %d warning%s. Three warnings lead to a one week suspension. Five warnings lead to a ban.</p>
                        """.formatted(escape(username), escape(reason), warningCount, warningCount == 1 ? "" : "s"),
                """
                        Hi %s,

                        Your account has received a warning.

                        Reason: %s

                        You currently have %d warning%s. Three warnings lead to a one week suspension. Five warnings lead to a ban.
                        """.formatted(username, reason, warningCount, warningCount == 1 ? "" : "s")
        );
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
        send(
                to,
                "Your QuackTrack account has been suspended",
                """
                        <p>Hi %s,</p>
                        <p>Your account has been suspended until %s.</p>
                        <p><strong>Reason:</strong> %s</p>
                        <p>If you think this is a mistake, email <a href="mailto:%s">%s</a>.</p>
                        """.formatted(escape(username), escape(until), escape(reason), escape(supportEmail), escape(supportEmail)),
                """
                        Hi %s,

                        Your account has been suspended until %s.

                        Reason: %s

                        If you think this is a mistake, email %s.
                        """.formatted(username, until, reason, supportEmail)
        );
    }

    @Override
    public void sendBanEmail(String to, String username, String reason, OffsetDateTime deletionAfter, String supportEmail) {
        String deletionDate = formatDateTime(deletionAfter);
        send(
                to,
                "Your QuackTrack account has been banned",
                """
                        <p>Hi %s,</p>
                        <p>Your account has been banned.</p>
                        <p><strong>Reason:</strong> %s</p>
                        <p>You have until %s to appeal before your account and data are fully deleted.</p>
                        <p>To appeal, email <a href="mailto:%s">%s</a>.</p>
                        """.formatted(
                        escape(username),
                        escape(reason),
                        escape(deletionDate),
                        escape(supportEmail),
                        escape(supportEmail)
                ),
                """
                        Hi %s,

                        Your account has been banned.

                        Reason: %s

                        You have until %s to appeal before your account and data are fully deleted.

                        To appeal, email %s.
                        """.formatted(username, reason, deletionDate, supportEmail)
        );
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
