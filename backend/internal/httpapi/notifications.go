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

func (s *Server) handleNotificationList(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	response, err := s.requireNotifications().ListNotifications(
		r.Context(),
		user.ID,
		queryInt(r, "page", 0),
		queryInt(r, "size", 10),
	)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleNotificationUnreadCount(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	response, err := s.requireNotifications().UnreadCount(r.Context(), user.ID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleNotificationMarkRead(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	if err := s.requireNotifications().MarkRead(r.Context(), user.ID, r.PathValue("notificationID")); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleNotificationMarkAllRead(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	if err := s.requireNotifications().MarkAllRead(r.Context(), user.ID); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
