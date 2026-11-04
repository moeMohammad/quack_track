// Package calendar serves a private iCal feed of a user's upcoming episodes.
// Calendar apps can't log in, so the link itself is the credential: like other
// tokens here it's stored only as a hash and shown once.
package calendar

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"quacktrack/backend/internal/library"
)

// ErrFeedNotFound means the token doesn't match an active account's feed.
var ErrFeedNotFound = errors.New("calendar feed not found")

type Store interface {
	SaveCalendarFeed(ctx context.Context, userID string, tokenHash string, now time.Time) error
	DeleteCalendarFeed(ctx context.Context, userID string) error
	FindCalendarFeedCreatedAt(ctx context.Context, userID string) (*time.Time, error)
	FindCalendarFeedUserID(ctx context.Context, tokenHash string) (string, error)
}

type Episodes interface {
	UpcomingEpisodes(ctx context.Context, userID string) ([]library.AiringSoonResponse, error)
}

type Service struct {
	store    Store
	episodes Episodes
	siteURL  string
}

type FeedStatus struct {
	Enabled   bool       `json:"enabled"`
	CreatedAt *time.Time `json:"createdAt"`
}

type FeedLink struct {
	Path string `json:"path"`
}

func NewService(store Store, episodes Episodes, siteURL string) *Service {
	return &Service{store: store, episodes: episodes, siteURL: strings.TrimRight(siteURL, "/")}
}

func (s *Service) Status(ctx context.Context, userID string) (FeedStatus, error) {
	createdAt, err := s.store.FindCalendarFeedCreatedAt(ctx, userID)
	if err != nil {
		return FeedStatus{}, err
	}
	return FeedStatus{Enabled: createdAt != nil, CreatedAt: createdAt}, nil
}

// CreateLink issues a new link. Any earlier link stops working, which is how a
// user revokes one they've shared by accident.
func (s *Service) CreateLink(ctx context.Context, userID string) (FeedLink, error) {
	token, err := newToken()
	if err != nil {
		return FeedLink{}, err
	}
	if err := s.store.SaveCalendarFeed(ctx, userID, hashToken(token), time.Now().UTC()); err != nil {
		return FeedLink{}, err
	}
	return FeedLink{Path: "/api/calendar/" + token + ".ics"}, nil
}

func (s *Service) Disable(ctx context.Context, userID string) error {
	return s.store.DeleteCalendarFeed(ctx, userID)
}

func (s *Service) Render(ctx context.Context, token string) (string, error) {
	userID, err := s.store.FindCalendarFeedUserID(ctx, hashToken(token))
	if err != nil {
		return "", err
	}
	episodes, err := s.episodes.UpcomingEpisodes(ctx, userID)
	if err != nil {
		return "", err
	}
	return BuildICS(episodes, s.siteURL, time.Now().UTC()), nil
}

func newToken() (string, error) {
	var token [32]byte
	if _, err := rand.Read(token[:]); err != nil {
		return "", fmt.Errorf("generate calendar token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(token[:]), nil
}

func hashToken(token string) string {
	hashed := sha256.Sum256([]byte(token))
	return base64.RawURLEncoding.EncodeToString(hashed[:])
}
