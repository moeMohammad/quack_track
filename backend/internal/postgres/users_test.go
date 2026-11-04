package postgres

import (
	"errors"
	"testing"

	"quacktrack/backend/internal/app"

	"github.com/jackc/pgx/v5"
)

type errorRow struct {
	err error
}

func (r errorRow) Scan(...any) error {
	return r.err
}

func TestScanSessionUserReportsMissingSession(t *testing.T) {
	_, err := scanSessionUser(errorRow{err: pgx.ErrNoRows})

	if !errors.Is(err, app.ErrSessionNotFound) {
		t.Fatalf("scanSessionUser() error = %v, want app.ErrSessionNotFound", err)
	}
}

func TestScanSessionUserKeepsOtherFailures(t *testing.T) {
	lookupErr := errors.New("connection refused")

	_, err := scanSessionUser(errorRow{err: lookupErr})

	if !errors.Is(err, lookupErr) || errors.Is(err, app.ErrSessionNotFound) {
		t.Fatalf("scanSessionUser() error = %v, want the original failure", err)
	}
}

func TestScanUserCredentialReportsMissingUser(t *testing.T) {
	_, _, err := scanUserCredential(errorRow{err: pgx.ErrNoRows})

	if !errors.Is(err, app.ErrUserNotFound) {
		t.Fatalf("scanUserCredential() error = %v, want app.ErrUserNotFound", err)
	}
}

func TestScanUserCredentialKeepsOtherFailures(t *testing.T) {
	lookupErr := errors.New("connection refused")

	_, _, err := scanUserCredential(errorRow{err: lookupErr})

	if !errors.Is(err, lookupErr) || errors.Is(err, app.ErrUserNotFound) {
		t.Fatalf("scanUserCredential() error = %v, want the original failure", err)
	}
}
