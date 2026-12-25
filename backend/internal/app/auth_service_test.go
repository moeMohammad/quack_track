package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"quacktrack/backend/internal/httpapi"
)

func TestRegisterNormalizesUserCreatesCredentialAndSession(t *testing.T) {
	store := NewMemoryStore()
	service := NewService(ServiceConfig{PasswordPepper: "test-pepper", SessionDays: 14}, store)

	result, err := service.Register(context.Background(), httpapi.RegisterRequest{
		Email:         " Duck@Example.COM ",
		Username:      "  Mohammad   Drake  ",
		Password:      "Strong1!",
		AgeConfirmed:  true,
		AcceptedTerms: true,
	}, httpapi.RequestInfo{IPAddress: "127.0.0.1", UserAgent: "test-agent"})
	if err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	if result.User.Email != "duck@example.com" {
		t.Fatalf("email = %q, want normalized lowercase", result.User.Email)
	}
	if result.User.Username != "Mohammad Drake" {
		t.Fatalf("username = %q, want collapsed spaces", result.User.Username)
	}
	if result.User.Role != "user" || result.User.EmailVerified {
		t.Fatalf("user role/email verification mismatch: %#v", result.User)
	}
	if result.SessionToken == "" {
		t.Fatal("Register() returned empty session token")
	}

	user, err := service.Me(context.Background(), result.SessionToken)
	if err != nil {
		t.Fatalf("Me() error = %v", err)
	}
	if user.ID != result.User.ID || user.Username != "Mohammad Drake" {
		t.Fatalf("Me() = %#v, want registered user", user)
	}
}

func TestRegisterRejectsWeakPasswordAndMissingAcknowledgements(t *testing.T) {
	service := NewService(ServiceConfig{}, NewMemoryStore())

	_, err := service.Register(context.Background(), httpapi.RegisterRequest{
		Email:         "duck@example.com",
		Username:      "duck",
		Password:      "weak",
		AgeConfirmed:  true,
		AcceptedTerms: true,
	}, httpapi.RequestInfo{})
	assertHTTPError(t, err, http.StatusBadRequest, "Password must be 8-120 characters and include uppercase, lowercase, number, and symbol")

	_, err = service.Register(context.Background(), httpapi.RegisterRequest{
		Email:         "duck@example.com",
		Username:      "duck",
		Password:      "Strong1!",
		AgeConfirmed:  false,
		AcceptedTerms: true,
	}, httpapi.RequestInfo{})
	assertHTTPError(t, err, http.StatusBadRequest, "You must confirm you are at least 16 years old")
}

func TestLoginMatchesStoredPasswordAndRejectsInvalidCredentials(t *testing.T) {
	service := NewService(ServiceConfig{PasswordPepper: "test-pepper", SessionDays: 14}, NewMemoryStore())
	registered, err := service.Register(context.Background(), httpapi.RegisterRequest{
		Email:         "duck@example.com",
		Username:      "duck",
		Password:      "Strong1!",
		AgeConfirmed:  true,
		AcceptedTerms: true,
	}, httpapi.RequestInfo{})
	if err != nil {
		t.Fatalf("Register() error = %v", err)
	}

	loggedIn, err := service.Login(context.Background(), httpapi.LoginRequest{
		Identifier: "duck",
		Password:   "Strong1!",
	}, httpapi.RequestInfo{})
	if err != nil {
		t.Fatalf("Login() error = %v", err)
	}
	if loggedIn.User.ID != registered.User.ID || loggedIn.SessionToken == "" || loggedIn.SessionToken == registered.SessionToken {
		t.Fatalf("Login() = %#v, want same user and fresh session", loggedIn)
	}

	_, err = service.Login(context.Background(), httpapi.LoginRequest{
		Identifier: "duck",
		Password:   "wrong-password",
	}, httpapi.RequestInfo{})
	assertHTTPError(t, err, http.StatusUnauthorized, "Invalid credentials")
}

type failingLookupStore struct {
	*MemoryStore
	err error
}

func (s failingLookupStore) FindUserByIdentifier(context.Context, string) (User, Credential, error) {
	return User{}, Credential{}, s.err
}

func (s failingLookupStore) FindUserBySessionHash(context.Context, string, time.Time) (User, time.Time, error) {
	return User{}, time.Time{}, s.err
}

// partialLookupStore fails one named lookup and leaves the rest working, for
// flows that have to get past an earlier lookup first.
type partialLookupStore struct {
	*MemoryStore
	failing string
	err     error
}

func (s partialLookupStore) FindUserByEmail(ctx context.Context, email string) (User, error) {
	if s.failing == "FindUserByEmail" {
		return User{}, s.err
	}
	return s.MemoryStore.FindUserByEmail(ctx, email)
}

func (s partialLookupStore) FindUserByID(ctx context.Context, userID string) (User, error) {
	if s.failing == "FindUserByID" {
		return User{}, s.err
	}
	return s.MemoryStore.FindUserByID(ctx, userID)
}

