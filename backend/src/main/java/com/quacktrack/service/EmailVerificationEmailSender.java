package com.quacktrack.service;

public interface EmailVerificationEmailSender {

    void sendVerificationEmail(String to, String verificationUrl);
}
