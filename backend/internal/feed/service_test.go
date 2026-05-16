package feed

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestCreatePostTrimsValidatesAndMapsActor(t *testing.T) {
	store := NewMemoryStore()
	store.SaveActor(Actor{ID: "user-1", Username: "Drake", Role: "admin", IsActive: true})
	service := NewService(store)

	_, err := service.CreatePost(context.Background(), "user-1", CreatePostRequest{Body: "   "})
	assertHTTPError(t, err, http.StatusBadRequest, "body must not be blank")

	_, err = service.CreatePost(context.Background(), "user-1", CreatePostRequest{Body: strings.Repeat("x", 281)})
	assertHTTPError(t, err, http.StatusBadRequest, "body must be 280 characters or fewer")

	response, err := service.CreatePost(context.Background(), "user-1", CreatePostRequest{Body: "  hello feed  "})
	if err != nil {
		t.Fatalf("CreatePost returned error: %v", err)
	}
	if response.Body == nil || *response.Body != "hello feed" {
		t.Fatalf("body = %v, want trimmed body", response.Body)
	}
	if response.FeedItemType != "post" {
		t.Fatalf("FeedItemType = %q, want post", response.FeedItemType)
	}
	if response.Actor.ID != "user-1" || response.Actor.Username != "Drake" || response.Actor.Role != "admin" {
		t.Fatalf("actor = %#v", response.Actor)
	}
	if response.LikeCount != 0 || response.CommentCount != 0 || response.LikedByViewer {
		t.Fatalf("unexpected engagement fields: %#v", response)
	}
}

func TestListFeedFollowingSignedOutAndTypeFilters(t *testing.T) {
	store := NewMemoryStore()
	store.SaveActor(Actor{ID: "user-1", Username: "Drake", Role: "user", IsActive: true})
	service := NewService(store)
	post, err := service.CreatePost(context.Background(), "user-1", CreatePostRequest{Body: "manual post"})
	if err != nil {
		t.Fatalf("CreatePost returned error: %v", err)
	}
	store.SaveFeedItem(FeedItem{
		ID:           "activity-1",
		FeedItemType: "activity_event",
		Actor:        Actor{ID: "user-1", Username: "Drake", Role: "user", IsActive: true},
		Body:         stringPointer("status body"),
		ActivityType: stringPointer("status_changed"),
		CreatedAt:    store.Now().Add(-1),
	})

	signedOut, err := service.ListFeed(context.Background(), nil, "following", 0, 20, "")
	if err != nil {
		t.Fatalf("ListFeed returned error: %v", err)
	}
	if len(signedOut.Content) != 0 || signedOut.Size != 0 || !signedOut.Last {
		t.Fatalf("signed-out following feed = %#v", signedOut)
	}

	onlyPosts, err := service.ListFeed(context.Background(), nil, "global", 0, 20, "post")
	if err != nil {
		t.Fatalf("ListFeed returned error: %v", err)
	}
	if len(onlyPosts.Content) != 1 || onlyPosts.Content[0].ID != post.ID {
		t.Fatalf("post-filtered feed = %#v", onlyPosts.Content)
	}

	none, err := service.ListFeed(context.Background(), nil, "global", 0, 20, "unknown")
	if err != nil {
		t.Fatalf("ListFeed returned error: %v", err)
	}
	if len(none.Content) != 0 {
		t.Fatalf("unknown type filter returned %#v", none.Content)
	}
}

func TestLikePostIsIdempotentAndCreatesNotificationForFirstNonSelfLike(t *testing.T) {
	store := NewMemoryStore()
	store.SaveActor(Actor{ID: "author", Username: "Author", Role: "user", IsActive: true})
	store.SaveActor(Actor{ID: "viewer", Username: "Viewer", Role: "user", IsActive: true})
	service := NewService(store)
	post, err := service.CreatePost(context.Background(), "author", CreatePostRequest{Body: "hello"})
	if err != nil {
		t.Fatalf("CreatePost returned error: %v", err)
	}

	liked, err := service.LikePost(context.Background(), "viewer", post.ID)
	if err != nil {
		t.Fatalf("LikePost returned error: %v", err)
	}
	if liked.LikeCount != 1 || !liked.LikedByViewer {
		t.Fatalf("liked response = %#v", liked)
	}
	if got := store.Notifications(); len(got) != 1 || got[0].NotificationType != "post_liked" || got[0].RecipientID != "author" {
		t.Fatalf("notifications = %#v", got)
	}

	likedAgain, err := service.LikePost(context.Background(), "viewer", post.ID)
	if err != nil {
		t.Fatalf("second LikePost returned error: %v", err)
	}
	if likedAgain.LikeCount != 1 || len(store.Notifications()) != 1 {
		t.Fatalf("second like response = %#v notifications=%#v", likedAgain, store.Notifications())
	}

	unliked, err := service.UnlikePost(context.Background(), "viewer", post.ID)
	if err != nil {
		t.Fatalf("UnlikePost returned error: %v", err)
	}
	if unliked.LikeCount != 0 || unliked.LikedByViewer {
		t.Fatalf("unliked response = %#v", unliked)
	}
}

