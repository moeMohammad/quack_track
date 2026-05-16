package feed

import (
	"context"
	"sort"
	"sync"
	"time"
)

type MemoryStore struct {
	mu             sync.RWMutex
	actors         map[string]Actor
	posts          map[string]Post
	extraFeedItems []FeedItem
	likes          map[string]map[string]bool
	comments       map[string]Comment
	commentOrder   []string
	notifications  []Notification
	now            time.Time
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		actors:   map[string]Actor{},
		posts:    map[string]Post{},
		likes:    map[string]map[string]bool{},
		comments: map[string]Comment{},
		now:      time.Date(2026, 5, 16, 12, 0, 0, 0, time.UTC),
	}
}

func (s *MemoryStore) Now() time.Time {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.now
}

func (s *MemoryStore) SaveActor(actor Actor) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if actor.Role == "" {
		actor.Role = "user"
	}
	s.actors[actor.ID] = actor
}

func (s *MemoryStore) SaveFeedItem(item FeedItem) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.extraFeedItems = append(s.extraFeedItems, item)
}

func (s *MemoryStore) Notifications() []Notification {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Notification, len(s.notifications))
	copy(out, s.notifications)
	return out
}

func (s *MemoryStore) FindActor(_ context.Context, userID string) (Actor, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	actor, ok := s.actors[userID]
	return actor, ok, nil
}

func (s *MemoryStore) PersistPost(_ context.Context, post Post) (Post, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if post.ID == "" {
		post.ID = newID()
	}
	if post.CreatedAt.IsZero() {
		post.CreatedAt = s.nextTimeLocked()
	}
	s.posts[post.ID] = post
	return post, nil
}

func (s *MemoryStore) ListFeed(_ context.Context, viewerID *string, following bool, types FeedTypeSet, limit int, offset int) ([]FeedItem, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	items := []FeedItem{}
	for _, post := range s.posts {
		actor, ok := s.actors[post.UserID]
		if !ok || !actor.IsActive {
			continue
		}
		if following && (viewerID == nil || post.UserID != *viewerID) {
			continue
		}
		item := s.postFeedItemLocked(post, actor, viewerID)
		if feedItemMatchesTypes(item, types) {
			items = append(items, item)
		}
	}
	for _, item := range s.extraFeedItems {
		if !item.Actor.IsActive {
			continue
		}
		if following && (viewerID == nil || item.Actor.ID != *viewerID) {
			continue
		}
		if feedItemMatchesTypes(item, types) {
			items = append(items, item)
		}
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].CreatedAt.Equal(items[j].CreatedAt) {
			return items[i].ID > items[j].ID
		}
		return items[i].CreatedAt.After(items[j].CreatedAt)
	})
	if offset >= len(items) {
		return []FeedItem{}, nil
	}
	end := offset + limit
	if limit <= 0 || end > len(items) {
		end = len(items)
	}
	out := make([]FeedItem, end-offset)
	copy(out, items[offset:end])
	return out, nil
}

func (s *MemoryStore) GetPost(_ context.Context, viewerID *string, postID string) (FeedItem, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	post, ok := s.posts[postID]
	if !ok {
		return FeedItem{}, false, nil
	}
	actor, ok := s.actors[post.UserID]
	if !ok || !actor.IsActive {
		return FeedItem{}, false, nil
	}
	return s.postFeedItemLocked(post, actor, viewerID), true, nil
}

func (s *MemoryStore) FindPostTarget(_ context.Context, postID string) (PostTarget, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	post, ok := s.posts[postID]
	if !ok {
		return PostTarget{}, false, nil
	}
	actor, ok := s.actors[post.UserID]
	if !ok || !actor.IsActive {
		return PostTarget{}, false, nil
	}
	return PostTarget{ID: post.ID, AuthorID: post.UserID, Body: post.Body}, true, nil
}

func (s *MemoryStore) LikePost(_ context.Context, userID string, postID string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.likes[postID] == nil {
		s.likes[postID] = map[string]bool{}
	}
	if s.likes[postID][userID] {
		return false, nil
	}
	s.likes[postID][userID] = true
	return true, nil
}

