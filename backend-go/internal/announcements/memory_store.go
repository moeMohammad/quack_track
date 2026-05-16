package announcements

import (
	"context"
	"sort"
	"sync"
	"time"
)

type MemoryStore struct {
	mu            sync.Mutex
	now           time.Time
	nextID        string
	announcements []Announcement
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{now: time.Now().UTC()}
}

func (s *MemoryStore) SetNow(now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.now = now
}

func (s *MemoryStore) SetNextID(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.nextID = id
}

func (s *MemoryStore) SaveAnnouncement(announcement Announcement) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.announcements = append(s.announcements, announcement)
}

func (s *MemoryStore) ListAllAnnouncements(_ context.Context) ([]Announcement, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows := append([]Announcement{}, s.announcements...)
	sort.SliceStable(rows, func(i, j int) bool {
		if !rows[i].UpdatedAt.Equal(rows[j].UpdatedAt) {
			return rows[i].UpdatedAt.After(rows[j].UpdatedAt)
		}
		return rows[i].CreatedAt.After(rows[j].CreatedAt)
	})
	return rows, nil
}

func (s *MemoryStore) CreateAnnouncement(_ context.Context, _ string, input Input) (Announcement, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.currentNow()
	id := s.nextID
	if id == "" {
		id = "announcement-" + time.Now().UTC().Format("20060102150405.000000000")
	}
	announcement := Announcement{
		ID:         id,
		Title:      pointerString(input.Title),
		Body:       pointerString(input.Body),
		Placements: append([]string{}, input.Placements...),
		Status:     pointerString(input.Status),
		StartsAt:   input.StartsAt,
		ExpiresAt:  input.ExpiresAt,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	s.nextID = ""
	s.announcements = append(s.announcements, announcement)
	return announcement, nil
}

func (s *MemoryStore) UpdateAnnouncement(_ context.Context, _ string, id string, input Input) (Announcement, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for index := range s.announcements {
		if s.announcements[index].ID != id {
			continue
		}
		if input.Title != nil {
			s.announcements[index].Title = *input.Title
		}
		if input.Body != nil {
			s.announcements[index].Body = *input.Body
		}
		if input.Placements != nil {
			s.announcements[index].Placements = append([]string{}, input.Placements...)
		}
		if input.Status != nil {
			s.announcements[index].Status = *input.Status
		}
		s.announcements[index].StartsAt = input.StartsAt
		s.announcements[index].ExpiresAt = input.ExpiresAt
		s.announcements[index].UpdatedAt = s.currentNow()
		return s.announcements[index], true, nil
	}
	return Announcement{}, false, nil
}

func (s *MemoryStore) UpdateAnnouncementStatus(_ context.Context, _ string, id string, status string, now time.Time) (Announcement, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.now.IsZero() {
		now = s.now
	}
	for index := range s.announcements {
		if s.announcements[index].ID != id {
			continue
		}
		s.announcements[index].Status = status
		if status == "published" {
			if s.announcements[index].PublishedAt == nil {
				s.announcements[index].PublishedAt = &now
			}
			s.announcements[index].UnpublishedAt = nil
		} else {
			s.announcements[index].UnpublishedAt = &now
		}
		s.announcements[index].UpdatedAt = now
		return s.announcements[index], true, nil
	}
	return Announcement{}, false, nil
}

func (s *MemoryStore) ListActiveAnnouncements(_ context.Context, placement string, now time.Time) ([]Announcement, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.now.IsZero() {
		now = s.now
	}
	rows := []Announcement{}
	for _, announcement := range s.announcements {
		if announcement.Status != "published" {
			continue
		}
		if !hasPlacement(announcement.Placements, placement) {
			continue
		}
		if announcement.StartsAt != nil && announcement.StartsAt.After(now) {
			continue
		}
		if announcement.ExpiresAt != nil && !announcement.ExpiresAt.After(now) {
			continue
		}
		if announcement.UnpublishedAt != nil {
			continue
		}
		rows = append(rows, announcement)
	}
	sort.SliceStable(rows, func(i, j int) bool {
		leftPublished := rows[i].PublishedAt
		rightPublished := rows[j].PublishedAt
		if leftPublished != nil || rightPublished != nil {
			if leftPublished == nil {
				return false
			}
			if rightPublished == nil {
				return true
			}
			if !leftPublished.Equal(*rightPublished) {
				return leftPublished.After(*rightPublished)
			}
		}
		leftStarts := rows[i].StartsAt
		rightStarts := rows[j].StartsAt
		if leftStarts != nil || rightStarts != nil {
			if leftStarts == nil {
				return false
			}
			if rightStarts == nil {
				return true
			}
			if !leftStarts.Equal(*rightStarts) {
				return leftStarts.After(*rightStarts)
			}
		}
		return rows[i].CreatedAt.After(rows[j].CreatedAt)
	})
	return rows, nil
}

func (s *MemoryStore) currentNow() time.Time {
	if !s.now.IsZero() {
		return s.now
	}
	return time.Now().UTC()
}

func hasPlacement(placements []string, placement string) bool {
	for _, item := range placements {
		if item == placement {
			return true
		}
	}
	return false
}

func pointerString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
