package httpapi

import (
	"context"
	"net/http"
	"quacktrack/backend/internal/announcements"
)

type AnnouncementApp interface {
	Active(context.Context, string) ([]announcements.Response, error)
	ListAll(context.Context) ([]announcements.Response, error)
	Create(context.Context, string, announcements.Request) (announcements.Response, error)
	Update(context.Context, string, string, announcements.Request) (announcements.Response, error)
	Publish(context.Context, string, string) (announcements.Response, error)
	Unpublish(context.Context, string, string) (announcements.Response, error)
}

func (s *Server) handleAnnouncementActive(w http.ResponseWriter, r *http.Request) {
	response, err := s.requireAnnouncements().Active(r.Context(), r.URL.Query().Get("placement"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleAdminAnnouncementList(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAdminUser(w, r); !ok {
		return
	}
	response, err := s.requireAnnouncements().ListAll(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleAdminAnnouncementCreate(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAdminUser(w, r)
	if !ok {
		return
	}
	var request announcements.Request
	if !decodeJSON(w, r, &request) {
		return
	}
	response, err := s.requireAnnouncements().Create(r.Context(), user.ID, request)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, response)
}

func (s *Server) handleAdminAnnouncementUpdate(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAdminUser(w, r)
	if !ok {
		return
	}
	var request announcements.Request
	if !decodeJSON(w, r, &request) {
		return
	}
	response, err := s.requireAnnouncements().Update(r.Context(), user.ID, r.PathValue("announcementID"), request)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleAdminAnnouncementPublish(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAdminUser(w, r)
	if !ok {
		return
	}
	response, err := s.requireAnnouncements().Publish(r.Context(), user.ID, r.PathValue("announcementID"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleAdminAnnouncementUnpublish(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAdminUser(w, r)
	if !ok {
		return
	}
	response, err := s.requireAnnouncements().Unpublish(r.Context(), user.ID, r.PathValue("announcementID"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}
