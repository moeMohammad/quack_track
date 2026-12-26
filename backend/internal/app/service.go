package app

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
	"uuid"

	"quacktrack/backend/internal/auth"
	"quacktrack/backend/internal/httpapi"
)

// These let callers tell a missing record from a failed lookup, so a database
// outage isn't reported to users as a wrong password or an expired session.
var (
	ErrUserNotFound                   = errors.New("user not found")
	ErrSessionNotFound                = errors.New("session not found")
	ErrCredentialNotFound             = errors.New("credential not found")
	ErrPasswordResetTokenNotFound     = errors.New("password reset token not found")
	ErrEmailVerificationTokenNotFound = errors.New("email verification token not found")
)

type ServiceConfig struct {
	PasswordPepper                  string
	SessionDays                     int
	PasswordResetTokenMinutes       int
	EmailVerificationTokenMinutes   int
	PasswordResetFrontendBaseURL    string
	EmailVerificationBackendBaseURL string
	EmailSender                     EmailSender
	ProfileMedia                    ProfileMediaDeleter
}

type Service struct {
	config ServiceConfig
	store  Store
}

// The signup page (frontend/src/pages/SignupPage.tsx) applies the same patterns.
var (
	usernamePattern = regexp.MustCompile(`^[A-Za-z0-9_. ]+$`)
	emailPattern    = regexp.MustCompile(`^[^\s@[:cntrl:]]+@[^\s@[:cntrl:]]+\.[^\s@[:cntrl:]]+$`)
)

const maxEmailLength = 254

// banPurgeBatchSize bounds one purge run; anything left waits for the next.
const banPurgeBatchSize = 50

// ProfileMediaDeleter removes a user's stored avatar and banner objects.
type ProfileMediaDeleter interface {
	DeleteUserMedia(ctx context.Context, avatarURL *string, bannerURL *string) error
}

type noProfileMedia struct{}

func (noProfileMedia) DeleteUserMedia(context.Context, *string, *string) error {
	return nil
}

type EmailSender interface {
	SendPasswordResetEmail(ctx context.Context, to string, resetURL string) error
	SendVerificationEmail(ctx context.Context, to string, verificationURL string) error
}

type NoopEmailSender struct{}

func (NoopEmailSender) SendPasswordResetEmail(context.Context, string, string) error {
	return nil
}

func (NoopEmailSender) SendVerificationEmail(context.Context, string, string) error {
	return nil
}

type Store interface {
	CreateUser(ctx context.Context, user User, passwordHash string) (User, error)
	FindUserByIdentifier(ctx context.Context, identifier string) (User, Credential, error)
	FindUserByEmail(ctx context.Context, email string) (User, error)
	FindUserByID(ctx context.Context, userID string) (User, error)
	FindUserByUsername(ctx context.Context, username string) (User, error)
	FindUserBySessionHash(ctx context.Context, sessionHash string, now time.Time) (User, time.Time, error)
	FindCredentialByUserID(ctx context.Context, userID string) (Credential, error)
	UpsertCredential(ctx context.Context, credential Credential) error
	UpdateUserProfile(ctx context.Context, userID string, bio *string) (User, error)
	MarkUserEmailVerified(ctx context.Context, userID string, verifiedAt time.Time) error
	DeleteUser(ctx context.Context, userID string) error
	ExportUserData(ctx context.Context, userID string) (map[string]json.RawMessage, error)
	FindUsersPastBanDeadline(ctx context.Context, now time.Time, limit int) ([]User, error)
	IsPastBanDeadline(ctx context.Context, userID string, now time.Time) (bool, error)
	DeleteBannedUser(ctx context.Context, userID string, now time.Time) (bool, error)
	LiftExpiredSuspensions(ctx context.Context, now time.Time) (int64, error)
	CreateSession(ctx context.Context, session Session) error
	TouchSession(ctx context.Context, sessionHash string, now time.Time, expiresAt time.Time) error
	RevokeSession(ctx context.Context, sessionHash string, now time.Time) error
	RevokeSessionsForUser(ctx context.Context, userID string, now time.Time) error
	SavePasswordResetToken(ctx context.Context, token PasswordResetToken) error
	FindPasswordResetToken(ctx context.Context, tokenHash string) (PasswordResetToken, error)
	MarkUnusedPasswordResetTokensUsedForUser(ctx context.Context, userID string, usedAt time.Time) error
	SaveEmailVerificationToken(ctx context.Context, token EmailVerificationToken) error
	FindEmailVerificationToken(ctx context.Context, tokenHash string) (EmailVerificationToken, error)
	MarkUnusedEmailVerificationTokensUsedForUser(ctx context.Context, userID string, usedAt time.Time) error
	SearchActiveUsers(ctx context.Context, query string, limit int) ([]User, error)
	ListFollowingUsers(ctx context.Context, userID string, limit int) ([]User, error)
	ListFollowerUsers(ctx context.Context, userID string, limit int) ([]User, error)
	CountFollowers(ctx context.Context, userID string) (int64, error)
	CountFollowing(ctx context.Context, userID string) (int64, error)
	IsFollowing(ctx context.Context, followerID string, followeeID string) (bool, error)
	SaveFollow(ctx context.Context, followerID string, followeeID string) error
	DeleteFollow(ctx context.Context, followerID string, followeeID string) error
	ProfileStats(ctx context.Context, userID string) (httpapi.ProfileStatsResponse, error)
}