func (s partialLookupStore) FindUserByUsername(ctx context.Context, username string) (User, error) {
	if s.failing == "FindUserByUsername" {
		return User{}, s.err
	}
	return s.MemoryStore.FindUserByUsername(ctx, username)
}

func (s partialLookupStore) FindCredentialByUserID(ctx context.Context, userID string) (Credential, error) {
	if s.failing == "FindCredentialByUserID" {
		return Credential{}, s.err
	}
	return s.MemoryStore.FindCredentialByUserID(ctx, userID)
}

func (s partialLookupStore) FindPasswordResetToken(ctx context.Context, tokenHash string) (PasswordResetToken, error) {
	if s.failing == "FindPasswordResetToken" {
		return PasswordResetToken{}, s.err
	}
	return s.MemoryStore.FindPasswordResetToken(ctx, tokenHash)
}

func (s partialLookupStore) FindEmailVerificationToken(ctx context.Context, tokenHash string) (EmailVerificationToken, error) {
	if s.failing == "FindEmailVerificationToken" {
		return EmailVerificationToken{}, s.err
	}
	return s.MemoryStore.FindEmailVerificationToken(ctx, tokenHash)
}

// lookupFixture is a registered user plus a live email verification token.
type lookupFixture struct {
	store        *MemoryStore
	service      *Service
	sessionToken string
	userID       string
}

const lookupFixtureVerifyToken = "raw-verify-token"

func newLookupFixture(t *testing.T, store Store, memory *MemoryStore) lookupFixture {
	t.Helper()
	service := NewService(ServiceConfig{PasswordPepper: "test-pepper", SessionDays: 14}, store)
	registered, err := service.Register(context.Background(), httpapi.RegisterRequest{
		Email:         "duck@example.com",
		Username:      "duck",
		Password:      "Strong1!",
		AgeConfirmed:  true,
		AcceptedTerms: true,
	}, httpapi.RequestInfo{})
	if err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	now := time.Now().UTC()
	if err := memory.SaveEmailVerificationToken(context.Background(), EmailVerificationToken{
		ID:        newUUID(),
		UserID:    registered.User.ID,
		TokenHash: hashOpaqueToken(lookupFixtureVerifyToken),
		ExpiresAt: now.Add(time.Hour),
		CreatedAt: now,
	}); err != nil {
		t.Fatalf("SaveEmailVerificationToken() error = %v", err)
	}
	return lookupFixture{store: memory, service: service, sessionToken: registered.SessionToken, userID: registered.User.ID}
}

func (f lookupFixture) deleteMe() error {
	return f.service.DeleteMe(context.Background(), f.sessionToken, "Strong1!")
}

func (f lookupFixture) resetPassword() error {
	return f.service.ResetPassword(context.Background(), httpapi.ResetPasswordRequest{
		Token:           "unknown-token",
		NewPassword:     "NewStrong1!",
		ConfirmPassword: "NewStrong1!",
	})
}

func (f lookupFixture) verifyEmail() error {
	return f.service.VerifyEmail(context.Background(), lookupFixtureVerifyToken)
}

func (f lookupFixture) publicUser(username string) error {
	_, err := f.service.PublicUserByUsername(context.Background(), username)
	return err
}

func (f lookupFixture) profile(username string) error {
	_, err := f.service.GetProfile(context.Background(), username, nil)
	return err
}

func TestFailedLookupsStayServerErrors(t *testing.T) {
	cases := []struct {
		name    string
		failing string
		run     func(lookupFixture) error
	}{
		{"delete account credential", "FindCredentialByUserID", lookupFixture.deleteMe},
		{"forgot password user", "FindUserByEmail", func(f lookupFixture) error {
			return f.service.RequestPasswordReset(context.Background(), "duck@example.com")
		}},
		{"reset password token", "FindPasswordResetToken", lookupFixture.resetPassword},
		{"resend verification user", "FindUserByID", func(f lookupFixture) error {
			return f.service.ResendVerificationEmail(context.Background(), f.userID)
		}},
		{"verify email token", "FindEmailVerificationToken", lookupFixture.verifyEmail},
		{"verify email user", "FindUserByID", lookupFixture.verifyEmail},
		{"public user", "FindUserByUsername", func(f lookupFixture) error { return f.publicUser("duck") }},
		{"profile user", "FindUserByUsername", func(f lookupFixture) error { return f.profile("duck") }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			lookupErr := errors.New("connection refused")
			memory := NewMemoryStore()
			store := partialLookupStore{MemoryStore: memory, failing: tc.failing, err: lookupErr}
			fixture := newLookupFixture(t, store, memory)

			err := tc.run(fixture)

			// writeError only logs and returns a 500 for an error that isn't an HTTPError.
			var httpErr httpapi.HTTPError
			if !errors.Is(err, lookupErr) || errors.As(err, &httpErr) {
				t.Fatalf("error = %#v, want the lookup failure, not a client error", err)
			}
		})
	}
}

