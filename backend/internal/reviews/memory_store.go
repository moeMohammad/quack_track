package reviews

import (
	"context"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"quacktrack/backend/internal/library"
	"quacktrack/backend/internal/paging"
)

type MemoryStore struct {
	mu        sync.Mutex
	users     map[string]User
	media     map[string]library.Media
	reviews   map[string]Review
	reactions map[[2]string]string // keyed by user ID, review ID
	activity  []ReviewActivity
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		users:     map[string]User{},
		media:     map[string]library.Media{},
		reviews:   map[string]Review{},
		reactions: map[[2]string]string{},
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
		if strings.EqualFold(user.Username, username) {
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

func (s *MemoryStore) FindMediaByID(_ context.Context, mediaID string) (library.Media, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, media := range s.media {
		if media.ID == mediaID {
			return media, true, nil
		}
	}
	return library.Media{}, false, nil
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
	review.UpdatedAt = now
	s.reviews[review.ID] = review
	return review, nil
}

func (s *MemoryStore) ListReviewPageByTarget(_ context.Context, viewerID *string, media library.Media, target ReviewTarget, sortField string, limit int, offset int) ([]ReviewListRow, int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows := []ReviewListRow{}
	for _, review := range s.reviews {
		author := s.users[review.UserID]
		if review.MediaID == media.ID && targetMatches(review, target) && author.IsActive {
			rows = append(rows, s.reviewListRow(viewerID, review, author, media))
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		if !strings.EqualFold(sortField, "recent") {
			left := wilsonLowerBound(rows[i].UpvoteCount, rows[i].DownvoteCount)
			right := wilsonLowerBound(rows[j].UpvoteCount, rows[j].DownvoteCount)
			if left != right {
				return left > right
			}
			if rows[i].UpvoteCount != rows[j].UpvoteCount {
				return rows[i].UpvoteCount > rows[j].UpvoteCount
			}
		}
		return rows[i].Review.UpdatedAt.After(rows[j].Review.UpdatedAt)
	})
	return paging.Window(rows, limit, offset), int64(len(rows)), nil
}

func (s *MemoryStore) ListReviewPageByUser(_ context.Context, viewerID *string, author User, limit int, offset int) ([]ReviewListRow, int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows := []ReviewListRow{}
	for _, media := range s.media {
		for _, review := range s.reviews {
			if review.UserID == author.ID && review.MediaID == media.ID {
				rows = append(rows, s.reviewListRow(viewerID, review, author, media))
			}
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		return rows[i].Review.UpdatedAt.After(rows[j].Review.UpdatedAt)
	})
	return paging.Window(rows, limit, offset), int64(len(rows)), nil
}

func (s *MemoryStore) reviewListRow(viewerID *string, review Review, author User, media library.Media) ReviewListRow {
	row := ReviewListRow{Review: review, Author: author, Media: media}
	row.UpvoteCount, row.DownvoteCount = s.voteCounts(review.ID)
	if viewerID != nil {
		if vote, ok := s.reactions[[2]string{*viewerID, review.ID}]; ok {
			row.ViewerVote = &vote
		}
	}
	return row
}

func (s *MemoryStore) SetReviewVote(_ context.Context, userID string, reviewID string, vote string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reactions[[2]string{userID, reviewID}] = vote
	return nil
}

func (s *MemoryStore) ClearReviewVote(_ context.Context, userID string, reviewID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.reactions, [2]string{userID, reviewID})
	return nil
}

func (s *MemoryStore) ReviewVoteCounts(_ context.Context, reviewID string) (int64, int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	upvotes, downvotes := s.voteCounts(reviewID)
	return upvotes, downvotes, nil
}

func (s *MemoryStore) voteCounts(reviewID string) (int64, int64) {
	var upvotes int64
	var downvotes int64
	for key, vote := range s.reactions {
		if key[1] != reviewID {
			continue
		}
		if vote == "upvote" {
			upvotes++
		}
		if vote == "downvote" {
			downvotes++
		}
	}
	return upvotes, downvotes
}

func (s *MemoryStore) ViewerVote(_ context.Context, userID string, reviewID string) (*string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	vote, ok := s.reactions[[2]string{userID, reviewID}]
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
	return slices.Clone(s.activity)
}
