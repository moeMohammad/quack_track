package reports

import (
	"context"
	"sync"
)

type MemoryStore struct {
	mu             sync.Mutex
	posts          map[string]PostTarget
	reviewAuthors  map[string]string
	commentAuthors map[string]string
	activeUsers    map[string]bool
	reports        map[string]Report
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		posts:          map[string]PostTarget{},
		reviewAuthors:  map[string]string{},
		commentAuthors: map[string]string{},
		activeUsers:    map[string]bool{},
		reports:        map[string]Report{},
	}
}

func (s *MemoryStore) SavePostTarget(postID string, target PostTarget) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.posts[postID] = target
}

func (s *MemoryStore) SaveReviewAuthor(reviewID string, authorID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reviewAuthors[reviewID] = authorID
}

func (s *MemoryStore) SaveCommentAuthor(commentID string, authorID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.commentAuthors[commentID] = authorID
}

func (s *MemoryStore) SaveUser(userID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.activeUsers[userID] = true
}

func (s *MemoryStore) Reports() []Report {
	s.mu.Lock()
	defer s.mu.Unlock()
	reports := make([]Report, 0, len(s.reports))
	for _, report := range s.reports {
		reports = append(reports, report)
	}
	return reports
}

func (s *MemoryStore) FindReportPostTarget(_ context.Context, postID string) (PostTarget, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	target, ok := s.posts[postID]
	return target, ok, nil
}

func (s *MemoryStore) FindReviewAuthor(_ context.Context, reviewID string) (string, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	authorID, ok := s.reviewAuthors[reviewID]
	return authorID, ok, nil
}

func (s *MemoryStore) FindCommentAuthor(_ context.Context, commentID string) (string, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	authorID, ok := s.commentAuthors[commentID]
	return authorID, ok, nil
}

func (s *MemoryStore) FindActiveUser(_ context.Context, userID string) (string, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.activeUsers[userID] {
		return "", false, nil
	}
	return userID, true, nil
}

func (s *MemoryStore) PersistReport(_ context.Context, report Report) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := report.ReporterID + ":" + report.TargetType + ":" + report.TargetID
	if _, ok := s.reports[key]; ok {
		return nil
	}
	s.reports[key] = report
	return nil
}
