package com.quacktrack.exception;

import org.springframework.http.HttpStatus;

public class UpstreamApiException extends RuntimeException {

    private final HttpStatus status;

    public UpstreamApiException(HttpStatus status, String message) {
        super(message);
        this.status = status;
    }

    public HttpStatus getStatus() {
        return status;
    }
}