func TestMissingRecordsKeepTheirClientErrors(t *testing.T) {
	cases := []struct {
		name    string
		prepare func(lookupFixture)
		run     func(lookupFixture) error
		status  int
		message string
	}{
		{
			name:    "delete account without a credential",
			prepare: func(f lookupFixture) { delete(f.store.credentials, f.userID) },
			run:     lookupFixture.deleteMe,
			status:  http.StatusUnauthorized,
			message: "Invalid credentials",
		},
		{
			name:    "reset password with an unknown token",
			run:     lookupFixture.resetPassword,
			status:  http.StatusBadRequest,
			message: "Password reset link is invalid or expired",
		},
		{
			name: "resend verification for an unknown user",
			run: func(f lookupFixture) error {
				return f.service.ResendVerificationEmail(context.Background(), "missing-user")
			},
			status:  http.StatusNotFound,
			message: "User not found",
		},
		{
			name: "verify email with an unknown token",
			run: func(f lookupFixture) error {
				return f.service.VerifyEmail(context.Background(), "unknown-token")
			},
			status:  http.StatusBadRequest,
			message: "Email verification link is invalid or expired",
		},
		{
			name:    "verify email for a deleted user",
			prepare: func(f lookupFixture) { delete(f.store.users, f.userID) },
			run:     lookupFixture.verifyEmail,
			status:  http.StatusBadRequest,
			message: "Email verification link is invalid or expired",
		},
		{
			name:    "public user unknown",
			run:     func(f lookupFixture) error { return f.publicUser("nobody") },
			status:  http.StatusNotFound,
			message: "User not found",
		},
		{
			name: "public user inactive",
			prepare: func(f lookupFixture) {
				user := f.store.users[f.userID]
				user.IsActive = false
				f.store.users[f.userID] = user
			},
			run:     func(f lookupFixture) error { return f.publicUser("duck") },
			status:  http.StatusNotFound,
			message: "User not found",
		},
		{
			name:    "profile unknown",
			run:     func(f lookupFixture) error { return f.profile("nobody") },
			status:  http.StatusNotFound,
			message: "User not found",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			memory := NewMemoryStore()
			fixture := newLookupFixture(t, memory, memory)
			if tc.prepare != nil {
				tc.prepare(fixture)
			}

			assertHTTPError(t, tc.run(fixture), tc.status, tc.message)
		})
	}
}

func TestRequestPasswordResetIgnoresUnknownEmail(t *testing.T) {
	mailer := &recordingEmailSender{}
	service := NewService(ServiceConfig{EmailSender: mailer}, NewMemoryStore())

	if err := service.RequestPasswordReset(context.Background(), "nobody@example.com"); err != nil {
		t.Fatalf("RequestPasswordReset() error = %v, want nil so emails can't be probed", err)
	}
}

type recordingMediaDeleter struct {
	deletedFor []*string
	err        error
}

func (d *recordingMediaDeleter) DeleteUserMedia(_ context.Context, avatarURL *string, _ *string) error {
	d.deletedFor = append(d.deletedFor, avatarURL)
	return d.err
}

func registerUser(t *testing.T, service *Service, username string) httpapi.SessionAuthResult {
	t.Helper()
	result, err := service.Register(context.Background(), httpapi.RegisterRequest{
		Email:         username + "@example.com",
		Username:      username,
		Password:      "Strong1!",
		AgeConfirmed:  true,
		AcceptedTerms: true,
	}, httpapi.RequestInfo{})
	if err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	return result
}

func banUser(store *MemoryStore, userID string, deadline time.Time, avatarURL string) {
	store.mu.Lock()
	defer store.mu.Unlock()
	user := store.users[userID]
	user.AccountStatus = "banned"
	user.AvatarURL = &avatarURL
	store.users[userID] = user
	store.banDeadlines[userID] = deadline
}

func userExists(store *MemoryStore, userID string) bool {
	store.mu.Lock()
	defer store.mu.Unlock()
	_, ok := store.users[userID]
	return ok
}

func TestExportMeIncludesTheUsersDataAndFormat(t *testing.T) {
	service := NewService(ServiceConfig{PasswordPepper: "test-pepper", SessionDays: 14}, NewMemoryStore())
	registered := registerUser(t, service, "duck")

	export, err := service.ExportMe(context.Background(), registered.SessionToken)

	if err != nil {
		t.Fatalf("ExportMe() error = %v", err)
	}
	if export["format"] != "quacktrack-export" || export["version"] != 1 {
		t.Fatalf("export = %v, want the format and version", export)
	}
	profile, ok := export["profile"].(json.RawMessage)
	if !ok || !strings.Contains(string(profile), "duck") {
		t.Fatalf("profile = %v, want the user's profile", export["profile"])
	}
}

func TestExportMeRequiresASession(t *testing.T) {
	service := NewService(ServiceConfig{PasswordPepper: "test-pepper", SessionDays: 14}, NewMemoryStore())

	_, err := service.ExportMe(context.Background(), "not-a-session")

	assertHTTPError(t, err, http.StatusUnauthorized, "Authentication required")
}