type User struct {
	ID                string
	Email             string
	Username          string
	Role              string
	IsCritic          bool
	Bio               string
	AvatarURL         *string
	BannerURL         *string
	EmailVerifiedAt   *time.Time
	IsActive          bool
	AccountStatus     string
	CreatedAt         time.Time
	ProfileVisibility string
}

type Credential struct {
	UserID       string
	PasswordHash string
}

type Session struct {
	ID         string
	UserID     string
	TokenHash  string
	ExpiresAt  time.Time
	IPAddress  string
	UserAgent  string
	LastSeenAt time.Time
	CreatedAt  time.Time
	RevokedAt  *time.Time
}

type PasswordResetToken struct {
	ID        string
	UserID    string
	TokenHash string
	ExpiresAt time.Time
	UsedAt    *time.Time
	CreatedAt time.Time
}

type EmailVerificationToken struct {
	ID        string
	UserID    string
	TokenHash string
	ExpiresAt time.Time
	UsedAt    *time.Time
	CreatedAt time.Time
}

func NewService(config ServiceConfig, store Store) *Service {
	config.SessionDays = cmp.Or(config.SessionDays, 14)
	config.PasswordResetTokenMinutes = cmp.Or(config.PasswordResetTokenMinutes, 60)
	config.EmailVerificationTokenMinutes = cmp.Or(config.EmailVerificationTokenMinutes, 60)
	if config.EmailSender == nil {
		config.EmailSender = NoopEmailSender{}
	}
	if config.ProfileMedia == nil {
		config.ProfileMedia = noProfileMedia{}
	}
	return &Service{config: config, store: store}
}

func (s *Service) Register(ctx context.Context, request httpapi.RegisterRequest, info httpapi.RequestInfo) (httpapi.SessionAuthResult, error) {
	email := strings.ToLower(strings.TrimSpace(request.Email))
	username := normalizeUsername(request.Username)
	if err := validateStrongPassword(request.Password); err != nil {
		return httpapi.SessionAuthResult{}, err
	}
	if len(username) < 3 || len(username) > 30 {
		return httpapi.SessionAuthResult{}, httpapi.NewHTTPError(400, "Username must be 3-30 characters")
	}
	if !usernamePattern.MatchString(username) {
		return httpapi.SessionAuthResult{}, httpapi.NewHTTPError(400, "Username can only contain letters, digits, dots, underscores, and spaces")
	}
	if len(email) > maxEmailLength || !emailPattern.MatchString(email) {
		return httpapi.SessionAuthResult{}, httpapi.NewHTTPError(400, "Enter a valid email")
	}
	if !request.AgeConfirmed {
		return httpapi.SessionAuthResult{}, httpapi.NewHTTPError(400, "You must confirm you are at least 16 years old")
	}
	if !request.AcceptedTerms {
		return httpapi.SessionAuthResult{}, httpapi.NewHTTPError(400, "You must accept the Terms of Service")
	}

	passwordHash, err := auth.HashPassword(request.Password, s.config.PasswordPepper)
	if err != nil {
		return httpapi.SessionAuthResult{}, err
	}
	now := time.Now().UTC()
	user, err := s.store.CreateUser(ctx, User{
		ID:                newUUID(),
		Email:             email,
		Username:          username,
		Role:              "user",
		Bio:               "",
		IsActive:          true,
		AccountStatus:     "active",
		CreatedAt:         now,
		ProfileVisibility: "public",
	}, passwordHash)
	if err != nil {
		return httpapi.SessionAuthResult{}, err
	}
	var (
		sessionResult httpapi.SessionAuthResult
		sessionErr    error
		wg            sync.WaitGroup
	)
	wg.Go(func() { _ = s.createEmailVerificationToken(ctx, user) })
	wg.Go(func() { sessionResult, sessionErr = s.issueSession(ctx, user, info, now) })
	wg.Wait()
	return sessionResult, sessionErr
}