func (s *MemoryStore) UnlikePost(_ context.Context, userID string, postID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.likes[postID] != nil {
		delete(s.likes[postID], userID)
	}
	return nil
}

func (s *MemoryStore) CountPostComments(_ context.Context, postID string) (int64, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return int64(len(s.activeCommentsLocked(postID))), nil
}

func (s *MemoryStore) ListPostComments(_ context.Context, postID string, limit int, offset int, recent bool) ([]Comment, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	comments := s.activeCommentsLocked(postID)
	sort.SliceStable(comments, func(i, j int) bool {
		if comments[i].CreatedAt.Equal(comments[j].CreatedAt) {
			if recent {
				return comments[i].ID > comments[j].ID
			}
			return comments[i].ID < comments[j].ID
		}
		if recent {
			return comments[i].CreatedAt.After(comments[j].CreatedAt)
		}
		return comments[i].CreatedAt.Before(comments[j].CreatedAt)
	})
	if offset >= len(comments) {
		return []Comment{}, nil
	}
	end := offset + limit
	if limit <= 0 || end > len(comments) {
		end = len(comments)
	}
	out := make([]Comment, end-offset)
	copy(out, comments[offset:end])
	return out, nil
}

func (s *MemoryStore) FindCommentReplyTarget(_ context.Context, postID string, commentID string) (Actor, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	comment, ok := s.comments[commentID]
	if !ok || comment.PostID != postID {
		return Actor{}, false, nil
	}
	actor, ok := s.actors[comment.Author.ID]
	if !ok || !actor.IsActive {
		return Actor{}, false, nil
	}
	return actor, true, nil
}

func (s *MemoryStore) PersistComment(_ context.Context, comment Comment) (Comment, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if comment.ID == "" {
		comment.ID = newID()
	}
	if comment.CreatedAt.IsZero() {
		comment.CreatedAt = s.nextTimeLocked()
	}
	s.comments[comment.ID] = comment
	s.commentOrder = append(s.commentOrder, comment.ID)
	return comment, nil
}

func (s *MemoryStore) CreateNotification(_ context.Context, notification Notification) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if notification.RecipientID == "" || notification.RecipientID == notification.ActorID {
		return nil
	}
	s.notifications = append(s.notifications, notification)
	return nil
}

func (s *MemoryStore) postFeedItemLocked(post Post, actor Actor, viewerID *string) FeedItem {
	likedByViewer := false
	if viewerID != nil && s.likes[post.ID] != nil {
		likedByViewer = s.likes[post.ID][*viewerID]
	}
	body := post.Body
	return FeedItem{
		ID:            post.ID,
		FeedItemType:  "post",
		Actor:         actor,
		Body:          &body,
		CreatedAt:     post.CreatedAt,
		LikeCount:     int64(len(s.likes[post.ID])),
		CommentCount:  int64(len(s.activeCommentsLocked(post.ID))),
		LikedByViewer: likedByViewer,
	}
}

func (s *MemoryStore) activeCommentsLocked(postID string) []Comment {
	comments := []Comment{}
	for _, id := range s.commentOrder {
		comment, ok := s.comments[id]
		if !ok || comment.PostID != postID {
			continue
		}
		actor, ok := s.actors[comment.Author.ID]
		if !ok || !actor.IsActive {
			continue
		}
		comment.Author = actor
		if comment.ReplyToUserID != nil {
			if replyActor, ok := s.actors[*comment.ReplyToUserID]; ok && replyActor.IsActive {
				comment.ReplyToUser = &replyActor
			}
		}
		comments = append(comments, comment)
	}
	return comments
}

func (s *MemoryStore) nextTimeLocked() time.Time {
	s.now = s.now.Add(time.Second)
	return s.now
}

func feedItemMatchesTypes(item FeedItem, types FeedTypeSet) bool {
	if !types.Status && !types.Review && !types.Post {
		return false
	}
	if item.ActivityType != nil && *item.ActivityType == "review_published" {
		return types.Review
	}
	if item.FeedItemType == "post" && item.ActivityType == nil {
		return types.Post
	}
	return types.Status
}
