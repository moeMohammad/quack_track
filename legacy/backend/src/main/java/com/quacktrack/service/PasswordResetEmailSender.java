package com.quacktrack.service;

public interface PasswordResetEmailSender {

    void sendPasswordResetEmail(String to, String resetUrl);
}