func (s *Service) Login(ctx context.Context, request httpapi.LoginRequest, info httpapi.RequestInfo) (httpapi.SessionAuthResult, error) {
	if len(request.Password) < 8 || utf8.RuneCountInString(request.Password) > 120 {
		return httpapi.SessionAuthResult{}, httpapi.NewHTTPError(401, "Invalid credentials")
	}
	user, credential, err := s.store.FindUserByIdentifier(ctx, strings.TrimSpace(request.Identifier))
	if errors.Is(err, ErrUserNotFound) {
		return httpapi.SessionAuthResult{}, httpapi.NewHTTPError(401, "Invalid credentials")
	}
	if err != nil {
		return httpapi.SessionAuthResult{}, fmt.Errorf("find user for login: %w", err)
	}
	if user.AccountStatus == "suspended" {
		if user, err = s.liftSuspensionIfExpired(ctx, user); err != nil {
			return httpapi.SessionAuthResult{}, err
		}
	}
	if !user.IsActive || user.AccountStatus != "active" {
		return httpapi.SessionAuthResult{}, httpapi.NewHTTPError(401, "Invalid credentials")
	}
	if !auth.CheckPassword(request.Password, credential.PasswordHash, s.config.PasswordPepper) {
		return httpapi.SessionAuthResult{}, httpapi.NewHTTPError(401, "Invalid credentials")
	}
	return s.issueSession(ctx, user, info, time.Now().UTC())
}

func (s *Service) Logout(ctx context.Context, token string) error {
	if token == "" {
		return nil
	}
	return s.store.RevokeSession(ctx, auth.HashToken(token), time.Now().UTC())
}

func (s *Service) Me(ctx context.Context, token string) (httpapi.AuthUser, error) {
	user, err := s.authenticatedUser(ctx, token)
	if err != nil {
		return httpapi.AuthUser{}, err
	}
	return toAuthUser(user), nil
}

func (s *Service) PublicUserByUsername(ctx context.Context, username string) (httpapi.AuthUser, error) {
	user, err := s.findProfileUser(ctx, username)
	if err != nil {
		return httpapi.AuthUser{}, err
	}
	return toAuthUser(user), nil
}

func (s *Service) SearchUsers(ctx context.Context, rawQuery string) ([]httpapi.UserSummaryResponse, error) {
	query := strings.TrimSpace(rawQuery)
	if len(query) < 2 {
		return []httpapi.UserSummaryResponse{}, nil
	}
	users, err := s.store.SearchActiveUsers(ctx, query, 12)
	if err != nil {
		return nil, err
	}
	return toUserSummaries(users), nil
}

func (s *Service) GetProfile(ctx context.Context, username string, viewerID *string) (httpapi.UserProfileResponse, error) {
	user, err := s.findProfileUser(ctx, username)
	if err != nil {
		return httpapi.UserProfileResponse{}, err
	}
	return s.toProfileResponse(ctx, user, viewerID)
}

func (s *Service) ListFollowing(ctx context.Context, username string) ([]httpapi.UserSummaryResponse, error) {
	user, err := s.findProfileUser(ctx, username)
	if err != nil {
		return nil, err
	}
	users, err := s.store.ListFollowingUsers(ctx, user.ID, 12)
	if err != nil {
		return nil, err
	}
	return toUserSummaries(users), nil
}

func (s *Service) ListFollowers(ctx context.Context, username string) ([]httpapi.UserSummaryResponse, error) {
	user, err := s.findProfileUser(ctx, username)
	if err != nil {
		return nil, err
	}
	users, err := s.store.ListFollowerUsers(ctx, user.ID, 12)
	if err != nil {
		return nil, err
	}
	return toUserSummaries(users), nil
}