func TestDeleteMeRemovesProfileMediaBeforeTheAccount(t *testing.T) {
	store := NewMemoryStore()
	media := &recordingMediaDeleter{}
	service := NewService(ServiceConfig{PasswordPepper: "test-pepper", SessionDays: 14, ProfileMedia: media}, store)
	registered := registerUser(t, service, "duck")

	if err := service.DeleteMe(context.Background(), registered.SessionToken, "Strong1!"); err != nil {
		t.Fatalf("DeleteMe() error = %v", err)
	}

	if len(media.deletedFor) != 1 {
		t.Fatalf("media deletions = %d, want 1", len(media.deletedFor))
	}
	if userExists(store, registered.User.ID) {
		t.Fatal("account still exists after deletion")
	}
}

func TestDeleteMeKeepsAccountWhenMediaDeletionFails(t *testing.T) {
	store := NewMemoryStore()
	mediaErr := errors.New("r2 unavailable")
	media := &recordingMediaDeleter{err: mediaErr}
	service := NewService(ServiceConfig{PasswordPepper: "test-pepper", SessionDays: 14, ProfileMedia: media}, store)
	registered := registerUser(t, service, "duck")

	err := service.DeleteMe(context.Background(), registered.SessionToken, "Strong1!")

	if !errors.Is(err, mediaErr) {
		t.Fatalf("DeleteMe() error = %v, want the media failure", err)
	}
	if !userExists(store, registered.User.ID) {
		t.Fatal("account was deleted even though its media could not be removed")
	}
}

func TestPurgeExpiredBansDeletesOnlyAccountsPastTheirDeadline(t *testing.T) {
	store := NewMemoryStore()
	media := &recordingMediaDeleter{}
	service := NewService(ServiceConfig{PasswordPepper: "test-pepper", SessionDays: 14, ProfileMedia: media}, store)
	now := time.Date(2026, 11, 4, 12, 0, 0, 0, time.UTC)
	expired := registerUser(t, service, "expired").User.ID
	appealing := registerUser(t, service, "appealing").User.ID
	active := registerUser(t, service, "active").User.ID
	banUser(store, expired, now.Add(-time.Minute), "https://cdn.example.com/expired.png")
	banUser(store, appealing, now.Add(time.Hour), "https://cdn.example.com/appealing.png")

	purged, err := service.PurgeExpiredBans(context.Background(), now)

	if err != nil {
		t.Fatalf("PurgeExpiredBans() error = %v", err)
	}
	if purged != 1 {
		t.Fatalf("purged = %d, want 1", purged)
	}
	if userExists(store, expired) {
		t.Fatal("expired ban was not deleted")
	}
	if !userExists(store, appealing) || !userExists(store, active) {
		t.Fatal("deleted an account that was not past its deadline")
	}
	if len(media.deletedFor) != 1 || *media.deletedFor[0] != "https://cdn.example.com/expired.png" {
		t.Fatalf("media deletions = %v, want only the expired account", media.deletedFor)
	}
}

func TestPurgeExpiredBansSkipsAccountAfterUnban(t *testing.T) {
	store := NewMemoryStore()
	service := NewService(ServiceConfig{PasswordPepper: "test-pepper", SessionDays: 14}, store)
	now := time.Date(2026, 11, 4, 12, 0, 0, 0, time.UTC)
	userID := registerUser(t, service, "pardoned").User.ID
	banUser(store, userID, now.Add(-time.Minute), "https://cdn.example.com/pardoned.png")
	store.mu.Lock()
	user := store.users[userID]
	user.AccountStatus = "active"
	store.users[userID] = user
	store.mu.Unlock()

	purged, err := service.PurgeExpiredBans(context.Background(), now)

	if err != nil || purged != 0 {
		t.Fatalf("PurgeExpiredBans() = %d, %v, want 0, nil", purged, err)
	}
	if !userExists(store, userID) {
		t.Fatal("deleted an account whose ban was lifted")
	}
}

func TestPurgeExpiredBansKeepsAccountWhenMediaDeletionFails(t *testing.T) {
	store := NewMemoryStore()
	mediaErr := errors.New("r2 unavailable")
	media := &recordingMediaDeleter{err: mediaErr}
	service := NewService(ServiceConfig{PasswordPepper: "test-pepper", SessionDays: 14, ProfileMedia: media}, store)
	now := time.Date(2026, 11, 4, 12, 0, 0, 0, time.UTC)
	userID := registerUser(t, service, "retry").User.ID
	banUser(store, userID, now.Add(-time.Minute), "https://cdn.example.com/retry.png")

	purged, err := service.PurgeExpiredBans(context.Background(), now)

	if purged != 0 || !errors.Is(err, mediaErr) {
		t.Fatalf("PurgeExpiredBans() = %d, %v, want 0 and the media failure", purged, err)
	}
	if !userExists(store, userID) {
		t.Fatal("account was deleted even though its media could not be removed")
	}
}

