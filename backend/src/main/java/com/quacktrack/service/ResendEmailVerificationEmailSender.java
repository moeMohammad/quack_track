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
        return """
                <p>Welcome to QuackTrack.</p>
                <p><a href="%s">Verify your email address</a></p>
                <p>If you did not create this account, you can ignore this email.</p>
                """.formatted(verificationUrl);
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
