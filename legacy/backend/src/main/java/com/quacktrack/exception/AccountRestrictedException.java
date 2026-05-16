package com.quacktrack.exception;

import java.time.OffsetDateTime;

public class AccountRestrictedException extends RuntimeException {

    private final String accountStatus;
    private final String reason;
    private final OffsetDateTime suspendedUntil;
    private final OffsetDateTime banDeleteAfter;

    public AccountRestrictedException(
            String accountStatus,
            String reason,
            OffsetDateTime suspendedUntil,
            OffsetDateTime banDeleteAfter
    ) {
        super(accountStatusMessage(accountStatus));
        this.accountStatus = accountStatus;
        this.reason = reason;
        this.suspendedUntil = suspendedUntil;
        this.banDeleteAfter = banDeleteAfter;
    }

    public String accountStatus() {
        return accountStatus;
    }

    public String reason() {
        return reason;
    }

    public OffsetDateTime suspendedUntil() {
        return suspendedUntil;
    }

    public OffsetDateTime banDeleteAfter() {
        return banDeleteAfter;
    }

    private static String accountStatusMessage(String accountStatus) {
        if ("banned".equals(accountStatus)) {
            return "Your account has been banned";
        }
        return "Your account is suspended";
    }
}
