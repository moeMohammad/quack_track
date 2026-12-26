package feed

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"

	"quacktrack/backend/internal/moderation"
	"quacktrack/backend/internal/paging"
	"quacktrack/backend/internal/timefmt"
)

const maxPostLength = 280
const maxCommentLength = 1000

type Store interface {
	FindActor(context.Context, string) (Actor, bool, error)
	PersistPost(context.Context, Post) (Post, error)
	ListFeed(context.Context, *string, bool, FeedTypeSet, int, int) ([]FeedItem, error)
	GetPost(context.Context, *string, string) (FeedItem, bool, error)
	FindPostTarget(context.Context, string) (PostTarget, bool, error)
	LikePost(context.Context, string, string) (bool, error)
	UnlikePost(context.Context, string, string) error
	CountPostComments(context.Context, string) (int64, error)
	ListPostComments(context.Context, string, int, int, bool) ([]Comment, error)
	FindCommentReplyTarget(context.Context, string, string) (Actor, bool, error)
	PersistComment(context.Context, Comment) (Comment, error)
	CreateNotification(context.Context, Notification) error
}

type Service struct {
	store Store
}

func NewService(store Store) *Service {
	return &Service{store: store}
}

func (s *Service) ListFeed(ctx context.Context, viewerID *string, scope string, page int, size int, rawTypes string) (PagedResponse[FeedItemResponse], error) {
	following := strings.EqualFold(scope, "following")
	page, size = paging.Clamp(page, size, 20, 100)
	types := parseFeedTypes(rawTypes)
	if types == (FeedTypeSet{}) || (following && viewerID == nil) {
		return PagedResponse[FeedItemResponse]{
			Content:       []FeedItemResponse{},
			Page:          page,
			Size:          0,
			TotalElements: 0,
			TotalPages:    0,
			Last:          true,
		}, nil
	}
	items, err := s.store.ListFeed(ctx, viewerID, following, types, size, page*size)
	if err != nil {
		return PagedResponse[FeedItemResponse]{}, err
	}
	content := make([]FeedItemResponse, 0, len(items))
	for _, item := range items {
		content = append(content, toFeedResponse(item))
	}
	last := len(items) < size
	totalPages := page + 2
	if last {
		totalPages = page + 1
	}
	return PagedResponse[FeedItemResponse]{
		Content:       content,
		Page:          page,
		Size:          len(content),
		TotalElements: int64(len(content)),
		TotalPages:    totalPages,
		Last:          last,
	}, nil
}

func (s *Service) CreatePost(ctx context.Context, userID string, request CreatePostRequest) (FeedItemResponse, error) {
	body, err := cleanBody(request.Body, maxPostLength)
	if err != nil {
		return FeedItemResponse{}, err
	}
	actor, ok, err := s.store.FindActor(ctx, userID)
	if err != nil {
		return FeedItemResponse{}, err
	}
	if !ok {
		return FeedItemResponse{}, NewHTTPError(http.StatusNotFound, "User not found")
	}
	now := time.Now().UTC()
	post, err := s.store.PersistPost(ctx, Post{
		ID:        newID(),
		UserID:    userID,
		Body:      body,
		CreatedAt: now,
	})
	if err != nil {
		return FeedItemResponse{}, err
	}
	return toFeedResponse(FeedItem{
		ID:           post.ID,
		FeedItemType: "post",
		Actor:        actor,
		Body:         &post.Body,
		CreatedAt:    post.CreatedAt,
	}), nil
}

func (s *Service) GetPost(ctx context.Context, viewerID *string, postID string) (FeedItemResponse, error) {
	item, ok, err := s.store.GetPost(ctx, viewerID, postID)
	if err != nil {
		return FeedItemResponse{}, err
	}
	if !ok {
		return FeedItemResponse{}, NewHTTPError(http.StatusNotFound, "Post not found")
	}
	return toFeedResponse(item), nil
}

