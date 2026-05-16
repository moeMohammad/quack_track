package notifications

import (
	"context"
	"sort"
	"sync"
	"time"
)

type MemoryStore struct {
	mu            sync.Mutex
	notifications map[string]Notification
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{notifications: map[string]Notification{}}
}

func (s *MemoryStore) SaveNotification(notification Notification) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.notifications[notification.ID] = notification
}

func (s *MemoryStore) Notification(id string) (Notification, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	notification, ok := s.notifications[id]
	return notification, ok
}

func (s *MemoryStore) CountNotifications(_ context.Context, viewerID string) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var count int64
	for _, notification := range s.notifications {
		if notification.RecipientID == viewerID {
			count++
		}
	}
	return count, nil
}

func (s *MemoryStore) CountUnreadNotifications(_ context.Context, viewerID string) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var count int64
	for _, notification := range s.notifications {
		if notification.RecipientID == viewerID && notification.ReadAt == nil {
			count++
		}
	}
	return count, nil
}

func (s *MemoryStore) ListNotifications(_ context.Context, viewerID string, limit int, offset int) ([]Notification, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows := make([]Notification, 0)
	for _, notification := range s.notifications {
		if notification.RecipientID == viewerID {
			rows = append(rows, notification)
		}
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if !rows[i].CreatedAt.Equal(rows[j].CreatedAt) {
			return rows[i].CreatedAt.After(rows[j].CreatedAt)
		}
		return rows[i].ID > rows[j].ID
	})
	if offset > len(rows) {
		return []Notification{}, nil
	}
	end := offset + limit
	if end > len(rows) {
		end = len(rows)
	}
	return append([]Notification{}, rows[offset:end]...), nil
}

func (s *MemoryStore) MarkNotificationRead(_ context.Context, viewerID string, notificationID string, now time.Time) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	notification, ok := s.notifications[notificationID]
	if !ok || notification.RecipientID != viewerID {
		return false, nil
	}
	if notification.ReadAt == nil {
		notification.ReadAt = &now
		s.notifications[notificationID] = notification
	}
	return true, nil
}

func (s *MemoryStore) MarkAllNotificationsRead(_ context.Context, viewerID string, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, notification := range s.notifications {
		if notification.RecipientID == viewerID && notification.ReadAt == nil {
			notification.ReadAt = &now
			s.notifications[id] = notification
		}
	}
	return nil
}