func TestLoginRejectsUnknownUserAsInvalidCredentials(t *testing.T) {
	service := NewService(ServiceConfig{PasswordPepper: "test-pepper", SessionDays: 14}, NewMemoryStore())

	_, err := service.Login(context.Background(), httpapi.LoginRequest{
		Identifier: "nobody",
		Password:   "Strong1!",
	}, httpapi.RequestInfo{})

	assertHTTPError(t, err, http.StatusUnauthorized, "Invalid credentials")
}

func TestLoginReturnsLookupFailureInsteadOfInvalidCredentials(t *testing.T) {
	lookupErr := errors.New("connection refused")
	store := failingLookupStore{MemoryStore: NewMemoryStore(), err: lookupErr}
	service := NewService(ServiceConfig{PasswordPepper: "test-pepper", SessionDays: 14}, store)

	_, err := service.Login(context.Background(), httpapi.LoginRequest{
		Identifier: "duck",
		Password:   "Strong1!",
	}, httpapi.RequestInfo{})

	if !errors.Is(err, lookupErr) {
		t.Fatalf("Login() error = %v, want the lookup failure", err)
	}
	var httpErr httpapi.HTTPError
	if errors.As(err, &httpErr) {
		t.Fatalf("Login() error = %#v, want an unexpected error that becomes a 500", httpErr)
	}
}

func TestMeRejectsUnknownSessionAsUnauthenticated(t *testing.T) {
	service := NewService(ServiceConfig{PasswordPepper: "test-pepper", SessionDays: 14}, NewMemoryStore())

	_, err := service.Me(context.Background(), "unknown-token")

	assertHTTPError(t, err, http.StatusUnauthorized, "Authentication required")
}

func TestMeReturnsLookupFailureInsteadOfUnauthenticated(t *testing.T) {
	lookupErr := errors.New("connection refused")
	store := failingLookupStore{MemoryStore: NewMemoryStore(), err: lookupErr}
	service := NewService(ServiceConfig{PasswordPepper: "test-pepper", SessionDays: 14}, store)

	_, err := service.Me(context.Background(), "session-token")

	if !errors.Is(err, lookupErr) {
		t.Fatalf("Me() error = %v, want the lookup failure", err)
	}
	var httpErr httpapi.HTTPError
	if errors.As(err, &httpErr) {
		t.Fatalf("Me() error = %#v, want an unexpected error that becomes a 500", httpErr)
	}
}

func TestSessionExpirySlidesWithActivity(t *testing.T) {
	store := NewMemoryStore()
	service := NewService(ServiceConfig{PasswordPepper: "test-pepper", SessionDays: 7}, store)
	registered, err := service.Register(context.Background(), httpapi.RegisterRequest{
		Email:         "duck@example.com",
		Username:      "duck",
		Password:      "Strong1!",
		AgeConfirmed:  true,
		AcceptedTerms: true,
	}, httpapi.RequestInfo{})
	if err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	sessionHash := hashToken(registered.SessionToken)

	// Simulate a user returning after three days of inactivity.
	store.mu.Lock()
	session := store.sessions[sessionHash]
	session.LastSeenAt = time.Now().UTC().Add(-3 * 24 * time.Hour)
	session.ExpiresAt = time.Now().UTC().Add(4 * 24 * time.Hour)
	store.sessions[sessionHash] = session
	store.mu.Unlock()

	if _, err := service.Me(context.Background(), registered.SessionToken); err != nil {
		t.Fatalf("Me() error = %v", err)
	}

	store.mu.Lock()
	touched := store.sessions[sessionHash]
	store.mu.Unlock()
	wantExpiry := time.Now().UTC().Add(7 * 24 * time.Hour)
	if touched.ExpiresAt.Before(wantExpiry.Add(-time.Minute)) {
		t.Fatalf("ExpiresAt = %v, want slid to ~%v", touched.ExpiresAt, wantExpiry)
	}
	if time.Since(touched.LastSeenAt) > time.Minute {
		t.Fatalf("LastSeenAt = %v, want refreshed to now", touched.LastSeenAt)
	}

	// A second request right away is throttled and must not write again.
	if _, err := service.Me(context.Background(), registered.SessionToken); err != nil {
		t.Fatalf("Me() error = %v", err)
	}
	store.mu.Lock()
	throttled := store.sessions[sessionHash]
	store.mu.Unlock()
	if !throttled.ExpiresAt.Equal(touched.ExpiresAt) || !throttled.LastSeenAt.Equal(touched.LastSeenAt) {
		t.Fatalf("session touched again within throttle window: %#v", throttled)
	}
}

func TestUpdateMeTrimsBioForAuthenticatedSession(t *testing.T) {
	service := NewService(ServiceConfig{PasswordPepper: "test-pepper", SessionDays: 14}, NewMemoryStore())
	registered, err := service.Register(context.Background(), httpapi.RegisterRequest{
		Email:         "duck@example.com",
		Username:      "duck",
		Password:      "Strong1!",
		AgeConfirmed:  true,
		AcceptedTerms: true,
	}, httpapi.RequestInfo{})
	if err != nil {
		t.Fatalf("Register() error = %v", err)
	}

	updated, err := service.UpdateMe(context.Background(), registered.SessionToken, httpapi.UpdateProfileRequest{Bio: pointer("  pond critic  ")})
	if err != nil {
		t.Fatalf("UpdateMe() error = %v", err)
	}
	if updated.Bio != "pond critic" {
		t.Fatalf("Bio = %q, want trimmed bio", updated.Bio)
	}
}

