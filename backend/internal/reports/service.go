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
	targetType, err := normalizeTargetType(request.TargetType)
	if err != nil {
		return err
	}
	reason, err := normalizeReason(request.Reason)
	if err != nil {
		return err
	}
	switch targetType {
	case "post":
		return s.reportPost(ctx, reporterID, strings.TrimSpace(request.TargetID), reason)
	case "review":
		return s.reportReview(ctx, reporterID, strings.TrimSpace(request.TargetID), reason)
	case "comment":
		return s.reportComment(ctx, reporterID, strings.TrimSpace(request.TargetID), reason)
	case "user":
		return s.reportUser(ctx, reporterID, strings.TrimSpace(request.TargetID), reason)
	default:
		return NewHTTPError(http.StatusBadRequest, "Unsupported report target")
	}
}

func (s *Service) reportPost(ctx context.Context, reporterID string, postID string, reason string) error {
	target, ok, err := s.store.FindReportPostTarget(ctx, postID)
	if err != nil {
		return err
	}
	if !ok {
		return NewHTTPError(http.StatusNotFound, "Post not found")
	}
	if target.Generated {
		return NewHTTPError(http.StatusBadRequest, "Generated posts cannot be reported")
	}
	if reporterID == target.AuthorID {
		return NewHTTPError(http.StatusBadRequest, "You cannot report your own post")
	}
	return s.store.PersistReport(ctx, Report{ReporterID: reporterID, TargetType: "post", TargetID: postID, Reason: reason})
}

func (s *Service) reportReview(ctx context.Context, reporterID string, reviewID string, reason string) error {
	authorID, ok, err := s.store.FindReviewAuthor(ctx, reviewID)
	if err != nil {
		return err
	}
	if !ok {
		return NewHTTPError(http.StatusNotFound, "Review not found")
	}
	if reporterID == authorID {
		return NewHTTPError(http.StatusBadRequest, "You cannot report your own review")
	}
	return s.store.PersistReport(ctx, Report{ReporterID: reporterID, TargetType: "review", TargetID: reviewID, Reason: reason})
}

func (s *Service) reportComment(ctx context.Context, reporterID string, commentID string, reason string) error {
	authorID, ok, err := s.store.FindCommentAuthor(ctx, commentID)
	if err != nil {
		return err
	}
	if !ok {
		return NewHTTPError(http.StatusNotFound, "Comment not found")
	}
	if reporterID == authorID {
		return NewHTTPError(http.StatusBadRequest, "You cannot report your own comment")
	}
	return s.store.PersistReport(ctx, Report{ReporterID: reporterID, TargetType: "comment", TargetID: commentID, Reason: reason})
}

func (s *Service) reportUser(ctx context.Context, reporterID string, userID string, reason string) error {
	targetID, ok, err := s.store.FindActiveUser(ctx, userID)
	if err != nil {
		return err
	}
	if !ok {
		return NewHTTPError(http.StatusNotFound, "User not found")
	}
	if reporterID == targetID {
		return NewHTTPError(http.StatusBadRequest, "You cannot report yourself")
	}
	return s.store.PersistReport(ctx, Report{ReporterID: reporterID, TargetType: "user", TargetID: targetID, Reason: reason})
}

func normalizeTargetType(raw string) (string, error) {
	targetType := strings.ToLower(strings.TrimSpace(raw))
	switch targetType {
	case "post", "review", "comment", "user":
		return targetType, nil
	default:
		return "", NewHTTPError(http.StatusBadRequest, "Unsupported report target")
	}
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
