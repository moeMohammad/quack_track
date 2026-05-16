package reviews

import (
	"context"
	"sort"
	"sync"
	"time"

	"quacktrack/backend-go/internal/library"
)

type MemoryStore struct {
	mu        sync.Mutex
	users     map[string]User
	media     map[string]library.Media
	reviews   map[string]Review
	reactions map[string]string
	activity  []ReviewActivity
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		users:     map[string]User{},
		media:     map[string]library.Media{},
		reviews:   map[string]Review{},
		reactions: map[string]string{},
		activity:  []ReviewActivity{},
	}
}

func (s *MemoryStore) SaveUser(user User) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.users[user.ID] = user
}

func (s *MemoryStore) FindReviewUserByID(_ context.Context, userID string) (User, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	user, ok := s.users[userID]
	return user, ok, nil
}

func (s *MemoryStore) FindReviewUserByUsername(_ context.Context, username string) (User, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, user := range s.users {
		if equalFold(user.Username, username) {
			return user, true, nil
		}
	}
	return User{}, false, nil
}

func (s *MemoryStore) FindMedia(_ context.Context, mediaType string, tmdbID int64, variant string) (library.Media, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	media, ok := s.media[mediaKey(mediaType, tmdbID, variant)]
	return media, ok, nil
}

func (s *MemoryStore) SaveMedia(_ context.Context, media library.Media) (library.Media, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if media.ID == "" {
		media.ID = newID()
	}
	s.media[mediaKey(media.MediaType, media.TMDBID, media.Variant)] = media
	return media, nil
}

func (s *MemoryStore) FindReviewByID(_ context.Context, reviewID string) (Review, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	review, ok := s.reviews[reviewID]
	return review, ok, nil
}

func (s *MemoryStore) FindExistingReview(_ context.Context, userID string, mediaID string, target ReviewTarget) (Review, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, review := range s.reviews {
		if review.UserID == userID && review.MediaID == mediaID && targetMatches(review, target) {
			return review, true, nil
		}
	}
	return Review{}, false, nil
}

func (s *MemoryStore) SaveReview(_ context.Context, review Review) (Review, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UTC()
	if review.ID == "" {
		review.ID = newID()
		review.CreatedAt = now
	}
	if review.CreatedAt.IsZero() {
		review.CreatedAt = now
	}
	review.UpdatedAt = now
	if review.Visibility == "" {
		review.Visibility = "public"
	}
	s.reviews[review.ID] = review
	return review, nil
}

func (s *MemoryStore) ListReviewsByTarget(_ context.Context, mediaID string, target ReviewTarget) ([]Review, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows := []Review{}
	for _, review := range s.reviews {
		if review.MediaID == mediaID && targetMatches(review, target) {
			rows = append(rows, review)
		}
	}
	return rows, nil
}

func (s *MemoryStore) ListReviewsByUser(_ context.Context, userID string) ([]Review, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows := []Review{}
	for _, review := range s.reviews {
		if review.UserID == userID {
			rows = append(rows, review)
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		return rows[i].UpdatedAt.After(rows[j].UpdatedAt)
	})
	return rows, nil
}

func (s *MemoryStore) SetReviewVote(_ context.Context, userID string, reviewID string, vote string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reactions[reactionKey(userID, reviewID)] = vote
	return nil
}

func (s *MemoryStore) ClearReviewVote(_ context.Context, userID string, reviewID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.reactions, reactionKey(userID, reviewID))
	return nil
}

func (s *MemoryStore) ReviewVoteCounts(_ context.Context, reviewID string) (int64, int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var upvotes int64
	var downvotes int64
	for key, vote := range s.reactions {
		if reviewIDFromReactionKey(key) != reviewID {
			continue
		}
		if vote == "upvote" {
			upvotes++
		}
		if vote == "downvote" {
			downvotes++
		}
	}
	return upvotes, downvotes, nil
}

func (s *MemoryStore) ViewerVote(_ context.Context, userID string, reviewID string) (*string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	vote, ok := s.reactions[reactionKey(userID, reviewID)]
	if !ok {
		return nil, nil
	}
	return &vote, nil
}

func (s *MemoryStore) CreateReviewActivity(_ context.Context, activity ReviewActivity) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.activity = append(s.activity, activity)
	return nil
}

func (s *MemoryStore) ReviewActivities() []ReviewActivity {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]ReviewActivity, len(s.activity))
	copy(out, s.activity)
	return out
}
