package httpapi

import (
	"context"
	"net/http"
	"quacktrack/backend/internal/notifications"
)

type NotificationApp interface {
	ListNotifications(context.Context, string, int, int) (notifications.PageResponse, error)
	UnreadCount(context.Context, string) (notifications.UnreadCountResponse, error)
	MarkRead(context.Context, string, string) error
	MarkAllRead(context.Context, string) error
}

func (s *Server) handleNotificationList(w http.ResponseWriter, r *http.Request, user AuthUser) {
	response, err := s.config.Notifications.ListNotifications(
		r.Context(),
		user.ID,
		queryInt(r, "page", 0),
		queryInt(r, "size", 10),
	)
	writeResult(w, http.StatusOK, response, err)
}

func (s *Server) handleNotificationUnreadCount(w http.ResponseWriter, r *http.Request, user AuthUser) {
	response, err := s.config.Notifications.UnreadCount(r.Context(), user.ID)
	writeResult(w, http.StatusOK, response, err)
}

func (s *Server) handleNotificationMarkRead(w http.ResponseWriter, r *http.Request, user AuthUser) {
	writeNoContent(w, s.config.Notifications.MarkRead(r.Context(), user.ID, r.PathValue("notificationID")))
}

func (s *Server) handleNotificationMarkAllRead(w http.ResponseWriter, r *http.Request, user AuthUser) {
	writeNoContent(w, s.config.Notifications.MarkAllRead(r.Context(), user.ID))
}
