package announcements

import (
	"context"
	"net/http"
	"quacktrack/backend/internal/timefmt"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const activeCacheTTL = 60 * time.Second

var allowedPlacements = map[string]bool{
	"home":   true,
	"social": true,
}

var allowedStatuses = map[string]bool{
	"draft":       true,
	"scheduled":   true,
	"published":   true,
	"unpublished": true,
}

type Store interface {
	ListActiveAnnouncements(context.Context, string, time.Time) ([]Announcement, error)
	ListAllAnnouncements(context.Context) ([]Announcement, error)
	CreateAnnouncement(context.Context, string, Input) (Announcement, error)
	UpdateAnnouncement(context.Context, string, string, Input) (Announcement, bool, error)
	UpdateAnnouncementStatus(context.Context, string, string, string, time.Time) (Announcement, bool, error)
}

type cachedAnnouncements struct {
	items     []Response
	expiresAt time.Time
}

type Service struct {
	store Store
	mu    sync.RWMutex
	cache map[string]cachedAnnouncements
}

func NewService(store Store) *Service {
	return &Service{
		store: store,
		cache: make(map[string]cachedAnnouncements, len(allowedPlacements)),
	}
}

func (s *Service) invalidateCache() {
	s.mu.Lock()
	clear(s.cache)
	s.mu.Unlock()
}

func (s *Service) Active(ctx context.Context, placement string) ([]Response, error) {
	normalized, err := normalizePlacement(placement)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	s.mu.RLock()
	if entry, ok := s.cache[normalized]; ok && now.Before(entry.expiresAt) {
		s.mu.RUnlock()
		return entry.items, nil
	}
	s.mu.RUnlock()

	rows, err := s.store.ListActiveAnnouncements(ctx, normalized, now)
	if err != nil {
		return nil, err
	}
	responses := toResponses(rows)
	s.mu.Lock()
	s.cache[normalized] = cachedAnnouncements{
		items:     responses,
		expiresAt: now.Add(activeCacheTTL),
	}
	s.mu.Unlock()
	return responses, nil
}

func (s *Service) ListAll(ctx context.Context) ([]Response, error) {
	rows, err := s.store.ListAllAnnouncements(ctx)
	if err != nil {
		return nil, err
	}
	return toResponses(rows), nil
}

func (s *Service) Create(ctx context.Context, actorID string, request Request) (Response, error) {
	input, err := normalizeInput(request, true)
	if err != nil {
		return Response{}, err
	}
	announcement, err := s.store.CreateAnnouncement(ctx, actorID, input)
	if err != nil {
		return Response{}, err
	}
	s.invalidateCache()
	return toResponse(announcement), nil
}

func (s *Service) Update(ctx context.Context, actorID string, announcementID string, request Request) (Response, error) {
	input, err := normalizeInput(request, false)
	if err != nil {
		return Response{}, err
	}
	announcement, found, err := s.store.UpdateAnnouncement(ctx, actorID, strings.TrimSpace(announcementID), input)
	if err != nil {
		return Response{}, err
	}
	if !found {
		return Response{}, NewHTTPError(http.StatusNotFound, "Announcement not found")
	}
	s.invalidateCache()
	return toResponse(announcement), nil
}

func (s *Service) Publish(ctx context.Context, actorID string, announcementID string) (Response, error) {
	return s.updateStatus(ctx, actorID, announcementID, "published")
}

func (s *Service) Unpublish(ctx context.Context, actorID string, announcementID string) (Response, error) {
	return s.updateStatus(ctx, actorID, announcementID, "unpublished")
}

func (s *Service) updateStatus(ctx context.Context, actorID string, announcementID string, status string) (Response, error) {
	announcement, found, err := s.store.UpdateAnnouncementStatus(ctx, actorID, strings.TrimSpace(announcementID), status, time.Now().UTC())
	if err != nil {
		return Response{}, err
	}
	if !found {
		return Response{}, NewHTTPError(http.StatusNotFound, "Announcement not found")
	}
	s.invalidateCache()
	return toResponse(announcement), nil
}

func normalizeInput(request Request, create bool) (Input, error) {
	title, err := normalizeText(request.Title, create, 120, "Title")
	if err != nil {
		return Input{}, err
	}
	body, err := normalizeText(request.Body, create, 3000, "Body")
	if err != nil {
		return Input{}, err
	}
	placements, err := normalizeInputPlacements(request.Placements, create)
	if err != nil {
		return Input{}, err
	}
	status, err := normalizeInputStatus(request.Status, create)
	if err != nil {
		return Input{}, err
	}
	if status != nil && *status == "scheduled" && request.StartsAt == nil {
		return Input{}, NewHTTPError(http.StatusBadRequest, "Scheduled announcements need a start time")
	}
	if request.StartsAt != nil && request.ExpiresAt != nil && !request.ExpiresAt.After(*request.StartsAt) {
		return Input{}, NewHTTPError(http.StatusBadRequest, "Expiration must be after start time")
	}
	return Input{
		Title:      title,
		Body:       body,
		Placements: placements,
		Status:     status,
		StartsAt:   request.StartsAt,
		ExpiresAt:  request.ExpiresAt,
	}, nil
}

func normalizeText(raw string, required bool, max int, label string) (*string, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		if required {
			return nil, NewHTTPError(http.StatusBadRequest, label+" is required")
		}
		return nil, nil
	}
	if utf8.RuneCountInString(value) > max {
		return nil, NewHTTPError(http.StatusBadRequest, label+" is too long")
	}
	return &value, nil
}