func TestDeleteMeRequiresPasswordAndRemovesAccount(t *testing.T) {
	service := NewService(ServiceConfig{PasswordPepper: "test-pepper", SessionDays: 14}, NewMemoryStore())
	registered, err := service.Register(context.Background(), httpapi.RegisterRequest{
		Email:         "duck@example.com",
		Username:      "duck",
		Password:      "Strong1!",
		AgeConfirmed:  true,
		AcceptedTerms: true,
	}, httpapi.RequestInfo{})
	if err != nil {
		t.Fatalf("Register() error = %v", err)
	}

	err = service.DeleteMe(context.Background(), registered.SessionToken, "wrong-pass")
	assertHTTPError(t, err, http.StatusUnauthorized, "Invalid credentials")

	if err = service.DeleteMe(context.Background(), registered.SessionToken, "Strong1!"); err != nil {
		t.Fatalf("DeleteMe() error = %v", err)
	}
	_, err = service.Me(context.Background(), registered.SessionToken)
	assertHTTPError(t, err, http.StatusUnauthorized, "Authentication required")
}

func TestRequestPasswordResetStoresTokenAndDoesNotRevealMissingUsers(t *testing.T) {
	store := NewMemoryStore()
	mailer := &recordingEmailSender{}
	service := NewService(ServiceConfig{
		PasswordPepper:               "test-pepper",
		PasswordResetFrontendBaseURL: "https://app.quacktrack.test/",
		PasswordResetTokenMinutes:    30,
		EmailSender:                  mailer,
	}, store)
	registered, err := service.Register(context.Background(), httpapi.RegisterRequest{
		Email:         "duck@example.com",
		Username:      "duck",
		Password:      "Strong1!",
		AgeConfirmed:  true,
		AcceptedTerms: true,
	}, httpapi.RequestInfo{})
	if err != nil {
		t.Fatalf("Register() error = %v", err)
	}

	if err := service.RequestPasswordReset(context.Background(), " DUCK@example.com "); err != nil {
		t.Fatalf("RequestPasswordReset() error = %v", err)
	}
	if len(store.passwordResetTokens) != 1 || store.passwordResetTokens[0].UserID != registered.User.ID || store.passwordResetTokens[0].TokenHash == "" {
		t.Fatalf("passwordResetTokens = %#v, want one token for registered user", store.passwordResetTokens)
	}
	if len(mailer.passwordResetMessages) != 1 {
		t.Fatalf("passwordResetMessages = %#v, want one password reset email", mailer.passwordResetMessages)
	}
	resetMessage := mailer.passwordResetMessages[0]
	if resetMessage.to != "duck@example.com" || !strings.HasPrefix(resetMessage.url, "https://app.quacktrack.test/reset-password?token=") {
		t.Fatalf("password reset message = %#v, want recipient and frontend reset URL", resetMessage)
	}
	resetURL, err := url.Parse(resetMessage.url)
	if err != nil {
		t.Fatalf("parse reset URL: %v", err)
	}
	if got := hashOpaqueToken(resetURL.Query().Get("token")); got != store.passwordResetTokens[0].TokenHash {
		t.Fatalf("stored token hash = %q, want hash of emailed reset token %q", store.passwordResetTokens[0].TokenHash, got)
	}

	if err := service.RequestPasswordReset(context.Background(), "missing@example.com"); err != nil {
		t.Fatalf("RequestPasswordReset missing user error = %v", err)
	}
	if len(store.passwordResetTokens) != 1 {
		t.Fatalf("passwordResetTokens = %#v, want missing user ignored", store.passwordResetTokens)
	}
	if len(mailer.passwordResetMessages) != 1 {
		t.Fatalf("passwordResetMessages = %#v, want missing user ignored", mailer.passwordResetMessages)
	}
}

func TestRequestPasswordResetReturnsEmailSenderErrors(t *testing.T) {
	store := NewMemoryStore()
	service := NewService(ServiceConfig{PasswordPepper: "test-pepper", EmailSender: failingEmailSender{}}, store)
	if _, err := service.Register(context.Background(), httpapi.RegisterRequest{
		Email:         "duck@example.com",
		Username:      "duck",
		Password:      "Strong1!",
		AgeConfirmed:  true,
		AcceptedTerms: true,
	}, httpapi.RequestInfo{}); err != nil {
		t.Fatalf("Register() error = %v", err)
	}

	err := service.RequestPasswordReset(context.Background(), "duck@example.com")
	if !errors.Is(err, errEmailSendFailed) {
		t.Fatalf("RequestPasswordReset() error = %v, want email sender failure", err)
	}
}