func (s *Service) Follow(ctx context.Context, username string, viewerID string) (httpapi.UserProfileResponse, error) {
	target, err := s.requireFollowTarget(ctx, username, viewerID)
	if err != nil {
		return httpapi.UserProfileResponse{}, err
	}
	if err := s.store.SaveFollow(ctx, viewerID, target.ID); err != nil {
		return httpapi.UserProfileResponse{}, err
	}
	return s.toProfileResponse(ctx, target, &viewerID)
}

func (s *Service) Unfollow(ctx context.Context, username string, viewerID string) (httpapi.UserProfileResponse, error) {
	target, err := s.requireFollowTarget(ctx, username, viewerID)
	if err != nil {
		return httpapi.UserProfileResponse{}, err
	}
	if err := s.store.DeleteFollow(ctx, viewerID, target.ID); err != nil {
		return httpapi.UserProfileResponse{}, err
	}
	return s.toProfileResponse(ctx, target, &viewerID)
}

func (s *Service) UpdateMe(ctx context.Context, token string, request httpapi.UpdateProfileRequest) (httpapi.AuthUser, error) {
	user, err := s.authenticatedUser(ctx, token)
	if err != nil {
		return httpapi.AuthUser{}, err
	}
	var bio *string
	if request.Bio != nil {
		if utf8.RuneCountInString(*request.Bio) > 280 {
			return httpapi.AuthUser{}, httpapi.NewHTTPError(400, "Bio must be 280 characters or fewer")
		}
		trimmed := strings.TrimSpace(*request.Bio)
		bio = &trimmed
	}
	updated, err := s.store.UpdateUserProfile(ctx, user.ID, bio)
	if err != nil {
		return httpapi.AuthUser{}, err
	}
	return toAuthUser(updated), nil
}