func normalizeInputPlacements(raw []string, create bool) ([]string, error) {
	if raw == nil {
		if create {
			return []string{"home", "social"}, nil
		}
		return nil, nil
	}
	seen := map[string]bool{}
	placements := []string{}
	for _, placement := range raw {
		normalized, err := normalizePlacement(placement)
		if err != nil {
			return nil, err
		}
		if !seen[normalized] {
			seen[normalized] = true
			placements = append(placements, normalized)
		}
	}
	if len(placements) == 0 {
		return nil, NewHTTPError(http.StatusBadRequest, "At least one placement is required")
	}
	return placements, nil
}

func normalizeInputStatus(raw string, create bool) (*string, error) {
	status := strings.ToLower(strings.TrimSpace(raw))
	if status == "" {
		if create {
			status = "draft"
		} else {
			return nil, nil
		}
	}
	if !allowedStatuses[status] {
		return nil, NewHTTPError(http.StatusBadRequest, "Unsupported announcement status")
	}
	return &status, nil
}

func normalizePlacement(raw string) (string, error) {
	placement := strings.ToLower(strings.TrimSpace(raw))
	if !allowedPlacements[placement] {
		return "", NewHTTPError(http.StatusBadRequest, "Unsupported announcement placement")
	}
	return placement, nil
}

func toResponses(rows []Announcement) []Response {
	responses := make([]Response, 0, len(rows))
	for _, row := range rows {
		responses = append(responses, toResponse(row))
	}
	return responses
}

func toResponse(announcement Announcement) Response {
	return Response{
		ID:            announcement.ID,
		Title:         announcement.Title,
		Body:          announcement.Body,
		Placements:    append([]string{}, announcement.Placements...),
		Status:        announcement.Status,
		StartsAt:      timefmt.RFC3339Pointer(announcement.StartsAt),
		ExpiresAt:     timefmt.RFC3339Pointer(announcement.ExpiresAt),
		PublishedAt:   timefmt.RFC3339Pointer(announcement.PublishedAt),
		UnpublishedAt: timefmt.RFC3339Pointer(announcement.UnpublishedAt),
		CreatedAt:     formatRequiredTime(announcement.CreatedAt),
		UpdatedAt:     formatRequiredTime(announcement.UpdatedAt),
	}
}

func formatRequiredTime(value time.Time) *string {
	if value.IsZero() {
		return nil
	}
	return timefmt.RFC3339Pointer(&value)
}