func TestResetPasswordConsumesTokenUpdatesPasswordAndRevokesSessions(t *testing.T) {
	store := NewMemoryStore()
	service := NewService(ServiceConfig{PasswordPepper: "test-pepper"}, store)
	registered, err := service.Register(context.Background(), httpapi.RegisterRequest{
		Email:         "duck@example.com",
		Username:      "duck",
		Password:      "Strong1!",
		AgeConfirmed:  true,
		AcceptedTerms: true,
	}, httpapi.RequestInfo{})
	if err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	if err := store.SavePasswordResetToken(context.Background(), PasswordResetToken{
		UserID:    registered.User.ID,
		TokenHash: hashOpaqueToken("raw-reset-token"),
		ExpiresAt: time.Now().UTC().Add(time.Hour),
	}); err != nil {
		t.Fatalf("SavePasswordResetToken() error = %v", err)
	}

	if err := service.ResetPassword(context.Background(), httpapi.ResetPasswordRequest{Token: " raw-reset-token ", NewPassword: "NewStrong1!", ConfirmPassword: "NewStrong1!"}); err != nil {
		t.Fatalf("ResetPassword() error = %v", err)
	}
	if store.passwordResetTokens[0].UsedAt == nil {
		t.Fatalf("token = %#v, want used_at set", store.passwordResetTokens[0])
	}
	if _, err = service.Login(context.Background(), httpapi.LoginRequest{Identifier: "duck", Password: "NewStrong1!"}, httpapi.RequestInfo{}); err != nil {
		t.Fatalf("Login with new password error = %v", err)
	}
	_, err = service.Me(context.Background(), registered.SessionToken)
	assertHTTPError(t, err, http.StatusUnauthorized, "Authentication required")

	err = service.ResetPassword(context.Background(), httpapi.ResetPasswordRequest{Token: "raw-reset-token", NewPassword: "Mismatch1!", ConfirmPassword: "Other1!"})
	assertHTTPError(t, err, http.StatusBadRequest, "Passwords do not match")
}

func TestEmailVerificationResendAndVerify(t *testing.T) {
	store := NewMemoryStore()
	mailer := &recordingEmailSender{}
	service := NewService(ServiceConfig{
		EmailVerificationBackendBaseURL: "https://api.quacktrack.test/",
		EmailVerificationTokenMinutes:   60,
		EmailSender:                     mailer,
	}, store)
	registered, err := service.Register(context.Background(), httpapi.RegisterRequest{
		Email:         "duck@example.com",
		Username:      "duck",
		Password:      "Strong1!",
		AgeConfirmed:  true,
		AcceptedTerms: true,
	}, httpapi.RequestInfo{})
	if err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	if len(store.emailVerificationTokens) != 1 || len(mailer.verificationMessages) != 1 {
		t.Fatalf("register tokens=%#v messages=%#v, want verification token and email", store.emailVerificationTokens, mailer.verificationMessages)
	}
	registerURL, err := url.Parse(mailer.verificationMessages[0].url)
	if err != nil {
		t.Fatalf("parse register verification URL: %v", err)
	}
	if got := hashOpaqueToken(registerURL.Query().Get("token")); got != store.emailVerificationTokens[0].TokenHash {
		t.Fatalf("stored register token hash = %q, want hash of emailed token %q", store.emailVerificationTokens[0].TokenHash, got)
	}

	if err := service.ResendVerificationEmail(context.Background(), registered.User.ID); err != nil {
		t.Fatalf("ResendVerificationEmail() error = %v", err)
	}
	if len(store.emailVerificationTokens) != 2 || store.emailVerificationTokens[1].UserID != registered.User.ID {
		t.Fatalf("emailVerificationTokens = %#v, want token for registered user", store.emailVerificationTokens)
	}
	if len(mailer.verificationMessages) != 2 {
		t.Fatalf("verificationMessages = %#v, want register and resend email", mailer.verificationMessages)
	}
	resendMessage := mailer.verificationMessages[1]
	if resendMessage.to != "duck@example.com" || !strings.HasPrefix(resendMessage.url, "https://api.quacktrack.test/api/auth/verify-email?token=") {
		t.Fatalf("verification message = %#v, want recipient and backend verify URL", resendMessage)
	}
	resendURL, err := url.Parse(resendMessage.url)
	if err != nil {
		t.Fatalf("parse resend verification URL: %v", err)
	}
	if got := hashOpaqueToken(resendURL.Query().Get("token")); got != store.emailVerificationTokens[1].TokenHash {
		t.Fatalf("stored resend token hash = %q, want hash of emailed token %q", store.emailVerificationTokens[1].TokenHash, got)
	}

	if err := store.SaveEmailVerificationToken(context.Background(), EmailVerificationToken{
		UserID:    registered.User.ID,
		TokenHash: hashOpaqueToken("raw-verify-token"),
		ExpiresAt: time.Now().UTC().Add(time.Hour),
	}); err != nil {
		t.Fatalf("SaveEmailVerificationToken() error = %v", err)
	}
	if err := service.VerifyEmail(context.Background(), " raw-verify-token "); err != nil {
		t.Fatalf("VerifyEmail() error = %v", err)
	}
	user, err := service.Me(context.Background(), registered.SessionToken)
	if err != nil {
		t.Fatalf("Me() error = %v", err)
	}
	if !user.EmailVerified || store.emailVerificationTokens[2].UsedAt == nil {
		t.Fatalf("user=%#v tokens=%#v, want verified user and consumed token", user, store.emailVerificationTokens)
	}
}

