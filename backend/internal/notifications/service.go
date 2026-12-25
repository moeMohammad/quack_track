package notifications

import (
	"context"
	"net/http"
	"sync"
	"time"

	"quacktrack/backend/internal/paging"
	"quacktrack/backend/internal/timefmt"
)

type Store interface {
	NotificationCounts(context.Context, string) (total int64, unread int64, err error)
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
	page, size = paging.Clamp(page, size, 10, 50)
	var (
		total    int64
		unread   int64
		countErr error
		items    []Notification
		itemsErr error
		wg       sync.WaitGroup
	)
	wg.Go(func() {
		total, unread, countErr = s.store.NotificationCounts(ctx, viewerID)
	})
	wg.Go(func() {
		items, itemsErr = s.store.ListNotifications(ctx, viewerID, size, page*size)
	})
	wg.Wait()
	if countErr != nil {
		return PageResponse{}, countErr
	}
	if itemsErr != nil {
		return PageResponse{}, itemsErr
	}
	totalPages := paging.TotalPages(total, size)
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
		Last:          page+1 >= totalPages,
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
		Actor:            notification.Actor,
		PostID:           notification.PostID,
		ReviewID:         notification.ReviewID,
		CommentID:        notification.CommentID,
		Preview:          notification.Preview,
		ReadAt:           timefmt.RFC3339Pointer(notification.ReadAt),
		CreatedAt:        timefmt.RFC3339(notification.CreatedAt),
	}
}
