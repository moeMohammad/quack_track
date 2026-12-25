package moderation

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"
)

const maxReasonLength = 1000
const maxPreviewLength = 160

type Store interface {
	FindPostModerationTarget(context.Context, string) (Target, bool, error)
	FindReviewModerationTarget(context.Context, string) (Target, bool, error)
	DeletePost(context.Context, string, string, *string) (bool, error)
	DeleteReview(context.Context, string, string, *string) (bool, error)
	CreateDeletionNotification(context.Context, Notification) error
	CreateModerationWarning(context.Context, Warning) (int, error)
	SuspendUserForModeration(context.Context, Restriction) error
	BanUserForModeration(context.Context, Restriction) error
	RevokeUserSessions(context.Context, string) error
}

type EmailSender interface {
	SendWarningEmail(context.Context, string, string, string, int) error
	SendSuspensionEmail(context.Context, string, string, string, time.Time, string) error
	SendBanEmail(context.Context, string, string, string, time.Time, string) error
}

type NoopEmailSender struct{}

func (NoopEmailSender) SendWarningEmail(context.Context, string, string, string, int) error {
	return nil
}

func (NoopEmailSender) SendSuspensionEmail(context.Context, string, string, string, time.Time, string) error {
	return nil
}

func (NoopEmailSender) SendBanEmail(context.Context, string, string, string, time.Time, string) error {
	return nil
}

type Config struct {
	EmailSender    EmailSender
	SuspensionDays int
	BanAppealDays  int
	SupportEmail   string
}

type Service struct {
	store          Store
	emailSender    EmailSender
	suspensionDays int
	banAppealDays  int
	supportEmail   string
}

func NewService(store Store, configs ...Config) *Service {
	config := Config{}
	if len(configs) > 0 {
		config = configs[0]
	}
	if config.EmailSender == nil {
		config.EmailSender = NoopEmailSender{}
	}
	if config.SuspensionDays <= 0 {
		config.SuspensionDays = 7
	}
	if config.BanAppealDays <= 0 {
		config.BanAppealDays = 30
	}
	if strings.TrimSpace(config.SupportEmail) == "" {
		config.SupportEmail = "support@quacktrack.tv"
	}
	return &Service{
		store:          store,
		emailSender:    config.EmailSender,
		suspensionDays: config.SuspensionDays,
		banAppealDays:  config.BanAppealDays,
		supportEmail:   config.SupportEmail,
	}
}

func (s *Service) DeletePost(ctx context.Context, actorID string, actorRole string, postID string, request ActionRequest) error {
	target, ok, err := s.store.FindPostModerationTarget(ctx, postID)
	if err != nil {
		return err
	}
	if !ok {
		return NewHTTPError(http.StatusNotFound, "Post not found")
	}
	if target.Generated {
		return NewHTTPError(http.StatusBadRequest, "Generated posts cannot be deleted")
	}
	if err := ensureCanDelete(actorID, actorRole, target); err != nil {
		return err
	}
	if err := ensureCanWarn(actorID, actorRole, target, request.WarnUser); err != nil {
		return err
	}
	reason, err := deletionReason(actorID == target.UserID, request.Reason)
	if err != nil {
		return err
	}
	deleted, err := s.store.DeletePost(ctx, actorID, postID, reason)
	if err != nil {
		return err
	}
	if !deleted {
		return NewHTTPError(http.StatusNotFound, "Post not found")
	}
	return s.handleStaffDeletion(ctx, actorID, target, "post", &postID, nil, reason, request.WarnUser)
}

func (s *Service) DeleteReview(ctx context.Context, actorID string, actorRole string, reviewID string, request ActionRequest) error {
	target, ok, err := s.store.FindReviewModerationTarget(ctx, reviewID)
	if err != nil {
		return err
	}
	if !ok {
		return NewHTTPError(http.StatusNotFound, "Review not found")
	}
	if err := ensureCanDelete(actorID, actorRole, target); err != nil {
		return err
	}
	if err := ensureCanWarn(actorID, actorRole, target, request.WarnUser); err != nil {
		return err
	}
	reason, err := deletionReason(actorID == target.UserID, request.Reason)
	if err != nil {
		return err
	}
	deleted, err := s.store.DeleteReview(ctx, actorID, reviewID, reason)
	if err != nil {
		return err
	}
	if !deleted {
		return NewHTTPError(http.StatusNotFound, "Review not found")
	}
	return s.handleStaffDeletion(ctx, actorID, target, "review", nil, &reviewID, reason, request.WarnUser)
}

