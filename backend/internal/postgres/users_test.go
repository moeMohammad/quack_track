package postgres

import (
	"errors"
	"testing"

	"quacktrack/backend/internal/app"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type errorRow struct {
	err error
}

func (r errorRow) Scan(...any) error {
	return r.err
}

func TestLookupScannersReportMissingRecords(t *testing.T) {
	scanners := []struct {
		name string
		scan func(pgx.Row) error
		want error
	}{
		{"user", func(row pgx.Row) error { _, err := scanUserLookup(row); return err }, app.ErrUserNotFound},
		{"session user", func(row pgx.Row) error { _, _, err := scanSessionUser(row); return err }, app.ErrSessionNotFound},
		{"user credential", func(row pgx.Row) error { _, _, err := scanUserCredential(row); return err }, app.ErrUserNotFound},
		{"credential", func(row pgx.Row) error { _, err := scanCredential(row); return err }, app.ErrCredentialNotFound},
		{"password reset token", func(row pgx.Row) error { _, err := scanToken(row, app.ErrPasswordResetTokenNotFound); return err }, app.ErrPasswordResetTokenNotFound},
		{"email verification token", func(row pgx.Row) error { _, err := scanToken(row, app.ErrEmailVerificationTokenNotFound); return err }, app.ErrEmailVerificationTokenNotFound},
	}

	for _, tc := range scanners {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.scan(errorRow{err: pgx.ErrNoRows}); !errors.Is(err, tc.want) {
				t.Fatalf("missing row error = %v, want %v", err, tc.want)
			}

			lookupErr := errors.New("connection refused")
			err := tc.scan(errorRow{err: lookupErr})
			if !errors.Is(err, lookupErr) || errors.Is(err, tc.want) {
				t.Fatalf("failed lookup error = %v, want the original failure", err)
			}
		})
	}
}

func TestUnstorableTextIsAMissNotAServerError(t *testing.T) {
	invalidText := &pgconn.PgError{Code: pgInvalidTextEncoding}

	if _, err := scanUserLookup(errorRow{err: invalidText}); !errors.Is(err, app.ErrUserNotFound) {
		t.Fatalf("scanUserLookup() error = %v, want app.ErrUserNotFound", err)
	}
	if _, _, err := scanUserCredential(errorRow{err: invalidText}); !errors.Is(err, app.ErrUserNotFound) {
		t.Fatalf("scanUserCredential() error = %v, want app.ErrUserNotFound", err)
	}
}

func TestOtherPostgresErrorsStayFailures(t *testing.T) {
	connectionFailure := &pgconn.PgError{Code: "08006"}

	if _, err := scanUserLookup(errorRow{err: connectionFailure}); !errors.Is(err, connectionFailure) || errors.Is(err, app.ErrUserNotFound) {
		t.Fatalf("scanUserLookup() error = %v, want the original failure", err)
	}
}

func TestProfileMediaLookup(t *testing.T) {
	if _, found, err := profileMediaLookup(app.User{}, app.ErrUserNotFound); found || err != nil {
		t.Fatalf("missing user = (found %v, error %v), want (false, nil)", found, err)
	}

	lookupErr := errors.New("connection refused")
	if _, found, err := profileMediaLookup(app.User{}, lookupErr); found || !errors.Is(err, lookupErr) {
		t.Fatalf("failed lookup = (found %v, error %v), want the original failure", found, err)
	}

	user, found, err := profileMediaLookup(app.User{ID: "user-id"}, nil)
	if !found || err != nil || user.ID != "user-id" {
		t.Fatalf("found user = (%v, found %v, error %v), want the user", user, found, err)
	}
}