func (s *Service) LikePost(ctx context.Context, viewerID string, postID string) (FeedItemResponse, error) {
	target, err := s.requirePostTarget(ctx, postID)
	if err != nil {
		return FeedItemResponse{}, err
	}
	inserted, err := s.store.LikePost(ctx, viewerID, postID)
	if err != nil {
		return FeedItemResponse{}, err
	}
	if inserted {
		s.createNotification(ctx, Notification{
			RecipientID:      target.AuthorID,
			ActorID:          viewerID,
			NotificationType: "post_liked",
			PostID:           &postID,
		})
	}
	return s.GetPost(ctx, &viewerID, postID)
}

func (s *Service) UnlikePost(ctx context.Context, viewerID string, postID string) (FeedItemResponse, error) {
	if _, err := s.requirePostTarget(ctx, postID); err != nil {
		return FeedItemResponse{}, err
	}
	if err := s.store.UnlikePost(ctx, viewerID, postID); err != nil {
		return FeedItemResponse{}, err
	}
	return s.GetPost(ctx, &viewerID, postID)
}

func (s *Service) ListComments(ctx context.Context, postID string, page int, size int, sort string) (PagedResponse[PostCommentResponse], error) {
	if _, err := s.requirePostTarget(ctx, postID); err != nil {
		return PagedResponse[PostCommentResponse]{}, err
	}
	page, size = paging.Clamp(page, size, 20, 100)
	total, err := s.store.CountPostComments(ctx, postID)
	if err != nil {
		return PagedResponse[PostCommentResponse]{}, err
	}
	comments, err := s.store.ListPostComments(ctx, postID, size, page*size, strings.EqualFold(sort, "recent"))
	if err != nil {
		return PagedResponse[PostCommentResponse]{}, err
	}
	content := make([]PostCommentResponse, 0, len(comments))
	for _, comment := range comments {
		content = append(content, toCommentResponse(comment))
	}
	return paging.New(content, page, size, total), nil
}

func (s *Service) CreateComment(ctx context.Context, viewerID string, postID string, request CreateCommentRequest) (PostCommentResponse, error) {
	body, err := cleanBody(request.Body, maxCommentLength)
	if err != nil {
		return PostCommentResponse{}, err
	}
	post, err := s.requirePostTarget(ctx, postID)
	if err != nil {
		return PostCommentResponse{}, err
	}
	var replyToUser *Actor
	var replyToUserID *string
	if request.ParentCommentID != nil {
		actor, ok, err := s.store.FindCommentReplyTarget(ctx, postID, *request.ParentCommentID)
		if err != nil {
			return PostCommentResponse{}, err
		}
		if !ok {
			return PostCommentResponse{}, NewHTTPError(http.StatusBadRequest, "parent comment must belong to this post")
		}
		replyToUser = &actor
		replyToUserID = &actor.ID
	}
	actor, ok, err := s.store.FindActor(ctx, viewerID)
	if err != nil {
		return PostCommentResponse{}, err
	}
	if !ok {
		return PostCommentResponse{}, NewHTTPError(http.StatusNotFound, "User not found")
	}
	comment, err := s.store.PersistComment(ctx, Comment{
		ID:              newID(),
		PostID:          postID,
		Author:          actor,
		ReplyToUser:     replyToUser,
		ReplyToUserID:   replyToUserID,
		ParentCommentID: request.ParentCommentID,
		Body:            body,
		CreatedAt:       time.Now().UTC(),
	})
	if err != nil {
		return PostCommentResponse{}, err
	}
	preview := moderation.Preview(body)
	if replyToUserID == nil || post.AuthorID != *replyToUserID {
		s.createNotification(ctx, Notification{
			RecipientID:      post.AuthorID,
			ActorID:          viewerID,
			NotificationType: "post_commented",
			PostID:           &postID,
			CommentID:        &comment.ID,
			Preview:          &preview,
		})
	}
	if replyToUserID != nil {
		s.createNotification(ctx, Notification{
			RecipientID:      *replyToUserID,
			ActorID:          viewerID,
			NotificationType: "comment_replied",
			PostID:           &postID,
			CommentID:        &comment.ID,
			Preview:          &preview,
		})
	}
	return toCommentResponse(comment), nil
}

