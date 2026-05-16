package com.quacktrack.service;

import com.quacktrack.config.ResendProperties;
import com.resend.Resend;
import com.resend.core.exception.ResendException;
import com.resend.services.emails.model.CreateEmailOptions;
import org.springframework.stereotype.Service;

@Service
public class ResendPasswordResetEmailSender implements PasswordResetEmailSender {

    private final ResendProperties resendProperties;

    public ResendPasswordResetEmailSender(ResendProperties resendProperties) {
        this.resendProperties = resendProperties;
    }

    @Override
    public void sendPasswordResetEmail(String to, String resetUrl) {
        if (isBlank(resendProperties.apiKey()) || isBlank(resendProperties.fromEmail())) {
            throw new IllegalStateException("Resend password reset email is not configured");
        }

        Resend resend = new Resend(resendProperties.apiKey());
        CreateEmailOptions params = CreateEmailOptions.builder()
                .from(resendProperties.fromEmail())
                .to(to)
                .subject("Reset your QuackTrack password")
                .html(htmlBody(resetUrl))
                .text(textBody(resetUrl))
                .build();

        try {
            resend.emails().send(params);
        } catch (ResendException exception) {
            throw new IllegalStateException("Could not send password reset email", exception);
        }
    }

    private String htmlBody(String resetUrl) {
        String body = EmailTemplates.paragraph("We received a request to reset the password for your QuackTrack account.")
                + EmailTemplates.paragraph("Click the button below to choose a new password.")
                + EmailTemplates.button(resetUrl, "Reset Password")
                + EmailTemplates.mutedParagraph(
                        "This link expires soon. If you didn't request a password reset, your account is safe — you can ignore this email.");
        return EmailTemplates.wrap(EmailTemplates.ICON_RESET, "Reset Your Password", body);
    }

    private String textBody(String resetUrl) {
        return """
                We received a request to reset your QuackTrack password.

                Reset your password:
                %s

                This link expires soon. If you did not request it, you can ignore this email.
                """.formatted(resetUrl);
    }

    private boolean isBlank(String value) {
        return value == null || value.isBlank();
    }
}
