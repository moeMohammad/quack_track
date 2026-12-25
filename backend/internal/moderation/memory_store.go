package moderation

import (
	"context"
	"sync"
)

type MemoryStore struct {
	mu sync.Mutex

	postTargets    map[string]Target
	reviewTargets  map[string]Target
	deletedPosts   map[string]*string
	deletedReviews map[string]*string

	notifications []Notification
	warnings      []Warning
	suspensions   []Restriction
	bans          []Restriction
	revokedUsers  []string
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		postTargets:    map[string]Target{},
		reviewTargets:  map[string]Target{},
		deletedPosts:   map[string]*string{},
		deletedReviews: map[string]*string{},
	}
}

func (s *MemoryStore) SavePostTarget(target Target) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.postTargets[target.ID] = target
}

func (s *MemoryStore) SaveReviewTarget(target Target) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reviewTargets[target.ID] = target
}

func (s *MemoryStore) FindPostModerationTarget(_ context.Context, postID string) (Target, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	target, ok := s.postTargets[postID]
	return target, ok, nil
}

func (s *MemoryStore) FindReviewModerationTarget(_ context.Context, reviewID string) (Target, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	target, ok := s.reviewTargets[reviewID]
	return target, ok, nil
}

func (s *MemoryStore) ModerationTx(_ context.Context, fn func(Tx) error) error {
	return fn(s)
}

func (s *MemoryStore) DeletePost(_ context.Context, _ string, postID string, reason *string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.postTargets[postID]; !ok {
		return false, nil
	}
	s.deletedPosts[postID] = reason
	return true, nil
}

func (s *MemoryStore) DeleteReview(_ context.Context, _ string, reviewID string, reason *string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.reviewTargets[reviewID]; !ok {
		return false, nil
	}
	s.deletedReviews[reviewID] = reason
	return true, nil
}

func (s *MemoryStore) CreateDeletionNotification(_ context.Context, notification Notification) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.notifications = append(s.notifications, notification)
	return nil
}

func (s *MemoryStore) CreateModerationWarning(_ context.Context, warning Warning) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.warnings = append(s.warnings, warning)
	count := 0
	for _, existing := range s.warnings {
		if existing.UserID == warning.UserID {
			count++
		}
	}
	return count, nil
}

func (s *MemoryStore) SuspendUserForModeration(_ context.Context, restriction Restriction) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, ban := range s.bans {
		if ban.UserID == restriction.UserID {
			return false, nil
		}
	}
	for _, suspension := range s.suspensions {
		if suspension.UserID == restriction.UserID && suspension.Until.After(restriction.Until) {
			return false, nil
		}
	}
	s.suspensions = append(s.suspensions, restriction)
	return true, nil
}

func (s *MemoryStore) BanUserForModeration(_ context.Context, restriction Restriction) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.bans = append(s.bans, restriction)
	return nil
}

func (s *MemoryStore) RevokeUserSessions(_ context.Context, userID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.revokedUsers = append(s.revokedUsers, userID)
	return nil
}
