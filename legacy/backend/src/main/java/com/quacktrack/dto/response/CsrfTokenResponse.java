package com.quacktrack.dto.response;

public record CsrfTokenResponse(
        String headerName,
        String token
) {
}
