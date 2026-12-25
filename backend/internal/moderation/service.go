package moderation

import (
	"context"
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
	return s.handleStaffDeletion(ctx, actorID, actorRole, target, "post", &postID, nil, reason, request.WarnUser)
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
	return s.handleStaffDeletion(ctx, actorID, actorRole, target, "review", nil, &reviewID, reason, request.WarnUser)
}

func (s *Service) handleStaffDeletion(ctx context.Context, actorID string, actorRole string, target Target, sourceType string, postID *string, reviewID *string, reason *string, warnUser *bool) error {
	if actorID == target.UserID || !isStaff(actorRole) {
		return nil
	}
	previewText := ""
	if reason != nil {
		previewText = Preview(*reason)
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
		Preview:          previewText,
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
		Reason:         pointerStringValue(reason),
	})
	if err != nil {
		return err
	}
	warningReason := pointerStringValue(reason)
	now := time.Now().UTC()
	switch {
	case warningCount >= 5:
		until := now.AddDate(0, 0, s.banAppealDays)
		if err := s.store.BanUserForModeration(ctx, Restriction{
			UserID:  target.UserID,
			ActorID: actorID,
			Reason:  warningReason,
			Until:   until,
		}); err != nil {
			return err
		}
		if err := s.store.RevokeUserSessions(ctx, target.UserID); err != nil {
			return err
		}
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			s.trySendWarningEmail(ctx, target, warningReason, warningCount)
		}()
		go func() {
			defer wg.Done()
			s.trySendBanEmail(ctx, target, warningReason, until)
		}()
		wg.Wait()
		return nil
	case warningCount >= 3:
		until := now.AddDate(0, 0, s.suspensionDays)
		if err := s.store.SuspendUserForModeration(ctx, Restriction{
			UserID:  target.UserID,
			ActorID: actorID,
			Reason:  warningReason,
			Until:   until,
		}); err != nil {
			return err
		}
		if err := s.store.RevokeUserSessions(ctx, target.UserID); err != nil {
			return err
		}
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			s.trySendWarningEmail(ctx, target, warningReason, warningCount)
		}()
		go func() {
			defer wg.Done()
			s.trySendSuspensionEmail(ctx, target, warningReason, until)
		}()
		wg.Wait()
		return nil
	default:
		s.trySendWarningEmail(ctx, target, warningReason, warningCount)
		return nil
	}
}

func (s *Service) trySendWarningEmail(ctx context.Context, target Target, reason string, warningCount int) {
	_ = s.emailSender.SendWarningEmail(ctx, target.Email, target.Username, reason, warningCount)
}

func (s *Service) trySendSuspensionEmail(ctx context.Context, target Target, reason string, suspendedUntil time.Time) {
	_ = s.emailSender.SendSuspensionEmail(ctx, target.Email, target.Username, reason, suspendedUntil, s.supportEmail)
}

func (s *Service) trySendBanEmail(ctx context.Context, target Target, reason string, deleteAfter time.Time) {
	_ = s.emailSender.SendBanEmail(ctx, target.Email, target.Username, reason, deleteAfter, s.supportEmail)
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
	if selfDelete {
		return optionalReason(raw), nil
	}
	reason := normalizeReason(raw)
	if reason == "" {
		return nil, NewHTTPError(http.StatusBadRequest, "Reason is required")
	}
	if len(reason) > maxReasonLength {
		return nil, NewHTTPError(http.StatusBadRequest, "Reason must be 1000 characters or fewer")
	}
	return &reason, nil
}

func optionalReason(raw *string) *string {
	if raw == nil {
		return nil
	}
	value := strings.TrimSpace(*raw)
	if value == "" {
		return nil
	}
	return &value
}

func normalizeReason(raw *string) string {
	if raw == nil {
		return ""
	}
	return strings.TrimSpace(*raw)
}

// Preview shortens a reason to the 160 characters public.notifications allows,
// ellipsis included.
func Preview(value string) string {
	compact := []rune(strings.Join(strings.Fields(value), " "))
	if len(compact) <= maxPreviewLength {
		return string(compact)
	}
	return strings.TrimSpace(string(compact[:maxPreviewLength-1])) + "…"
}

func pointerStringValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