// ExportMe returns everything held about the signed-in user, in a form they can
// keep or take elsewhere.
func (s *Service) ExportMe(ctx context.Context, token string) (map[string]any, error) {
	user, err := s.authenticatedUser(ctx, token)
	if err != nil {
		return nil, err
	}
	sections, err := s.store.ExportUserData(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	export := map[string]any{
		"format":     "quacktrack-export",
		"version":    1,
		"exportedAt": time.Now().UTC().Format(time.RFC3339),
	}
	for name, section := range sections {
		export[name] = section
	}
	return export, nil
}

func (s *Service) DeleteMe(ctx context.Context, token string, password string) error {
	user, err := s.authenticatedUser(ctx, token)
	if err != nil {
		return err
	}
	if len(password) < 8 || utf8.RuneCountInString(password) > 120 {
		return httpapi.NewHTTPError(401, "Invalid credentials")
	}
	credential, err := s.store.FindCredentialByUserID(ctx, user.ID)
	if errors.Is(err, ErrCredentialNotFound) {
		return httpapi.NewHTTPError(401, "Invalid credentials")
	}
	if err != nil {
		return fmt.Errorf("find credential for account deletion: %w", err)
	}
	if !auth.CheckPassword(password, credential.PasswordHash, s.config.PasswordPepper) {
		return httpapi.NewHTTPError(401, "Invalid credentials")
	}
	// Media goes first: a failure here leaves the account in place to retry,
	// while the other order would lose the only record of the object keys.
	if err := s.config.ProfileMedia.DeleteUserMedia(ctx, user.AvatarURL, user.BannerURL); err != nil {
		return fmt.Errorf("delete profile media: %w", err)
	}
	return s.store.DeleteUser(ctx, user.ID)
}

// LiftExpiredSuspensions reactivates accounts whose suspension has ended.
func (s *Service) LiftExpiredSuspensions(ctx context.Context, now time.Time) (int64, error) {
	return s.store.LiftExpiredSuspensions(ctx, now)
}

// liftSuspensionIfExpired lets a user log in as soon as their suspension ends
// instead of waiting for the next hourly run.
func (s *Service) liftSuspensionIfExpired(ctx context.Context, user User) (User, error) {
	if _, err := s.store.LiftExpiredSuspensions(ctx, time.Now().UTC()); err != nil {
		return User{}, fmt.Errorf("lift expired suspensions: %w", err)
	}
	refreshed, err := s.store.FindUserByID(ctx, user.ID)
	if err != nil {
		return User{}, fmt.Errorf("reload user after suspension check: %w", err)
	}
	return refreshed, nil
}

// PurgeExpiredBans permanently deletes banned accounts whose appeal deadline
// has passed, as the ban email promises. One failed account doesn't stop the
// rest, and it stays in place for the next run.
func (s *Service) PurgeExpiredBans(ctx context.Context, now time.Time) (int, error) {
	users, err := s.store.FindUsersPastBanDeadline(ctx, now, banPurgeBatchSize)
	if err != nil {
		return 0, fmt.Errorf("find bans past deadline: %w", err)
	}
	purged := 0
	var failures []error
	for _, user := range users {
		// An appeal can be granted while earlier accounts are being purged.
		if expired, err := s.store.IsPastBanDeadline(ctx, user.ID, now); err != nil {
			failures = append(failures, fmt.Errorf("recheck ban for user %s: %w", user.ID, err))
			continue
		} else if !expired {
			continue
		}
		if err := s.config.ProfileMedia.DeleteUserMedia(ctx, user.AvatarURL, user.BannerURL); err != nil {
			failures = append(failures, fmt.Errorf("delete profile media for user %s: %w", user.ID, err))
			continue
		}
		deleted, err := s.store.DeleteBannedUser(ctx, user.ID, now)
		if err != nil {
			failures = append(failures, fmt.Errorf("delete banned user %s: %w", user.ID, err))
			continue
		}
		if deleted {
			purged++
		}
	}
	return purged, errors.Join(failures...)
}

func (s *Service) RequestPasswordReset(ctx context.Context, rawEmail string) error {
	email := strings.ToLower(strings.TrimSpace(rawEmail))
	if email == "" {
		return httpapi.NewHTTPError(400, "Email is required")
	}
	user, err := s.store.FindUserByEmail(ctx, email)
	if errors.Is(err, ErrUserNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("find user for password reset: %w", err)
	}
	rawToken := auth.NewToken()
	now := time.Now().UTC()
	if err := s.store.SavePasswordResetToken(ctx, PasswordResetToken{
		ID:        newUUID(),
		UserID:    user.ID,
		TokenHash: auth.HashToken(rawToken),
		ExpiresAt: now.Add(time.Duration(s.config.PasswordResetTokenMinutes) * time.Minute),
		CreatedAt: now,
	}); err != nil {
		return err
	}
	return s.config.EmailSender.SendPasswordResetEmail(ctx, user.Email, s.passwordResetURL(rawToken))
}

func (s *Service) ResetPassword(ctx context.Context, request httpapi.ResetPasswordRequest) error {
	if request.NewPassword != request.ConfirmPassword {
		return httpapi.NewHTTPError(400, "Passwords do not match")
	}
	if err := validateStrongPassword(request.NewPassword); err != nil {
		return err
	}
	tokenHash := auth.HashToken(strings.TrimSpace(request.Token))
	now := time.Now().UTC()
	token, err := s.store.FindPasswordResetToken(ctx, tokenHash)
	if errors.Is(err, ErrPasswordResetTokenNotFound) {
		return httpapi.NewHTTPError(400, "Password reset link is invalid or expired")
	}
	if err != nil {
		return fmt.Errorf("find password reset token: %w", err)
	}
	if token.UsedAt != nil || !token.ExpiresAt.After(now) {
		return httpapi.NewHTTPError(400, "Password reset link is invalid or expired")
	}
	passwordHash, err := auth.HashPassword(request.NewPassword, s.config.PasswordPepper)
	if err != nil {
		return err
	}
	if err := s.store.UpsertCredential(ctx, Credential{UserID: token.UserID, PasswordHash: passwordHash}); err != nil {
		return err
	}
	if err := s.store.MarkUnusedPasswordResetTokensUsedForUser(ctx, token.UserID, now); err != nil {
		return err
	}
	return s.store.RevokeSessionsForUser(ctx, token.UserID, now)
}

func (s *Service) ResendVerificationEmail(ctx context.Context, userID string) error {
	user, err := s.store.FindUserByID(ctx, userID)
	if errors.Is(err, ErrUserNotFound) {
		return httpapi.NewHTTPError(404, "User not found")
	}
	if err != nil {
		return fmt.Errorf("find user for verification email: %w", err)
	}
	if user.EmailVerifiedAt != nil {
		return httpapi.NewHTTPError(400, "Email is already verified")
	}
	return s.createEmailVerificationToken(ctx, user)
}

func (s *Service) VerifyEmail(ctx context.Context, rawToken string) error {
	tokenHash := auth.HashToken(strings.TrimSpace(rawToken))
	now := time.Now().UTC()
	token, err := s.store.FindEmailVerificationToken(ctx, tokenHash)
	if errors.Is(err, ErrEmailVerificationTokenNotFound) {
		return httpapi.NewHTTPError(400, "Email verification link is invalid or expired")
	}
	if err != nil {
		return fmt.Errorf("find email verification token: %w", err)
	}
	user, err := s.store.FindUserByID(ctx, token.UserID)
	if errors.Is(err, ErrUserNotFound) {
		return httpapi.NewHTTPError(400, "Email verification link is invalid or expired")
	}
	if err != nil {
		return fmt.Errorf("find user for email verification: %w", err)
	}
	if user.EmailVerifiedAt != nil {
		return nil
	}
	if token.UsedAt != nil || !token.ExpiresAt.After(now) {
		return httpapi.NewHTTPError(400, "Email verification link is invalid or expired")
	}
	if err := s.store.MarkUserEmailVerified(ctx, user.ID, now); err != nil {
		return err
	}
	return s.store.MarkUnusedEmailVerificationTokensUsedForUser(ctx, user.ID, now)
}

func (s *Service) createEmailVerificationToken(ctx context.Context, user User) error {
	rawToken := auth.NewToken()
	now := time.Now().UTC()
	if err := s.store.SaveEmailVerificationToken(ctx, EmailVerificationToken{
		ID:        newUUID(),
		UserID:    user.ID,
		TokenHash: auth.HashToken(rawToken),
		ExpiresAt: now.Add(time.Duration(s.config.EmailVerificationTokenMinutes) * time.Minute),
		CreatedAt: now,
	}); err != nil {
		return err
	}
	return s.config.EmailSender.SendVerificationEmail(ctx, user.Email, s.emailVerificationURL(rawToken))
}

func (s *Service) passwordResetURL(rawToken string) string {
	baseURL := strings.TrimRight(s.config.PasswordResetFrontendBaseURL, "/")
	return baseURL + "/reset-password?token=" + url.QueryEscape(rawToken)
}

func (s *Service) emailVerificationURL(rawToken string) string {
	baseURL := strings.TrimRight(s.config.EmailVerificationBackendBaseURL, "/")
	return baseURL + "/api/auth/verify-email?token=" + url.QueryEscape(rawToken)
}

func (s *Service) findProfileUser(ctx context.Context, username string) (User, error) {
	user, err := s.store.FindUserByUsername(ctx, strings.TrimSpace(username))
	if errors.Is(err, ErrUserNotFound) {
		return User{}, httpapi.NewHTTPError(404, "User not found")
	}
	if err != nil {
		return User{}, fmt.Errorf("find user by username: %w", err)
	}
	if !user.IsActive {
		return User{}, httpapi.NewHTTPError(404, "User not found")
	}
	return user, nil
}

func (s *Service) requireFollowTarget(ctx context.Context, username string, viewerID string) (User, error) {
	target, err := s.findProfileUser(ctx, username)
	if err != nil {
		return User{}, err
	}
	if target.ID == viewerID {
		return User{}, httpapi.NewHTTPError(400, "You cannot follow yourself")
	}
	return target, nil
}

func (s *Service) toProfileResponse(ctx context.Context, user User, viewerID *string) (httpapi.UserProfileResponse, error) {
	isSelf := viewerID != nil && *viewerID == user.ID
	var (
		followers      int64
		followersErr   error
		followingCount int64
		followingErr   error
		isFollowing    bool
		isFollowingErr error
		stats          httpapi.ProfileStatsResponse
		statsErr       error
		wg             sync.WaitGroup
	)
	wg.Go(func() { followers, followersErr = s.store.CountFollowers(ctx, user.ID) })
	wg.Go(func() { followingCount, followingErr = s.store.CountFollowing(ctx, user.ID) })
	wg.Go(func() { stats, statsErr = s.store.ProfileStats(ctx, user.ID) })
	if viewerID != nil && !isSelf {
		wg.Go(func() { isFollowing, isFollowingErr = s.store.IsFollowing(ctx, *viewerID, user.ID) })
	}
	wg.Wait()
	if err := errors.Join(followersErr, followingErr, isFollowingErr, statsErr); err != nil {
		return httpapi.UserProfileResponse{}, err
	}
	return httpapi.UserProfileResponse{
		ID:             user.ID,
		Username:       user.Username,
		Role:           user.Role,
		IsCritic:       user.IsCritic,
		Bio:            user.Bio,
		AvatarURL:      user.AvatarURL,
		BannerURL:      user.BannerURL,
		EmailVerified:  user.EmailVerifiedAt != nil,
		CreatedAt:      user.CreatedAt.UTC().Format(time.RFC3339),
		FollowersCount: followers,
		FollowingCount: followingCount,
		IsFollowing:    isFollowing,
		IsSelf:         isSelf,
		Stats:          stats,
		Visibility:     user.ProfileVisibility,
	}, nil
}

func (s *Service) authenticatedUser(ctx context.Context, token string) (User, error) {
	if token == "" {
		return User{}, httpapi.NewHTTPError(401, "Authentication required")
	}
	now := time.Now().UTC()
	sessionHash := auth.HashToken(token)
	user, lastSeenAt, err := s.store.FindUserBySessionHash(ctx, sessionHash, now)
	if errors.Is(err, ErrSessionNotFound) {
		return User{}, httpapi.NewHTTPError(401, "Authentication required")
	}
	if err != nil {
		return User{}, fmt.Errorf("find user for session: %w", err)
	}
	if !user.IsActive || user.AccountStatus != "active" {
		return User{}, httpapi.NewHTTPError(401, "Authentication required")
	}
	// Sliding expiry: activity keeps the session alive, throttled to once per
	// hour in Go as well as SQL so hot requests skip the extra round-trip.
	if lastSeenAt.IsZero() || now.Sub(lastSeenAt) >= time.Hour {
		_ = s.store.TouchSession(ctx, sessionHash, now, now.Add(time.Duration(s.config.SessionDays)*24*time.Hour))
	}
	return user, nil
}

func (s *Service) issueSession(ctx context.Context, user User, info httpapi.RequestInfo, now time.Time) (httpapi.SessionAuthResult, error) {
	token := auth.NewToken()
	if err := s.store.CreateSession(ctx, Session{
		ID:         newUUID(),
		UserID:     user.ID,
		TokenHash:  auth.HashToken(token),
		ExpiresAt:  now.Add(time.Duration(s.config.SessionDays) * 24 * time.Hour),
		IPAddress:  info.IPAddress,
		UserAgent:  info.UserAgent,
		LastSeenAt: now,
		CreatedAt:  now,
	}); err != nil {
		return httpapi.SessionAuthResult{}, err
	}
	return httpapi.SessionAuthResult{User: toAuthUser(user), SessionToken: token}, nil
}

func toAuthUser(user User) httpapi.AuthUser {
	return httpapi.AuthUser{
		ID:            user.ID,
		Email:         user.Email,
		Username:      user.Username,
		Role:          user.Role,
		IsCritic:      user.IsCritic,
		Bio:           user.Bio,
		AvatarURL:     user.AvatarURL,
		BannerURL:     user.BannerURL,
		EmailVerified: user.EmailVerifiedAt != nil,
	}
}

func toUserSummaries(users []User) []httpapi.UserSummaryResponse {
	summaries := make([]httpapi.UserSummaryResponse, 0, len(users))
	for _, user := range users {
		summaries = append(summaries, httpapi.UserSummaryResponse{
			ID:        user.ID,
			Username:  user.Username,
			AvatarURL: user.AvatarURL,
			Role:      user.Role,
		})
	}
	return summaries
}

func normalizeUsername(username string) string {
	return strings.Join(strings.Fields(strings.TrimSpace(username)), " ")
}

func validateStrongPassword(password string) error {
	if length := utf8.RuneCountInString(password); length < 8 || length > 120 {
		return weakPasswordError()
	}
	var hasUpper, hasLower, hasDigit, hasSymbol bool
	for _, character := range password {
		switch {
		case unicode.IsUpper(character):
			hasUpper = true
		case unicode.IsLower(character):
			hasLower = true
		case unicode.IsDigit(character):
			hasDigit = true
		case !unicode.IsLetter(character) && !unicode.IsDigit(character):
			hasSymbol = true
		}
	}
	if !hasUpper || !hasLower || !hasDigit || !hasSymbol {
		return weakPasswordError()
	}
	return nil
}

func weakPasswordError() error {
	return httpapi.NewHTTPError(400, "Password must be 8-120 characters and include uppercase, lowercase, number, and symbol")
}

func newUUID() string {
	return uuid.NewV4().String()
}