func TestRegisterIgnoresVerificationEmailSenderErrors(t *testing.T) {
	store := NewMemoryStore()
	service := NewService(ServiceConfig{EmailSender: failingEmailSender{}}, store)

	registered, err := service.Register(context.Background(), httpapi.RegisterRequest{
		Email:         "duck@example.com",
		Username:      "duck",
		Password:      "Strong1!",
		AgeConfirmed:  true,
		AcceptedTerms: true,
	}, httpapi.RequestInfo{})
	if err != nil {
		t.Fatalf("Register() error = %v, want email failure ignored", err)
	}
	if registered.User.ID == "" || len(store.emailVerificationTokens) != 1 {
		t.Fatalf("registered=%#v tokens=%#v, want user and saved verification token", registered, store.emailVerificationTokens)
	}
}

func assertHTTPError(t *testing.T, err error, status int, message string) {
	t.Helper()
	httpErr, ok := err.(httpapi.HTTPError)
	if !ok {
		t.Fatalf("error = %T %[1]v, want httpapi.HTTPError", err)
	}
	if httpErr.Status != status || httpErr.Message != message {
		t.Fatalf("HTTPError = (%d, %q), want (%d, %q)", httpErr.Status, httpErr.Message, status, message)
	}
}

func pointer[T any](value T) *T {
	return &value
}

type emailMessage struct {
	to  string
	url string
}

type recordingEmailSender struct {
	passwordResetMessages []emailMessage
	verificationMessages  []emailMessage
}

func (s *recordingEmailSender) SendPasswordResetEmail(_ context.Context, to string, resetURL string) error {
	s.passwordResetMessages = append(s.passwordResetMessages, emailMessage{to: to, url: resetURL})
	return nil
}

func (s *recordingEmailSender) SendVerificationEmail(_ context.Context, to string, verificationURL string) error {
	s.verificationMessages = append(s.verificationMessages, emailMessage{to: to, url: verificationURL})
	return nil
}

var errEmailSendFailed = errors.New("email send failed")

type failingEmailSender struct{}

func (f failingEmailSender) SendPasswordResetEmail(context.Context, string, string) error {
	return errEmailSendFailed
}

func (f failingEmailSender) SendVerificationEmail(context.Context, string, string) error {
	return errEmailSendFailed
}

func TestLoginWorksOnceASuspensionHasEnded(t *testing.T) {
	store := NewMemoryStore()
	service := NewService(ServiceConfig{PasswordPepper: "test-pepper", SessionDays: 14}, store)
	userID := registerUser(t, service, "duck").User.ID
	login := func() error {
		_, err := service.Login(context.Background(), httpapi.LoginRequest{Identifier: "duck", Password: "Strong1!"}, httpapi.RequestInfo{})
		return err
	}
	suspendUser(store, userID, time.Now().Add(time.Hour))
	assertHTTPError(t, login(), http.StatusUnauthorized, "Invalid credentials")

	suspendUser(store, userID, time.Now().Add(-time.Minute))
	if err := login(); err != nil {
		t.Fatalf("Login() after the suspension ended error = %v", err)
	}
}

func TestLiftExpiredSuspensionsLeavesBansAndRunningSuspensions(t *testing.T) {
	store := NewMemoryStore()
	service := NewService(ServiceConfig{PasswordPepper: "test-pepper", SessionDays: 14}, store)
	now := time.Date(2026, 11, 4, 12, 0, 0, 0, time.UTC)
	ended := registerUser(t, service, "ended").User.ID
	running := registerUser(t, service, "running").User.ID
	banned := registerUser(t, service, "banned").User.ID
	suspendUser(store, ended, now)
	suspendUser(store, running, now.Add(time.Minute))
	banUser(store, banned, now.Add(-time.Minute), "https://cdn.example.com/banned.png")

	lifted, err := service.LiftExpiredSuspensions(context.Background(), now)

	if err != nil || lifted != 1 {
		t.Fatalf("LiftExpiredSuspensions() = %d, %v, want 1, nil", lifted, err)
	}
	for userID, want := range map[string]string{ended: "active", running: "suspended", banned: "banned"} {
		if got := store.users[userID].AccountStatus; got != want {
			t.Fatalf("status of %s = %q, want %q", store.users[userID].Username, got, want)
		}
	}
}

func suspendUser(store *MemoryStore, userID string, end time.Time) {
	store.mu.Lock()
	defer store.mu.Unlock()
	user := store.users[userID]
	user.AccountStatus = "suspended"
	store.users[userID] = user
	store.suspensionEnds[userID] = end
}
