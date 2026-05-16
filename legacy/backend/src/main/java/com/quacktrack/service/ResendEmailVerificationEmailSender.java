package com.quacktrack.service;

import com.quacktrack.config.ResendProperties;
import com.resend.Resend;
import com.resend.core.exception.ResendException;
import com.resend.services.emails.model.CreateEmailOptions;
import org.springframework.stereotype.Service;

@Service
public class ResendEmailVerificationEmailSender implements EmailVerificationEmailSender {

    private final ResendProperties resendProperties;

    public ResendEmailVerificationEmailSender(ResendProperties resendProperties) {
        this.resendProperties = resendProperties;
    }

    @Override
    public void sendVerificationEmail(String to, String verificationUrl) {
        if (isBlank(resendProperties.apiKey()) || isBlank(resendProperties.fromEmail())) {
            throw new IllegalStateException("Resend email verification is not configured");
        }

        Resend resend = new Resend(resendProperties.apiKey());
        CreateEmailOptions params = CreateEmailOptions.builder()
                .from(resendProperties.fromEmail())
                .to(to)
                .subject("Verify your QuackTrack email")
                .html(htmlBody(verificationUrl))
                .text(textBody(verificationUrl))
                .build();

        try {
            resend.emails().send(params);
        } catch (ResendException exception) {
            throw new IllegalStateException("Could not send verification email", exception);
        }
    }

    private String htmlBody(String verificationUrl) {
        String body = EmailTemplates.paragraph("Welcome to QuackTrack! We're excited to have you join the flock.")
                + EmailTemplates.paragraph("Click the button below to verify your email address and activate your account.")
                + EmailTemplates.button(verificationUrl, "Verify Email Address")
                + EmailTemplates.mutedParagraph(
                        "This link expires in 60&nbsp;minutes. If you didn't create a QuackTrack account, you can safely ignore this email.");
        return EmailTemplates.wrap(EmailTemplates.ICON_VERIFY, "Verify Your Email Address", body);
    }

    private String textBody(String verificationUrl) {
        return """
                Welcome to QuackTrack.

                Verify your email address:
                %s

                If you did not create this account, you can ignore this email.
                """.formatted(verificationUrl);
    }

    private boolean isBlank(String value) {
        return value == null || value.isBlank();
    }
}
