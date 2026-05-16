package reports

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

func TestReportPostPersistsOnceAndRejectsGeneratedOrOwnPosts(t *testing.T) {
	store := NewMemoryStore()
	store.SavePostTarget("post-id", PostTarget{AuthorID: "author-id"})
	store.SavePostTarget("generated-post-id", PostTarget{AuthorID: "author-id", Generated: true})
	service := NewService(store)

	if err := service.Report(context.Background(), "viewer-id", CreateReportRequest{
		TargetType: " POST ",
		TargetID:   "post-id",
		Reason:     "  spammy post  ",
	}); err != nil {
		t.Fatalf("Report returned error: %v", err)
	}
	if err := service.Report(context.Background(), "viewer-id", CreateReportRequest{
		TargetType: "post",
		TargetID:   "post-id",
		Reason:     "duplicate",
	}); err != nil {
		t.Fatalf("duplicate Report returned error: %v", err)
	}
	reports := store.Reports()
	if len(reports) != 1 || reports[0].ReporterID != "viewer-id" || reports[0].TargetType != "post" || reports[0].TargetID != "post-id" || reports[0].Reason != "spammy post" {
		t.Fatalf("reports = %#v", reports)
	}

	err := service.Report(context.Background(), "viewer-id", CreateReportRequest{TargetType: "post", TargetID: "generated-post-id", Reason: "generated"})
	assertHTTPError(t, err, http.StatusBadRequest, "Generated posts cannot be reported")

	err = service.Report(context.Background(), "author-id", CreateReportRequest{TargetType: "post", TargetID: "post-id", Reason: "own"})
	assertHTTPError(t, err, http.StatusBadRequest, "You cannot report your own post")
}

func TestReportReviewCommentAndUserValidation(t *testing.T) {
	store := NewMemoryStore()
	store.SaveReviewAuthor("review-id", "author-id")
	store.SaveCommentAuthor("comment-id", "commenter-id")
	store.SaveUser("reported-user-id")
	service := NewService(store)

	for _, request := range []CreateReportRequest{
		{TargetType: "review", TargetID: "review-id", Reason: "review reason"},
		{TargetType: "comment", TargetID: "comment-id", Reason: "comment reason"},
		{TargetType: "user", TargetID: "reported-user-id", Reason: "user reason"},
	} {
		if err := service.Report(context.Background(), "viewer-id", request); err != nil {
			t.Fatalf("Report(%#v) returned error: %v", request, err)
		}
	}
	if len(store.Reports()) != 3 {
		t.Fatalf("reports = %#v, want 3", store.Reports())
	}

	assertHTTPError(t,
		service.Report(context.Background(), "author-id", CreateReportRequest{TargetType: "review", TargetID: "review-id", Reason: "own"}),
		http.StatusBadRequest,
		"You cannot report your own review",
	)
	assertHTTPError(t,
		service.Report(context.Background(), "commenter-id", CreateReportRequest{TargetType: "comment", TargetID: "comment-id", Reason: "own"}),
		http.StatusBadRequest,
		"You cannot report your own comment",
	)
	assertHTTPError(t,
		service.Report(context.Background(), "reported-user-id", CreateReportRequest{TargetType: "user", TargetID: "reported-user-id", Reason: "self"}),
		http.StatusBadRequest,
		"You cannot report yourself",
	)
}

func TestReportRejectsInvalidInputAndMissingTargets(t *testing.T) {
	service := NewService(NewMemoryStore())

	assertHTTPError(t,
		service.Report(context.Background(), "viewer-id", CreateReportRequest{TargetType: "message", TargetID: "target-id", Reason: "bad"}),
		http.StatusBadRequest,
		"Unsupported report target",
	)
	assertHTTPError(t,
		service.Report(context.Background(), "viewer-id", CreateReportRequest{TargetType: "post", TargetID: "target-id", Reason: "   "}),
		http.StatusBadRequest,
		"Reason is required",
	)
	assertHTTPError(t,
		service.Report(context.Background(), "viewer-id", CreateReportRequest{TargetType: "post", TargetID: "target-id", Reason: strings.Repeat("x", 1001)}),
		http.StatusBadRequest,
		"Reason must be 1000 characters or fewer",
	)
	assertHTTPError(t,
		service.Report(context.Background(), "viewer-id", CreateReportRequest{TargetType: "post", TargetID: "missing", Reason: "missing"}),
		http.StatusNotFound,
		"Post not found",
	)
}

func assertHTTPError(t *testing.T, err error, status int, message string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error")
	}
	httpErr, ok := err.(interface {
		HTTPStatus() int
		HTTPMessage() string
	})
	if !ok {
		t.Fatalf("error %T does not expose HTTP status", err)
	}
	if httpErr.HTTPStatus() != status || httpErr.HTTPMessage() != message {
		t.Fatalf("error = (%d, %q), want (%d, %q)", httpErr.HTTPStatus(), httpErr.HTTPMessage(), status, message)
	}
}
