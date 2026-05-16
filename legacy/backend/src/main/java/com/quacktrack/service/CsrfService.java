package com.quacktrack.service;

import com.quacktrack.config.CsrfProperties;
import java.security.SecureRandom;
import java.util.Base64;
import org.springframework.http.ResponseCookie;
import org.springframework.stereotype.Service;

@Service
public class CsrfService {

    private final CsrfProperties properties;
    private final SecureRandom secureRandom = new SecureRandom();

    public CsrfService(CsrfProperties properties) {
        this.properties = properties;
    }

    public IssuedCsrfToken issueToken() {
        byte[] bytes = new byte[32];
        secureRandom.nextBytes(bytes);
        String token = Base64.getUrlEncoder().withoutPadding().encodeToString(bytes);
        return new IssuedCsrfToken(token, buildCookie(token));
    }

    public boolean isValid(String cookieValue, String headerValue) {
        return cookieValue != null
                && headerValue != null
                && !cookieValue.isBlank()
                && cookieValue.equals(headerValue);
    }

    public String cookieName() {
        return properties.cookieName();
    }

    public String headerName() {
        return properties.headerName();
    }

    public boolean enabled() {
        return properties.enabled();
    }

    private ResponseCookie buildCookie(String token) {
        return ResponseCookie.from(properties.cookieName(), token)
                .httpOnly(true)
                .secure(properties.cookieSecure())
                .sameSite(properties.cookieSameSite())
                .path("/")
                .maxAge(24L * 60L * 60L)
                .build();
    }

    public record IssuedCsrfToken(String token, ResponseCookie cookie) {
    }
}
