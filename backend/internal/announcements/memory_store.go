package announcements

import (
	"context"
	"slices"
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
	now := s.now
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
	if announcement.Status == "published" {
		announcement.PublishedAt = &now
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
			if *input.Status == "published" && s.announcements[index].PublishedAt == nil {
				s.announcements[index].PublishedAt = new(s.now)
			}
			if *input.Status == "published" || *input.Status == "scheduled" {
				s.announcements[index].UnpublishedAt = nil
			}
		}
		if input.StartsAt != nil || s.announcements[index].Status != "scheduled" {
			s.announcements[index].StartsAt = input.StartsAt
		}
		s.announcements[index].ExpiresAt = input.ExpiresAt
		s.announcements[index].UpdatedAt = s.now
		return s.announcements[index], true, nil
	}
	return Announcement{}, false, nil
}

func (s *MemoryStore) UpdateAnnouncementStatus(_ context.Context, _ string, id string, status string, _ time.Time) (Announcement, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now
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

func (s *MemoryStore) ListActiveAnnouncements(_ context.Context, placement string, _ time.Time) ([]Announcement, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows := []Announcement{}
	for _, announcement := range s.announcements {
		if slices.Contains(announcement.Placements, placement) {
			rows = append(rows, announcement)
		}
	}
	return rows, nil
}

func pointerString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
