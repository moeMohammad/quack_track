package reports

import (
	"context"
	"net/http"
	"strings"
)

type Store interface {
	FindReportPostTarget(context.Context, string) (PostTarget, bool, error)
	FindReviewAuthor(context.Context, string) (string, bool, error)
	FindCommentAuthor(context.Context, string) (string, bool, error)
	FindActiveUser(context.Context, string) (string, bool, error)
	PersistReport(context.Context, Report) error
}

type Service struct {
	store Store
}

func NewService(store Store) *Service {
	return &Service{store: store}
}

func (s *Service) Report(ctx context.Context, reporterID string, request CreateReportRequest) error {
	reason, err := normalizeReason(request.Reason)
	if err != nil {
		return err
	}
	report := Report{ReporterID: reporterID, TargetType: strings.ToLower(strings.TrimSpace(request.TargetType)), TargetID: strings.TrimSpace(request.TargetID), Reason: reason}
	switch report.TargetType {
	case "post":
		return s.reportPost(ctx, report)
	case "review":
		return s.reportOwned(ctx, report, s.store.FindReviewAuthor, "Review not found", "You cannot report your own review")
	case "comment":
		return s.reportOwned(ctx, report, s.store.FindCommentAuthor, "Comment not found", "You cannot report your own comment")
	case "user":
		return s.reportOwned(ctx, report, s.store.FindActiveUser, "User not found", "You cannot report yourself")
	default:
		return NewHTTPError(http.StatusBadRequest, "Unsupported report target")
	}
}

func (s *Service) reportPost(ctx context.Context, report Report) error {
	target, ok, err := s.store.FindReportPostTarget(ctx, report.TargetID)
	if err != nil {
		return err
	}
	if !ok {
		return NewHTTPError(http.StatusNotFound, "Post not found")
	}
	if target.Generated {
		return NewHTTPError(http.StatusBadRequest, "Generated posts cannot be reported")
	}
	if report.ReporterID == target.AuthorID {
		return NewHTTPError(http.StatusBadRequest, "You cannot report your own post")
	}
	return s.store.PersistReport(ctx, report)
}

func (s *Service) reportOwned(ctx context.Context, report Report, findOwner func(context.Context, string) (string, bool, error), missing string, own string) error {
	ownerID, ok, err := findOwner(ctx, report.TargetID)
	if err != nil {
		return err
	}
	if !ok {
		return NewHTTPError(http.StatusNotFound, missing)
	}
	if report.ReporterID == ownerID {
		return NewHTTPError(http.StatusBadRequest, own)
	}
	return s.store.PersistReport(ctx, report)
}

func normalizeReason(raw string) (string, error) {
	reason := strings.TrimSpace(raw)
	if reason == "" {
		return "", NewHTTPError(http.StatusBadRequest, "Reason is required")
	}
	if len([]rune(reason)) > 1000 {
		return "", NewHTTPError(http.StatusBadRequest, "Reason must be 1000 characters or fewer")
	}
	return reason, nil
}
