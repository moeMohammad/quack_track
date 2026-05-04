package com.quacktrack.controller;

import com.quacktrack.dto.request.DeleteAccountRequest;
import com.quacktrack.dto.request.ForgotPasswordRequest;
import com.quacktrack.dto.request.LoginRequest;
import com.quacktrack.dto.request.RegisterRequest;
import com.quacktrack.dto.request.ResetPasswordRequest;
import com.quacktrack.dto.request.UpdateProfileRequest;
import com.quacktrack.dto.response.AuthUserResponse;
import com.quacktrack.entity.UserEntity;
import com.quacktrack.security.SessionPrincipal;
import com.quacktrack.service.AuthService;
import com.quacktrack.service.PasswordResetService;
import com.quacktrack.service.SessionService;
import jakarta.servlet.http.Cookie;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import jakarta.validation.Valid;
import org.springframework.web.bind.annotation.DeleteMapping;
import org.springframework.http.HttpHeaders;
import org.springframework.http.HttpStatus;
import org.springframework.security.core.Authentication;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PatchMapping;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.ResponseStatus;
import org.springframework.web.bind.annotation.RestController;
import org.springframework.web.server.ResponseStatusException;

@RestController
@RequestMapping("/api/auth")
public class AuthController {

    private final AuthService authService;
    private final SessionService sessionService;
    private final PasswordResetService passwordResetService;

    public AuthController(AuthService authService, SessionService sessionService, PasswordResetService passwordResetService) {
        this.authService = authService;
        this.sessionService = sessionService;
        this.passwordResetService = passwordResetService;
    }

    @PostMapping("/register")
    public AuthUserResponse register(
            @Valid @RequestBody RegisterRequest request,
            HttpServletRequest httpRequest,
            HttpServletResponse httpResponse
    ) {
        UserEntity user = authService.register(request);
        return issueSession(user, httpRequest, httpResponse);
    }

    @PostMapping("/login")
    public AuthUserResponse login(
            @Valid @RequestBody LoginRequest request,
            HttpServletRequest httpRequest,
            HttpServletResponse httpResponse
    ) {
        UserEntity user = authService.login(request);
        return issueSession(user, httpRequest, httpResponse);
    }

    @PostMapping("/logout")
    @ResponseStatus(HttpStatus.NO_CONTENT)
    public void logout(HttpServletRequest request, jakarta.servlet.http.HttpServletResponse response) {
        String rawToken = readCookie(request, sessionService.cookieName());
        if (rawToken != null && !rawToken.isBlank()) {
            sessionService.revoke(rawToken);
        }
        response.addHeader(HttpHeaders.SET_COOKIE, sessionService.clearSessionCookie().toString());
    }

    @DeleteMapping("/me")
    @ResponseStatus(HttpStatus.NO_CONTENT)
    public void deleteMe(
            Authentication authentication,
            @Valid @RequestBody DeleteAccountRequest request,
            HttpServletRequest httpRequest,
            HttpServletResponse httpResponse
    ) {
        if (authentication == null || !(authentication.getPrincipal() instanceof SessionPrincipal principal)) {
            throw new ResponseStatusException(HttpStatus.UNAUTHORIZED, "Authentication required");
        }

        authService.deleteAccount(principal.userId(), request.password());
        String rawToken = readCookie(httpRequest, sessionService.cookieName());
        if (rawToken != null && !rawToken.isBlank()) {
            sessionService.revoke(rawToken);
        }
        httpResponse.addHeader(HttpHeaders.SET_COOKIE, sessionService.clearSessionCookie().toString());
    }

    @PostMapping("/forgot-password")
    @ResponseStatus(HttpStatus.NO_CONTENT)
    public void forgotPassword(@Valid @RequestBody ForgotPasswordRequest request) {
        passwordResetService.requestPasswordReset(request.email());
    }

    @PostMapping("/reset-password")
    @ResponseStatus(HttpStatus.NO_CONTENT)
    public void resetPassword(@Valid @RequestBody ResetPasswordRequest request) {
        passwordResetService.resetPassword(request);
    }

    @GetMapping("/me")
    public AuthUserResponse me(Authentication authentication) {
        if (authentication == null || !(authentication.getPrincipal() instanceof SessionPrincipal principal)) {
            throw new ResponseStatusException(HttpStatus.UNAUTHORIZED, "Authentication required");
        }

        return new AuthUserResponse(
                principal.userId(),
                principal.email(),
                principal.username(),
                principal.role(),
                principal.bio(),
                principal.avatarUrl(),
                principal.bannerUrl()
        );
    }

    @PatchMapping("/me")
    public AuthUserResponse updateMe(
            Authentication authentication,
            @Valid @RequestBody UpdateProfileRequest request
    ) {
        if (authentication == null || !(authentication.getPrincipal() instanceof SessionPrincipal principal)) {
            throw new ResponseStatusException(HttpStatus.UNAUTHORIZED, "Authentication required");
        }

        UserEntity updated = authService.updateProfile(principal.userId(), request);
        return authService.toResponse(updated);
    }

    private AuthUserResponse issueSession(UserEntity user, HttpServletRequest httpRequest, HttpServletResponse httpResponse) {
        SessionService.IssuedSession issuedSession = sessionService.issueSession(
                user,
                httpRequest.getRemoteAddr(),
                httpRequest.getHeader(HttpHeaders.USER_AGENT)
        );
        httpResponse.addHeader(HttpHeaders.SET_COOKIE, sessionService.buildSessionCookie(issuedSession.token()).toString());
        return authService.toResponse(user);
    }

    private String readCookie(HttpServletRequest request, String cookieName) {
        Cookie[] cookies = request.getCookies();
        if (cookies == null) {
            return null;
        }

        for (Cookie cookie : cookies) {
            if (cookieName.equals(cookie.getName())) {
                return cookie.getValue();
            }
        }

        return null;
    }
}