func TestCreateCommentValidatesReplyTargetAndNotifiesRecipients(t *testing.T) {
	store := NewMemoryStore()
	store.SaveActor(Actor{ID: "author", Username: "Author", Role: "user", IsActive: true})
	store.SaveActor(Actor{ID: "commenter", Username: "Commenter", Role: "user", IsActive: true})
	store.SaveActor(Actor{ID: "replier", Username: "Replier", Role: "user", IsActive: true})
	service := NewService(store)
	post, err := service.CreatePost(context.Background(), "author", CreatePostRequest{Body: "hello"})
	if err != nil {
		t.Fatalf("CreatePost returned error: %v", err)
	}

	parent, err := service.CreateComment(context.Background(), "commenter", post.ID, CreateCommentRequest{
		Body: "  first\ncomment  ",
	})
	if err != nil {
		t.Fatalf("CreateComment returned error: %v", err)
	}
	if parent.Body != "first\ncomment" || parent.ReplyToUser != nil || parent.ParentCommentID != nil {
		t.Fatalf("parent comment = %#v", parent)
	}

	longBody := strings.Repeat("word ", 60)
	reply, err := service.CreateComment(context.Background(), "replier", post.ID, CreateCommentRequest{
		Body:            longBody,
		ParentCommentID: &parent.ID,
	})
	if err != nil {
		t.Fatalf("reply CreateComment returned error: %v", err)
	}
	if reply.ReplyToUser == nil || reply.ReplyToUser.ID != "commenter" {
		t.Fatalf("reply target = %#v", reply.ReplyToUser)
	}

	notifications := store.Notifications()
	if len(notifications) != 3 {
		t.Fatalf("notifications = %#v, want 3", notifications)
	}
	last := notifications[len(notifications)-1]
	if last.NotificationType != "comment_replied" || last.RecipientID != "commenter" || last.CommentID == nil || *last.CommentID != reply.ID {
		t.Fatalf("reply notification = %#v", last)
	}
	if last.Preview == nil || utf8.RuneCountInString(*last.Preview) > 160 || strings.Contains(*last.Preview, "\n") {
		t.Fatalf("preview = %q", pointerValue(last.Preview))
	}

	_, err = service.CreateComment(context.Background(), "replier", post.ID, CreateCommentRequest{
		Body:            "bad reply",
		ParentCommentID: stringPointer("missing-comment"),
	})
	assertHTTPError(t, err, http.StatusBadRequest, "parent comment must belong to this post")
}

func TestListCommentsPaginatesAndSorts(t *testing.T) {
	store := NewMemoryStore()
	store.SaveActor(Actor{ID: "author", Username: "Author", Role: "user", IsActive: true})
	store.SaveActor(Actor{ID: "commenter", Username: "Commenter", Role: "user", IsActive: true})
	service := NewService(store)
	post, err := service.CreatePost(context.Background(), "author", CreatePostRequest{Body: "hello"})
	if err != nil {
		t.Fatalf("CreatePost returned error: %v", err)
	}
	first, _ := service.CreateComment(context.Background(), "commenter", post.ID, CreateCommentRequest{Body: "first"})
	second, _ := service.CreateComment(context.Background(), "commenter", post.ID, CreateCommentRequest{Body: "second"})
	third, _ := service.CreateComment(context.Background(), "commenter", post.ID, CreateCommentRequest{Body: "third"})

	page, err := service.ListComments(context.Background(), post.ID, 0, 2, "recent")
	if err != nil {
		t.Fatalf("ListComments returned error: %v", err)
	}
	if page.Page != 0 || page.Size != 2 || page.TotalElements != 3 || page.TotalPages != 2 || page.Last {
		t.Fatalf("page metadata = %#v", page)
	}
	if got := []string{page.Content[0].ID, page.Content[1].ID}; got[0] != third.ID || got[1] != second.ID {
		t.Fatalf("recent order = %#v, first=%s second=%s third=%s", got, first.ID, second.ID, third.ID)
	}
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

func pointerValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
