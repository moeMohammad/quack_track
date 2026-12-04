package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"quacktrack/backend/internal/calendar"
	"quacktrack/backend/internal/library"
)

const calendarFeedPrefix = "/api/calendar/"

type CalendarApp interface {
	Status(context.Context, string) (calendar.FeedStatus, error)
	CreateLink(context.Context, string) (calendar.FeedLink, error)
	Disable(context.Context, string) error
	Render(context.Context, string) (string, error)
}

func (s *Server) requireCalendar() CalendarApp {
	if s.config.Calendar == nil {
		panic("httpapi: ServerConfig.Calendar is required for calendar routes")
	}
	return s.config.Calendar
}

func (s *Server) handleExportMe(w http.ResponseWriter, r *http.Request) {
	export, err := s.requireApp().ExportMe(r.Context(), s.readSessionCookie(r))
	if err != nil {
		writeError(w, err)
		return
	}
	filename := "quacktrack-export-" + time.Now().UTC().Format(time.DateOnly) + ".json"
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	writeJSON(w, http.StatusOK, export)
}

func (s *Server) handleLibraryImport(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	var request library.ImportRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	response, err := s.requireLibrary().ImportBatch(r.Context(), user.ID, request)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleCalendarFeedStatus(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	status, err := s.requireCalendar().Status(r.Context(), user.ID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, status)
}

func (s *Server) handleCalendarFeedCreate(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	link, err := s.requireCalendar().CreateLink(r.Context(), user.ID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, link)
}

func (s *Server) handleCalendarFeedDisable(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	if err := s.requireCalendar().Disable(r.Context(), user.ID); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleCalendarFeed is public because calendar apps can't log in. The token in
// the URL is the credential, and any failure looks the same so a guessed token
// reveals nothing.
func (s *Server) handleCalendarFeed(w http.ResponseWriter, r *http.Request) {
	token, ok := strings.CutSuffix(r.PathValue("file"), ".ics")
	if !ok || token == "" {
		writeError(w, NewHTTPError(http.StatusNotFound, "Calendar feed not found"))
		return
	}
	body, err := s.requireCalendar().Render(r.Context(), token)
	if errors.Is(err, calendar.ErrFeedNotFound) {
		writeError(w, NewHTTPError(http.StatusNotFound, "Calendar feed not found"))
		return
	}
	if err != nil {
		writeError(w, err)
		return
	}
	raw := []byte(body)
	etag := computeETag(raw)
	w.Header().Set("Content-Type", "text/calendar; charset=utf-8")
	w.Header().Set("Cache-Control", "private, max-age=3600")
	w.Header().Set("ETag", etag)
	w.Header().Del("Pragma")
	w.Header().Del("Expires")
	if etagMatches(r.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}
