package feed

import (
	"context"
	"crypto/rand"
	"fmt"
	"math"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"
)

const maxPostLength = 280
const maxCommentLength = 1000
const maxPreviewLength = 160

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
	if page < 0 {
		page = 0
	}
	if size <= 0 {
		size = 20
	}
	if size > 100 {
		size = 100
	}
	if following && viewerID == nil {
		return PagedResponse[FeedItemResponse]{
			Content:       []FeedItemResponse{},
			Page:          page,
			Size:          0,
			TotalElements: 0,
			TotalPages:    0,
			Last:          true,
		}, nil
	}
	items, err := s.store.ListFeed(ctx, viewerID, following, parseFeedTypes(rawTypes), size, page*size)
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
	body, err := cleanPostBody(request.Body)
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
		_ = s.createNotification(ctx, Notification{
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
	if page < 0 {
		page = 0
	}
	if size <= 0 {
		size = 20
	}
	if size > 100 {
		size = 100
	}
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
	totalPages := 0
	if total > 0 {
		totalPages = int(math.Ceil(float64(total) / float64(size)))
	}
	return PagedResponse[PostCommentResponse]{
		Content:       content,
		Page:          page,
		Size:          size,
		TotalElements: total,
		TotalPages:    totalPages,
		Last:          totalPages == 0 || page+1 >= totalPages,
	}, nil
}

func (s *Service) CreateComment(ctx context.Context, viewerID string, postID string, request CreateCommentRequest) (PostCommentResponse, error) {
	body, err := cleanCommentBody(request.Body)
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
	preview := preview(body)
	if post.AuthorID != viewerID && (replyToUserID == nil || post.AuthorID != *replyToUserID) {
		_ = s.createNotification(ctx, Notification{
			RecipientID:      post.AuthorID,
			ActorID:          viewerID,
			NotificationType: "post_commented",
			PostID:           &postID,
			CommentID:        &comment.ID,
			Preview:          &preview,
		})
	}
	if replyToUserID != nil && *replyToUserID != viewerID {
		_ = s.createNotification(ctx, Notification{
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

func (s *Service) createNotification(ctx context.Context, notification Notification) error {
	if notification.RecipientID == "" || notification.RecipientID == notification.ActorID {
		return nil
	}
	return s.store.CreateNotification(ctx, notification)
}

func cleanPostBody(raw string) (string, error) {
	body := strings.TrimSpace(raw)
	if body == "" {
		return "", NewHTTPError(http.StatusBadRequest, "body must not be blank")
	}
	if utf8.RuneCountInString(body) > maxPostLength {
		return "", NewHTTPError(http.StatusBadRequest, "body must be 280 characters or fewer")
	}
	return body, nil
}

func cleanCommentBody(raw string) (string, error) {
	body := strings.TrimSpace(raw)
	if body == "" {
		return "", NewHTTPError(http.StatusBadRequest, "body must not be blank")
	}
	if utf8.RuneCountInString(body) > maxCommentLength {
		return "", NewHTTPError(http.StatusBadRequest, "body must be 1000 characters or fewer")
	}
	return body, nil
}

func parseFeedTypes(raw string) FeedTypeSet {
	if raw == "" {
		return allFeedTypes()
	}
	if strings.TrimSpace(raw) == "" {
		return noFeedTypes()
	}
	var parsed FeedTypeSet
	for _, token := range strings.Split(raw, ",") {
		switch strings.ToLower(strings.TrimSpace(token)) {
		case "":
			continue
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
		CreatedAt:     formatTime(item.CreatedAt),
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
		CreatedAt:       formatTime(comment.CreatedAt),
	}
}

func toActorSummary(actor Actor) ActorSummaryResponse {
	role := actor.Role
	if strings.TrimSpace(role) == "" {
		role = "user"
	}
	return ActorSummaryResponse{
		ID:        actor.ID,
		Username:  actor.Username,
		AvatarURL: actor.AvatarURL,
		Role:      role,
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
	variant := media.MediaVariant
	if strings.TrimSpace(variant) == "" {
		variant = "main"
	}
	return &FeedMediaSummaryResponse{
		MediaType:    media.MediaType,
		TMDBID:       media.TMDBID,
		Title:        media.Title,
		PosterPath:   media.PosterPath,
		MediaVariant: variant,
		ParentTitle:  media.ParentTitle,
	}
}

func preview(body string) string {
	compact := strings.Join(strings.Fields(body), " ")
	if utf8.RuneCountInString(compact) <= maxPreviewLength {
		return compact
	}
	runes := []rune(compact)
	return strings.TrimRightFunc(string(runes[:maxPreviewLength-1]), func(r rune) bool {
		return r == ' ' || r == '\t' || r == '\n' || r == '\r'
	}) + "…"
}

func formatTime(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.UTC().Format(time.RFC3339)
}

func newID() string {
	var bytes [16]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		panic(err)
	}
	bytes[6] = (bytes[6] & 0x0f) | 0x40
	bytes[8] = (bytes[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		bytes[0:4],
		bytes[4:6],
		bytes[6:8],
		bytes[8:10],
		bytes[10:16],
	)
}