func (s *Service) requirePostTarget(ctx context.Context, postID string) (PostTarget, error) {
	target, ok, err := s.store.FindPostTarget(ctx, postID)
	if err != nil {
		return PostTarget{}, err
	}
	if !ok {
		return PostTarget{}, NewHTTPError(http.StatusNotFound, "Post not found")
	}
	return target, nil
}

func (s *Service) createNotification(ctx context.Context, notification Notification) {
	if notification.RecipientID == "" || notification.RecipientID == notification.ActorID {
		return
	}
	if err := s.store.CreateNotification(ctx, notification); err != nil {
		slog.ErrorContext(ctx, "could not create feed notification", "type", notification.NotificationType, "error", err)
	}
}

func cleanBody(raw string, maxLength int) (string, error) {
	body := strings.TrimSpace(raw)
	if body == "" {
		return "", NewHTTPError(http.StatusBadRequest, "body must not be blank")
	}
	if utf8.RuneCountInString(body) > maxLength {
		return "", NewHTTPError(http.StatusBadRequest, fmt.Sprintf("body must be %d characters or fewer", maxLength))
	}
	return body, nil
}

func parseFeedTypes(raw string) FeedTypeSet {
	var parsed FeedTypeSet
	for _, token := range strings.Split(raw, ",") {
		switch strings.ToLower(strings.TrimSpace(token)) {
		case "all":
			parsed = allFeedTypes()
		case "status":
			parsed.Status = true
		case "review":
			parsed.Review = true
		case "post":
			parsed.Post = true
		}
	}
	return parsed
}

func toFeedResponse(item FeedItem) FeedItemResponse {
	return FeedItemResponse{
		ID:            item.ID,
		FeedItemType:  item.FeedItemType,
		Actor:         toActorSummary(item.Actor),
		Media:         toMediaSummary(item.Media),
		Body:          item.Body,
		ActivityType:  item.ActivityType,
		ReviewID:      item.ReviewID,
		SeasonNumber:  item.SeasonNumber,
		EpisodeNumber: item.EpisodeNumber,
		CreatedAt:     timefmt.RFC3339(item.CreatedAt),
		LikeCount:     item.LikeCount,
		CommentCount:  item.CommentCount,
		LikedByViewer: item.LikedByViewer,
	}
}

func toCommentResponse(comment Comment) PostCommentResponse {
	return PostCommentResponse{
		ID:              comment.ID,
		Author:          toActorSummary(comment.Author),
		ReplyToUser:     toActorSummaryPointer(comment.ReplyToUser),
		ParentCommentID: comment.ParentCommentID,
		Body:            comment.Body,
		CreatedAt:       timefmt.RFC3339(comment.CreatedAt),
	}
}

func toActorSummary(actor Actor) ActorSummaryResponse {
	return ActorSummaryResponse{
		ID:        actor.ID,
		Username:  actor.Username,
		AvatarURL: actor.AvatarURL,
		Role:      actor.Role,
		IsCritic:  actor.IsCritic,
	}
}

func toActorSummaryPointer(actor *Actor) *ActorSummaryResponse {
	if actor == nil {
		return nil
	}
	summary := toActorSummary(*actor)
	return &summary
}

func toMediaSummary(media *MediaSummary) *FeedMediaSummaryResponse {
	if media == nil {
		return nil
	}
	return &FeedMediaSummaryResponse{
		MediaType:    media.MediaType,
		TMDBID:       media.TMDBID,
		Title:        media.Title,
		PosterPath:   media.PosterPath,
		MediaVariant: media.MediaVariant,
		ParentTitle:  media.ParentTitle,
	}
}

func newID() string {
	return uuid.NewV4().String()
}
