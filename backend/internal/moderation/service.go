package moderation

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const maxReasonLength = 1000
const maxPreviewLength = 160

type Store interface {
	FindPostModerationTarget(context.Context, string) (Target, bool, error)
	FindReviewModerationTarget(context.Context, string) (Target, bool, error)
	// ModerationTx commits every write fn makes, or none if fn fails.
	ModerationTx(ctx context.Context, fn func(Tx) error) error
}

type Tx interface {
	DeletePost(context.Context, string, string, *string) (bool, error)
	DeleteReview(context.Context, string, string, *string) (bool, error)
	CreateDeletionNotification(context.Context, Notification) error
	CreateModerationWarning(context.Context, Warning) (int, error)
	// SuspendUserForModeration reports false, changing nothing, when the user is
	// already banned or suspended for longer.
	SuspendUserForModeration(context.Context, Restriction) (bool, error)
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
	return s.deleteContent(ctx, actorID, target, "post", reason, request.WarnUser)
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
	return s.deleteContent(ctx, actorID, target, "review", reason, request.WarnUser)
}

func (s *Service) deleteContent(ctx context.Context, actorID string, target Target, sourceType string, reason *string, warnUser *bool) error {
	var warningCount int
	var until time.Time
	var restrictionType string
	var sendRestrictionEmail func(context.Context, string, string, string, time.Time, string) error
	err := s.store.ModerationTx(ctx, func(tx Tx) error {
		remove, notificationType, missing := tx.DeletePost, "post_deleted", "Post not found"
		postID, reviewID := &target.ID, (*string)(nil)
		if sourceType == "review" {
			remove, notificationType, missing = tx.DeleteReview, "review_deleted", "Review not found"
			postID, reviewID = nil, &target.ID
		}
		deleted, err := remove(ctx, actorID, target.ID, reason)
		if err != nil {
			return err
		}
		if !deleted {
			return NewHTTPError(http.StatusNotFound, missing)
		}
		if actorID == target.UserID {
			return nil
		}
		if err := tx.CreateDeletionNotification(ctx, Notification{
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
		warningCount, err = tx.CreateModerationWarning(ctx, Warning{
			UserID:         target.UserID,
			IssuedBy:       actorID,
			SourceType:     sourceType,
			SourcePostID:   postID,
			SourceReviewID: reviewID,
			Reason:         *reason,
		})
		if err != nil || warningCount < 3 {
			return err
		}
		restriction := Restriction{UserID: target.UserID, ActorID: actorID, Reason: *reason}
		if warningCount >= 5 {
			until = time.Now().UTC().AddDate(0, 0, s.banAppealDays)
			restriction.Until = until
			if err := tx.BanUserForModeration(ctx, restriction); err != nil {
				return err
			}
			restrictionType, sendRestrictionEmail = "ban", s.emailSender.SendBanEmail
		} else {
			until = time.Now().UTC().AddDate(0, 0, s.suspensionDays)
			restriction.Until = until
			suspended, err := tx.SuspendUserForModeration(ctx, restriction)
			if err != nil || !suspended {
				return err
			}
			restrictionType, sendRestrictionEmail = "suspension", s.emailSender.SendSuspensionEmail
		}
		return tx.RevokeUserSessions(ctx, target.UserID)
	})
	if err != nil {
		return err
	}
	// The sanction is saved and can't be retried, so the user must hear about it
	// even if the moderator has disconnected.
	ctx = context.WithoutCancel(ctx)
	var wg sync.WaitGroup
	if warningCount > 0 {
		wg.Go(func() {
			LogEmailError("warning", target.UserID, s.emailSender.SendWarningEmail(ctx, target.Email, target.Username, *reason, warningCount))
		})
	}
	if sendRestrictionEmail != nil {
		wg.Go(func() {
			LogEmailError(restrictionType, target.UserID, sendRestrictionEmail(ctx, target.Email, target.Username, *reason, until, s.supportEmail))
		})
	}
	wg.Wait()
	return nil
}

// LogEmailError records a failed notice; delivery is best-effort, so it never
// fails the action behind it.
func LogEmailError(emailType string, userID string, err error) {
	if err != nil {
		slog.Warn("moderation email not sent", "type", emailType, "userId", userID, "error", err)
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
	case utf8.RuneCountInString(reason) > maxReasonLength:
		return nil, NewHTTPError(http.StatusBadRequest, "Reason must be 1000 characters or fewer")
	}
	return &reason, nil
}

// Preview shortens text to the 160 characters public.notifications allows,
// ellipsis included. A ||spoiler|| cut short is dropped, because without its
// closing marker it would be shown.
func Preview(value string) string {
	compact := []rune(strings.Join(strings.Fields(value), " "))
	if len(compact) <= maxPreviewLength {
		return string(compact)
	}
	short := string(compact[:maxPreviewLength-1])
	if strings.Count(short, "||")%2 == 1 {
		short = short[:strings.LastIndex(short, "||")]
	}
	return strings.TrimSpace(short) + "…"
}