func (s *Service) handleStaffDeletion(ctx context.Context, actorID string, target Target, sourceType string, postID *string, reviewID *string, reason *string, warnUser *bool) error {
	if actorID == target.UserID {
		return nil
	}
	notificationType := "review_deleted"
	if sourceType == "post" {
		notificationType = "post_deleted"
	}
	if err := s.store.CreateDeletionNotification(ctx, Notification{
		RecipientID:      target.UserID,
		NotificationType: notificationType,
		PostID:           postID,
		ReviewID:         reviewID,
		Preview:          Preview(*reason),
	}); err != nil {
		return err
	}
	if warnUser == nil || !*warnUser {
		return nil
	}
	warningCount, err := s.store.CreateModerationWarning(ctx, Warning{
		UserID:         target.UserID,
		IssuedBy:       actorID,
		SourceType:     sourceType,
		SourcePostID:   postID,
		SourceReviewID: reviewID,
		Reason:         *reason,
	})
	if err != nil {
		return err
	}
	sendWarningEmail := func() {
		LogEmailError(s.emailSender.SendWarningEmail(ctx, target.Email, target.Username, *reason, warningCount))
	}
	if warningCount < 3 {
		sendWarningEmail()
		return nil
	}
	days, restrict, sendRestrictionEmail := s.suspensionDays, s.store.SuspendUserForModeration, s.emailSender.SendSuspensionEmail
	if warningCount >= 5 {
		days, restrict, sendRestrictionEmail = s.banAppealDays, s.store.BanUserForModeration, s.emailSender.SendBanEmail
	}
	until := time.Now().UTC().AddDate(0, 0, days)
	if err := restrict(ctx, Restriction{
		UserID:  target.UserID,
		ActorID: actorID,
		Reason:  *reason,
		Until:   until,
	}); err != nil {
		return err
	}
	if err := s.store.RevokeUserSessions(ctx, target.UserID); err != nil {
		return err
	}
	var wg sync.WaitGroup
	wg.Go(sendWarningEmail)
	wg.Go(func() {
		LogEmailError(sendRestrictionEmail(ctx, target.Email, target.Username, *reason, until, s.supportEmail))
	})
	wg.Wait()
	return nil
}

// LogEmailError records a failed notice; delivery is best-effort, so it never
// fails the action behind it.
func LogEmailError(err error) {
	if err != nil {
		slog.Warn("moderation notice not sent", "error", err)
	}
}

func ensureCanDelete(actorID string, actorRole string, target Target) error {
	if actorID == target.UserID {
		return nil
	}
	if !isStaff(actorRole) {
		return NewHTTPError(http.StatusForbidden, "You cannot delete this content")
	}
	return nil
}

// ensureCanWarn runs before anything is deleted: warnings add up to suspensions
// and bans, so staff may only warn users they outrank.
func ensureCanWarn(actorID string, actorRole string, target Target, warnUser *bool) error {
	if warnUser == nil || !*warnUser || actorID == target.UserID {
		return nil
	}
	if RoleRank(actorRole) <= RoleRank(target.Role) {
		return NewHTTPError(http.StatusForbidden, "You cannot warn this user")
	}
	return nil
}

func isStaff(role string) bool {
	return RoleRank(role) > 0
}

// RoleRank orders roles so staff can only act on users below them.
func RoleRank(role string) int {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "owner":
		return 3
	case "admin":
		return 2
	case "moderator":
		return 1
	default:
		return 0
	}
}

func deletionReason(selfDelete bool, raw *string) (*string, error) {
	reason := ""
	if raw != nil {
		reason = strings.TrimSpace(*raw)
	}
	switch {
	case reason == "" && selfDelete:
		return nil, nil
	case reason == "":
		return nil, NewHTTPError(http.StatusBadRequest, "Reason is required")
	case len(reason) > maxReasonLength && !selfDelete:
		return nil, NewHTTPError(http.StatusBadRequest, "Reason must be 1000 characters or fewer")
	}
	return &reason, nil
}

// Preview shortens text to the 160 characters public.notifications allows,
// ellipsis included.
func Preview(value string) string {
	compact := []rune(strings.Join(strings.Fields(value), " "))
	if len(compact) <= maxPreviewLength {
		return string(compact)
	}
	return strings.TrimSpace(string(compact[:maxPreviewLength-1])) + "…"
}
