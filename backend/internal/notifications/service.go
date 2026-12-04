package notifications

import (
	"context"
	"math"
	"net/http"
	"sync"
	"time"
)

type combinedCountsStore interface {
	NotificationCounts(context.Context, string) (int64, int64, error)
}

type Store interface {
	CountNotifications(context.Context, string) (int64, error)
	CountUnreadNotifications(context.Context, string) (int64, error)
	ListNotifications(context.Context, string, int, int) ([]Notification, error)
	MarkNotificationRead(context.Context, string, string, time.Time) (bool, error)
	MarkAllNotificationsRead(context.Context, string, time.Time) error
}

type Service struct {
	store Store
}

func NewService(store Store) *Service {
	return &Service{store: store}
}

func (s *Service) ListNotifications(ctx context.Context, viewerID string, page int, size int) (PageResponse, error) {
	if page < 0 {
		page = 0
	}
	if size <= 0 {
		size = 10
	}
	if size > 50 {
		size = 50
	}
	var (
		total    int64
		unread   int64
		countErr error
		items    []Notification
		itemsErr error
		wg       sync.WaitGroup
	)
	if combined, ok := s.store.(combinedCountsStore); ok {
		wg.Add(2)
		go func() {
			defer wg.Done()
			total, unread, countErr = combined.NotificationCounts(ctx, viewerID)
		}()
		go func() {
			defer wg.Done()
			items, itemsErr = s.store.ListNotifications(ctx, viewerID, size, page*size)
		}()
		wg.Wait()
	} else {
		var unreadErr error
		wg.Add(3)
		go func() {
			defer wg.Done()
			total, countErr = s.store.CountNotifications(ctx, viewerID)
		}()
		go func() {
			defer wg.Done()
			unread, unreadErr = s.store.CountUnreadNotifications(ctx, viewerID)
		}()
		go func() {
			defer wg.Done()
			items, itemsErr = s.store.ListNotifications(ctx, viewerID, size, page*size)
		}()
		wg.Wait()
		if countErr == nil {
			countErr = unreadErr
		}
	}
	if countErr != nil {
		return PageResponse{}, countErr
	}
	if itemsErr != nil {
		return PageResponse{}, itemsErr
	}
	totalPages := 0
	if total > 0 {
		totalPages = int(math.Ceil(float64(total) / float64(size)))
	}
	content := make([]NotificationResponse, 0, len(items))
	for _, item := range items {
		content = append(content, toResponse(item))
	}
	return PageResponse{
		Content:       content,
		Page:          page,
		Size:          size,
		TotalElements: total,
		TotalPages:    totalPages,
		Last:          totalPages == 0 || page+1 >= totalPages,
		UnreadCount:   unread,
	}, nil
}

func (s *Service) UnreadCount(ctx context.Context, viewerID string) (UnreadCountResponse, error) {
	unread, err := s.store.CountUnreadNotifications(ctx, viewerID)
	if err != nil {
		return UnreadCountResponse{}, err
	}
	return UnreadCountResponse{UnreadCount: unread}, nil
}

func (s *Service) MarkRead(ctx context.Context, viewerID string, notificationID string) error {
	updated, err := s.store.MarkNotificationRead(ctx, viewerID, notificationID, time.Now().UTC())
	if err != nil {
		return err
	}
	if !updated {
		return NewHTTPError(http.StatusNotFound, "Notification not found")
	}
	return nil
}

func (s *Service) MarkAllRead(ctx context.Context, viewerID string) error {
	return s.store.MarkAllNotificationsRead(ctx, viewerID, time.Now().UTC())
}

func toResponse(notification Notification) NotificationResponse {
	return NotificationResponse{
		ID:               notification.ID,
		NotificationType: notification.NotificationType,
		Actor:            normalizeActor(notification.Actor),
		PostID:           notification.PostID,
		ReviewID:         notification.ReviewID,
		CommentID:        notification.CommentID,
		Preview:          notification.Preview,
		ReadAt:           formatTimePointer(notification.ReadAt),
		CreatedAt:        formatTime(notification.CreatedAt),
	}
}

func normalizeActor(actor *ActorSummary) *ActorSummary {
	if actor == nil {
		return nil
	}
	copy := *actor
	if copy.Role == "" {
		copy.Role = "user"
	}
	return &copy
}

func formatTimePointer(value *time.Time) *string {
	if value == nil {
		return nil
	}
	formatted := formatTime(*value)
	return &formatted
}

func formatTime(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.UTC().Format(time.RFC3339)
}
