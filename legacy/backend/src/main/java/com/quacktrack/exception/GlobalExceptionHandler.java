package com.quacktrack.exception;

import com.quacktrack.dto.response.ApiErrorResponse;
import com.quacktrack.dto.response.AccountRestrictionResponse;
import java.time.OffsetDateTime;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.http.HttpStatus;
import org.springframework.http.ResponseEntity;
import org.springframework.http.converter.HttpMessageNotWritableException;
import org.springframework.web.bind.MethodArgumentNotValidException;
import org.springframework.web.bind.annotation.ExceptionHandler;
import org.springframework.web.bind.annotation.RestControllerAdvice;
import org.springframework.web.context.request.async.AsyncRequestNotUsableException;
import org.springframework.web.server.ResponseStatusException;

@RestControllerAdvice
public class GlobalExceptionHandler {

    private static final Logger LOGGER = LoggerFactory.getLogger(GlobalExceptionHandler.class);

    @ExceptionHandler(UpstreamApiException.class)
    public ResponseEntity<ApiErrorResponse> handleUpstream(UpstreamApiException exception) {
        return build(exception.getStatus(), exception.getMessage());
    }

    @ExceptionHandler(AccountRestrictedException.class)
    public ResponseEntity<AccountRestrictionResponse> handleAccountRestricted(AccountRestrictedException exception) {
        HttpStatus status = HttpStatus.FORBIDDEN;
        AccountRestrictionResponse body = new AccountRestrictionResponse(
                status.value(),
                status.getReasonPhrase(),
                exception.getMessage(),
                OffsetDateTime.now(),
                exception.accountStatus(),
                exception.reason(),
                exception.suspendedUntil(),
                exception.banDeleteAfter()
        );
        return ResponseEntity.status(status).body(body);
    }

    @ExceptionHandler(IllegalArgumentException.class)
    public ResponseEntity<ApiErrorResponse> handleBadRequest(IllegalArgumentException exception) {
        return build(HttpStatus.BAD_REQUEST, exception.getMessage());
    }

    @ExceptionHandler(ResponseStatusException.class)
    public ResponseEntity<ApiErrorResponse> handleResponseStatus(ResponseStatusException exception) {
        String message = exception.getReason() != null ? exception.getReason() : exception.getMessage();
        return build(HttpStatus.valueOf(exception.getStatusCode().value()), message);
    }

    @ExceptionHandler(MethodArgumentNotValidException.class)
    public ResponseEntity<ApiErrorResponse> handleValidation(MethodArgumentNotValidException exception) {
        String message = exception.getBindingResult().getFieldErrors().stream()
                .findFirst()
                .map(error -> error.getField() + " " + error.getDefaultMessage())
                .orElse("Validation failed");
        return build(HttpStatus.BAD_REQUEST, message);
    }

    @ExceptionHandler({HttpMessageNotWritableException.class, AsyncRequestNotUsableException.class})
    public ResponseEntity<?> handleResponseWriteFailure(Exception exception) {
        if (isClientAbort(exception)) {
            LOGGER.debug("Client aborted request before the response completed");
            return ResponseEntity.noContent().build();
        }
        LOGGER.error("Response write failure", exception);
        return build(HttpStatus.INTERNAL_SERVER_ERROR, "Unexpected server error");
    }

    @ExceptionHandler(Exception.class)
    public ResponseEntity<ApiErrorResponse> handleUnhandled(Exception exception) {
        if (isClientAbort(exception)) {
            LOGGER.debug("Client aborted request before the response completed");
            return ResponseEntity.noContent().build();
        }
        LOGGER.error("Unhandled request failure", exception);
        return build(HttpStatus.INTERNAL_SERVER_ERROR, "Unexpected server error");
    }

    private boolean isClientAbort(Throwable throwable) {
        Throwable current = throwable;
        while (current != null) {
            if (current instanceof AsyncRequestNotUsableException) {
                return true;
            }
            String className = current.getClass().getName();
            if (className.endsWith("ClientAbortException")) {
                return true;
            }
            String message = current.getMessage();
            if (message != null
                    && (message.contains("Broken pipe")
                    || message.contains("Connection reset by peer")
                    || message.contains("Response not usable after response errors"))) {
                return true;
            }
            current = current.getCause();
        }
        return false;
    }

    private ResponseEntity<ApiErrorResponse> build(HttpStatus status, String message) {
        ApiErrorResponse body = new ApiErrorResponse(
                status.value(),
                status.getReasonPhrase(),
                message,
                OffsetDateTime.now()
        );
        return ResponseEntity.status(status).body(body);
    }
}
